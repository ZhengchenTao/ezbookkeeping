package services

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"slices"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
)

// Hash complete persisted rows including the transfer counterpart and live
// child records. The revision is opaque to clients. Two updates in the same
// second still have different revisions when any of these fields change.
type transactionRevisionRow struct {
	Entry    models.Transaction
	Tags     []models.TransactionTagIndex
	Pictures []models.TransactionPictureInfo
}

type transactionRevision struct {
	Source transactionRevisionRow
	Peer   *transactionRevisionRow
}

func (r *transactionRevision) digest() (string, error) {
	data, err := json.Marshal(r)
	if err != nil {
		return "", err
	}

	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func loadRevisionRow(sess datastore.DatabaseSession, uid, id int64, row *transactionRevisionRow) error {
	if id <= 0 || uid <= 0 {
		return errs.ErrTransactionRevisionMismatch
	}

	found, err := sess.ID(id).Where("uid=? AND deleted=?", uid, false).Get(&row.Entry)
	if err != nil {
		return err
	}
	if !found || row.Entry.Uid != uid || row.Entry.TransactionId != id || row.Entry.Deleted {
		return errs.ErrTransactionRevisionMismatch
	}

	err = sess.Where("uid=? AND deleted=? AND transaction_id=?", uid, false, id).
		OrderBy("tag_index_id asc").Find(&row.Tags)
	if err != nil {
		return err
	}
	return sess.Where("uid=? AND deleted=? AND transaction_id=?", uid, false, id).
		OrderBy("picture_id asc").Find(&row.Pictures)
}

func readTransactionRevision(sess datastore.DatabaseSession, uid, id int64) (*transactionRevision, error) {
	result := &transactionRevision{}
	if err := loadRevisionRow(sess, uid, id, &result.Source); err != nil {
		return nil, err
	}

	original := result.Source.Entry
	switch original.Type {
	case models.TRANSACTION_DB_TYPE_TRANSFER_IN:
		return nil, errs.ErrTransactionTypeInvalid
	case models.TRANSACTION_DB_TYPE_TRANSFER_OUT:
		result.Peer = &transactionRevisionRow{}
		if err := loadRevisionRow(sess, uid, original.RelatedId, result.Peer); err != nil {
			return nil, err
		}
		peer := result.Peer.Entry
		if peer.Type != models.TRANSACTION_DB_TYPE_TRANSFER_IN ||
			peer.RelatedId != original.TransactionId ||
			peer.AccountId != original.RelatedAccountId || peer.RelatedAccountId != original.AccountId ||
			peer.Amount != original.RelatedAccountAmount || peer.RelatedAccountAmount != original.Amount {
			return nil, errs.ErrTransactionRevisionMismatch
		}
	}
	return result, nil
}

// GetTransactionRevision rejects a mixed snapshot if the API read changed
// between loading the entry, its tags and its pictures.
func (s *TransactionService) GetTransactionRevision(c core.Context, uid int64, entry *models.Transaction, tags, pictures []int64) (string, error) {
	if entry == nil || uid <= 0 || entry.Uid != uid {
		return "", errs.ErrTransactionRevisionMismatch
	}

	var revision string
	err := s.UserDataDB(uid).DoTransaction(c, func(sess datastore.DatabaseSession) error {
		snapshot, err := readTransactionRevision(sess, uid, entry.TransactionId)
		if err != nil {
			return err
		}
		current := snapshot.Source
		if current.Entry != *entry || len(current.Tags) != len(tags) || len(current.Pictures) != len(pictures) {
			return errs.ErrTransactionRevisionMismatch
		}
		actualTags := make([]int64, len(current.Tags))
		for i := range current.Tags {
			actualTags[i] = current.Tags[i].TagId
		}
		slices.Sort(actualTags)
		if !slices.Equal(actualTags, tags) {
			return errs.ErrTransactionRevisionMismatch
		}
		for i := range current.Pictures {
			if current.Pictures[i].PictureId != pictures[i] {
				return errs.ErrTransactionRevisionMismatch
			}
		}
		revision, err = snapshot.digest()
		return err
	})
	return revision, err
}

// This must be the first operation inside the actual business transaction.
// A no-op update acquires the SQLite writer reservation before loading any
// rows. A failed comparison rolls back before balance or child mutations.
func checkTransactionMatch(sess datastore.DatabaseSession, uid, id int64, match *models.TransactionMatch) error {
	if match == nil {
		return nil
	}
	if uid <= 0 || id <= 0 || id != match.Id || len(match.Revision) != sha256.Size*2 {
		return errs.ErrTransactionRevisionMismatch
	}

	_, err := sess.Where("uid=? AND deleted=? AND (transaction_id=? OR related_id=?)", uid, false, id, id).
		SetExpr("updated_unix_time", "updated_unix_time").Update(&models.Transaction{})
	if err != nil {
		return err
	}
	snapshot, err := readTransactionRevision(sess, uid, id)
	if err != nil {
		return err
	}
	digest, err := snapshot.digest()
	if err != nil {
		return err
	}
	if digest != match.Revision {
		return errs.ErrTransactionRevisionMismatch
	}
	return nil
}

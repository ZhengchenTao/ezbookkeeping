//go:build cgo

package api

import (
	"encoding/json/v2"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/stretchr/testify/require"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/mcp"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/services"
	"github.com/mayswind/ezbookkeeping/pkg/settings"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
	"github.com/mayswind/ezbookkeeping/pkg/validators"
)

// Exercise the real handlers and services, but only on a disposable database.
func revisionFixture(t *testing.T) (*TransactionsApi, datastore.Database, *models.User) {
	t.Helper()
	oldStore, oldUUID := *datastore.Container, *uuid.Container
	t.Cleanup(func() {
		*datastore.Container = oldStore
		*uuid.Container = oldUUID
	})
	config := &settings.Config{
		DatabaseConfig: &settings.DatabaseConfig{
			DatabaseType:      settings.Sqlite3DbType,
			DatabasePath:      filepath.Join(t.TempDir(), "test.db"),
			MaxOpenConnection: 4,
		},
		EnableTransactionPictures: true,
		UuidGeneratorType:         settings.InternalUuidGeneratorType,
	}
	require.NoError(t, datastore.InitializeDataStore(config))
	require.NoError(t, uuid.InitializeUuidGenerator(config))
	validate := binding.Validator.Engine().(*validator.Validate)
	require.NoError(t, validate.RegisterValidation("validTransactionAmount", validators.ValidTransactionAmount))

	api := *Transactions
	api.ApiUsingConfig.container = settings.NewConfigContainer(config)
	db := api.transactions.UserDataDB(7)
	user := &models.User{Uid: 7, Username: "fixture", TransactionEditScope: models.TRANSACTION_EDIT_SCOPE_ALL}
	require.NoError(t, db.SyncStructs(user, &models.Account{}, &models.Transaction{}, &models.TransactionCategory{},
		&models.TransactionTag{}, &models.TransactionTagIndex{}, &models.TransactionPictureInfo{}))
	for _, entity := range []any{
		user,
		&models.Account{AccountId: 11, Uid: 7, Name: "Cash", Currency: "USD", Type: 1, Category: 1},
		&models.Account{AccountId: 12, Uid: 7, Name: "Wallet", Currency: "EUR", Type: 1, Category: 1},
		&models.TransactionCategory{CategoryId: 1, Uid: 7, Type: 2, Name: "Food"},
		&models.TransactionCategory{CategoryId: 2, Uid: 7, Type: 2, ParentCategoryId: 1, Name: "Lunch"},
		&models.TransactionCategory{CategoryId: 3, Uid: 7, Type: 3, Name: "Transfer"},
		&models.TransactionCategory{CategoryId: 4, Uid: 7, Type: 3, ParentCategoryId: 3, Name: "Wire"},
		&models.TransactionTag{TagId: 10, Uid: 7, Name: "Tag"},
	} {
		_, err := db.NewSession(nil).Insert(entity)
		require.NoError(t, err)
	}
	return &api, db, user
}

func revisionContext(method, path, body string) *core.WebContext {
	ginCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ginCtx.Request = httptest.NewRequest(method, path, strings.NewReader(body))
	ginCtx.Request.Header.Set("Content-Type", "application/json")
	ginCtx.Request.Header.Set(core.ClientTimezoneOffsetHeaderName, "480")
	ctx := core.WrapWebContext(ginCtx, nil)
	ctx.SetTokenClaims(&core.UserTokenClaims{Type: core.USER_TOKEN_TYPE_API, Uid: 7})
	return ctx
}

func getRevision(t *testing.T, api *TransactionsApi, id int64, conditional bool) *models.TransactionInfoResponse {
	t.Helper()
	path := fmt.Sprintf("/get.json?id=%d&with_revision=%t&with_pictures=true&trim_account=true&trim_category=true&trim_tag=true", id, conditional)
	raw, err := api.TransactionGetHandler(revisionContext("GET", path, ""))
	require.Nil(t, err)
	return raw.(*models.TransactionInfoResponse)
}

func TestConditionalTransactionWrites(t *testing.T) {
	api, db, user := revisionFixture(t)
	ctx := revisionContext("POST", "/mcp", "")
	const add = `{"type":"expense","time":"2026-01-01T09:11:10+08:00","category_name":"Lunch","account_name":"Cash","amount":"39.00","comment":"meal","tags":["Tag"],"dry_run":%t}`
	for _, dry := range []bool{true, false} {
		request := &mcp.MCPCallToolRequest{Name: "add_transaction", Arguments: []byte(fmt.Sprintf(add, dry))}
		raw, _, err := mcp.MCPAddTransactionToolHandler.Handle(ctx, request, user, api.CurrentConfig(), ModelContextProtocols)
		require.NoError(t, err)
		resp, ok := raw.(mcp.MCPAddTransactionResponse)
		require.True(t, ok)
		require.True(t, resp.Success)
		require.Equal(t, dry, resp.DryRun)
		count, err := services.Transactions.GetTotalTransactionCountByUid(ctx, user.Uid)
		require.NoError(t, err)
		if dry {
			require.Zero(t, count)
		} else {
			require.EqualValues(t, 1, count)
		}
	}
	entry := models.Transaction{}
	ok, err := db.NewSession(nil).Where("uid=?", user.Uid).Get(&entry)
	require.NoError(t, err)
	require.True(t, ok)
	require.Greater(t, entry.TransactionId, int64(0))
	require.EqualValues(t, 3900, entry.Amount)
	_, err = db.NewSession(nil).Insert(&models.TransactionPictureInfo{Uid: 7, TransactionId: entry.TransactionId, PictureId: 42, PictureExtension: "png"})
	require.NoError(t, err)

	id := entry.TransactionId
	legacy := getRevision(t, api, id, false)
	require.Empty(t, legacy.Revision)
	expected := getRevision(t, api, id, true)
	require.Len(t, expected.Revision, 64)
	require.Equal(t, []string{"10"}, expected.TagIds)
	require.EqualValues(t, 42, expected.Pictures[0].PictureId)
	const modify = `{"ifMatch":{"id":"%d","revision":"%s"},"type":3,"categoryId":"2","time":%d,"utcOffset":480,"sourceAccountId":"11","sourceAmount":3800,"tagIds":["10"],"pictureIds":["42"],"comment":"new"}`
	request := fmt.Sprintf(modify, id, expected.Revision, expected.Time)
	_, failure := api.TransactionModifyHandler(revisionContext("POST", "/modify.json", request))
	require.Nil(t, failure)
	updated := getRevision(t, api, id, true)
	require.NotEqual(t, expected.Revision, updated.Revision)
	require.EqualValues(t, 3800, updated.SourceAmount)
	require.Equal(t, expected.TagIds, updated.TagIds)
	require.Equal(t, expected.Pictures, updated.Pictures)
	_, failure = api.TransactionModifyHandler(revisionContext("POST", "/modify.json", request))
	require.Equal(t, errs.ErrTransactionRevisionMismatch, failure)
	const remove = `{"ifMatch":{"id":"%d","revision":"%s"}}`
	_, failure = api.TransactionDeleteHandler(revisionContext("POST", "/delete.json", fmt.Sprintf(remove, id, expected.Revision)))
	require.Equal(t, errs.ErrTransactionRevisionMismatch, failure)
	require.Equal(t, 412, failure.HttpStatusCode)
	_, failure = api.TransactionDeleteHandler(revisionContext("POST", "/delete.json", fmt.Sprintf(remove, id, updated.Revision)))
	require.Nil(t, failure)
	count, err := api.transactions.GetTotalTransactionCountByUid(ctx, user.Uid)
	require.NoError(t, err)
	require.Zero(t, count)
	account := models.Account{}
	ok, err = db.NewSession(nil).ID(11).Get(&account)
	require.NoError(t, err)
	require.True(t, ok)
	require.Zero(t, account.Balance)
}

func TestConditionalWriteRechecksTheStoredRowsInsideTheTransaction(t *testing.T) {
	api, db, user := revisionFixture(t)
	entry := &models.Transaction{Uid: user.Uid, Type: 3, CategoryId: 2, TransactionTime: 1767254400000, TimezoneUtcOffset: 480,
		AccountId: 11, Amount: 3000, Comment: "checked"}
	require.NoError(t, api.transactions.CreateTransaction(nil, entry, []int64{10}, nil))
	id := entry.TransactionId
	_, err := db.NewSession(nil).Insert(&models.TransactionPictureInfo{Uid: 7, TransactionId: id, PictureId: 42, PictureExtension: "png"})
	require.NoError(t, err)
	for _, change := range []string{
		"UPDATE \"transaction\" SET amount=3001 WHERE transaction_id=?",
		"UPDATE \"transaction\" SET comment='simultaneous edit' WHERE transaction_id=?",
		"UPDATE \"transaction\" SET hide_amount=1 WHERE transaction_id=?",
		"UPDATE \"transaction\" SET transaction_time=transaction_time+1 WHERE transaction_id=?",
		"UPDATE \"transaction\" SET timezone_utc_offset=0 WHERE transaction_id=?",
		"UPDATE \"transaction\" SET geo_longitude=45.5 WHERE transaction_id=?",
		"UPDATE transaction_tag_index SET deleted=1 WHERE transaction_id=?",
		"UPDATE transaction_picture_info SET deleted=1 WHERE transaction_id=?",
		"UPDATE \"transaction\" SET account_id=12 WHERE transaction_id=?",
	} {
		expected := getRevision(t, api, id, true)
		match := &models.TransactionMatch{Id: id, Revision: expected.Revision}
		// Simulate a concurrent editor after the request snapshot was checked.
		result, err := db.NewSession(nil).Exec(change, id)
		require.NoError(t, err)
		n, err := result.RowsAffected()
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
		require.ErrorIs(t, api.transactions.DeleteTransactionIfCurrent(nil, user.Uid, id, match), errs.ErrTransactionRevisionMismatch)
		require.ErrorIs(t, api.transactions.ModifyTransactionIfCurrent(nil, entry, false, 0, nil, nil, nil, nil, match), errs.ErrTransactionRevisionMismatch)
	}
	expected := getRevision(t, api, id, true)
	match := &models.TransactionMatch{Id: id, Revision: expected.Revision}
	require.ErrorIs(t, api.transactions.DeleteTransactionIfCurrent(nil, 8, id, match), errs.ErrTransactionRevisionMismatch)
	require.ErrorIs(t, api.transactions.DeleteTransactionIfCurrent(nil, user.Uid, id+1, match), errs.ErrTransactionRevisionMismatch)
}

func TestConditionalTransferProtectsBothLegsAndLegacyClients(t *testing.T) {
	api, db, user := revisionFixture(t)
	entry := &models.Transaction{Uid: user.Uid, Type: 4, CategoryId: 4, TransactionTime: 1767254400000, TimezoneUtcOffset: 480,
		AccountId: 11, Amount: 3000, RelatedAccountId: 12, RelatedAccountAmount: 2500, Comment: "test transfer"}
	require.NoError(t, api.transactions.CreateTransaction(nil, entry, nil, nil))
	expected := getRevision(t, api, entry.TransactionId, true)
	_, err := db.NewSession(nil).Exec("UPDATE \"transaction\" SET comment='peer changed' WHERE transaction_id=?", entry.RelatedId)
	require.NoError(t, err)
	match := &models.TransactionMatch{Id: entry.TransactionId, Revision: expected.Revision}
	require.ErrorIs(t, api.transactions.DeleteTransactionIfCurrent(nil, user.Uid, entry.TransactionId, match), errs.ErrTransactionRevisionMismatch)
	for _, req := range []string{`{}`, `{"ifMatch":{"id":"1","revision":"bad"}}`,
		fmt.Sprintf(`{"id":"%d","ifMatch":{"id":"%d","revision":"%s"}}`, entry.TransactionId, entry.TransactionId, expected.Revision)} {
		_, failure := api.TransactionDeleteHandler(revisionContext("POST", "/delete.json", req))
		require.NotNil(t, failure)
	}
	// Existing clients still use a top-level ID and do not need a revision.
	legacy := fmt.Sprintf(`{"id":"%d"}`, entry.TransactionId)
	_, failure := api.TransactionDeleteHandler(revisionContext("POST", "/delete.json", legacy))
	require.Nil(t, failure)
	count, err := api.transactions.GetTotalTransactionCountByUid(nil, user.Uid)
	require.NoError(t, err)
	require.Zero(t, count)
}

func TestRevisionFormatOnWire(t *testing.T) {
	original := models.TransactionInfoResponse{Id: 1}
	b, err := json.Marshal(original)
	require.NoError(t, err)
	require.NotContains(t, string(b), "revision")
	body, err := json.Marshal(models.TransactionDeleteRequest{IfMatch: &models.TransactionMatch{Id: 1, Revision: strings.Repeat("a", 64)}})
	require.NoError(t, err)
	require.JSONEq(t, `{"ifMatch":{"id":"1","revision":"`+strings.Repeat("a", 64)+`"}}`, string(body))
}

func TestConditionalConcurrentEditorsCannotBothWin(t *testing.T) {
	api, _, user := revisionFixture(t)
	entry := &models.Transaction{Uid: user.Uid, Type: 3, CategoryId: 2, TransactionTime: 1767254400000,
		TimezoneUtcOffset: 480, AccountId: 11, Amount: 3000, Comment: "initial"}
	require.NoError(t, api.transactions.CreateTransaction(nil, entry, nil, nil))
	old := getRevision(t, api, entry.TransactionId, true)
	match := &models.TransactionMatch{Id: entry.TransactionId, Revision: old.Revision}
	start := make(chan struct{})
	done := make(chan error, 2)
	for _, comment := range []string{"first", "second"} {
		update := *entry
		update.Comment = comment
		go func() {
			<-start
			done <- api.transactions.ModifyTransactionIfCurrent(nil, &update, false, 0, nil, nil, nil, nil, match)
		}()
	}
	close(start)
	left, right := <-done, <-done
	require.NotEqual(t, left == nil, right == nil, "first: %v; second: %v", left, right)
	newer := getRevision(t, api, entry.TransactionId, true)
	require.NotEqual(t, old.Revision, newer.Revision)
	require.Contains(t, []string{"first", "second"}, newer.Comment)
	// A regular client can still modify the current record using only its ID.
	plain := fmt.Sprintf(`{"id":"%d","type":3,"categoryId":"2","time":%d,"utcOffset":480,"sourceAccountId":"11","sourceAmount":2900,"comment":"manual"}`, entry.TransactionId, old.Time)
	_, failure := api.TransactionModifyHandler(revisionContext("POST", "/modify.json", plain))
	require.Nil(t, failure)
	require.Equal(t, "manual", getRevision(t, api, entry.TransactionId, false).Comment)
}

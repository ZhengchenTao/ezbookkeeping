# ezBookkeeping 个人 fork 改动清单

> 本文件记录这个 fork 相对上游 [mayswind/ezbookkeeping](https://github.com/mayswind/ezbookkeeping) 的所有定制改动 + 进度状态。

> 关联文档：
> - [`CLAUDE.md`](CLAUDE.md) —— 仓库分支模型 / 上游同步流程 / CI 排查路径（meta 层）
> - 部署：见自家 NAS infra repo `git.zhengchentao.win/dev/nas-infra` 的 README（compose-level）
>
> 标注：❌ 难/暂缓 | ❓ 待定 | 🔍 调查中 | 🟢 已完成

---

## 一、账户功能

### 1. 🟢 信用卡账户：额度与可用额度
**描述：** 为信用卡类型账户新增「信用额度」字段，在账户列表显示可用额度。

**已完成：**
- 后端：`AccountExtend` JSON blob 新增 `CreditLimit` 字段（无需数据库迁移）
- API：`AccountCreateRequest` / `AccountModifyRequest` / `AccountInfoResponse` 增加 `creditLimit`
- 前端 model：`Account` 类增加 `creditLimit` 字段，同步序列化/反序列化
- 移动端 EditPage：CreditCard 分类时显示信用额度输入项（数字键盘）
- 桌面端 EditDialog：CreditCard 分类时显示信用额度输入框（`amount-input`）
- 移动端 ListPage：账户名下方显示「可用额度: ¥xxx」（= `creditLimit + balance`）
- 桌面端 ListPage：账户卡片余额旁显示「Available: ¥xxx」
- 语言包：中英繁均已添加 `"Credit Limit"` / `"Available"`

> **当前实现**：额度模型采用上游的 `AccountExtend.CreditCardLimit` 和 `creditCardLimit` API/前端字段，保留旧 `creditLimit` 数据读兼容。手机单一账户和多子账户的编辑页各使用一处上游额度输入。手机账户列表同时显示未清余额和可用额度，分类汇总显示未清余额。桌面端沿用上游的同时展示。

### 2. 🟢 按账户筛选交易时顶部显示账户信息卡
**描述：** 在按单个账户筛选的交易列表顶部，显示账户图标、名称和余额/可用额度。

**已完成：**
- 仅单账户筛选时（`queryAllFilterAccountIdsCount === 1`）显示，多账户/全量时隐藏
- 信用卡账户显示「欠款 · 可用 ¥xxx」，普通账户显示余额
- 移动端：toolbar 下方插入账户信息卡片；桌面端：日期范围行下方插入 tonal 样式账户卡片
- 多子账户（`MultiSubAccounts`）一级账户：使用 `getAccountSubAccountBalance` 获取汇总余额及正确币种，修复 `currency = '---'` 导致货币符号不显示的问题
- 涉及文件：`src/views/mobile/transactions/ListPage.vue`、`src/views/desktop/transactions/ListPage.vue`

### 3. 🟢 账户编辑页直接修改余额（自动插入调整记录）
**描述：** 在账户编辑页修改余额字段，保存时自动计算差值并插入一条「余额调整」类型交易。

**已完成：**
- 后端：移除「账户已有交易时不允许添加 ModifyBalance」的限制
- 后端：`Amount` 与 `RelatedAccountAmount` 均存储 delta；创建时 `balance += delta`，删除时 `balance -= delta`，修改时 `balance = balance - oldDelta + newDelta`
- 后端响应：`ToTransactionInfoResponse` 对 ModifyBalance 类型返回 `RelatedAccountAmount` 作为 `sourceAmount`
- 前端 store：新增 `adjustAccountBalance({ accountId, targetBalance, currentBalance })` 函数，发送 `sourceAmount = delta`
- 移动端 EditPage：余额字段对已有账户解除只读；保存时若余额变化先调 `adjustAccountBalance`；捕获 `NothingWillBeUpdated (200004)` 视为成功
- 桌面端 EditDialog：同上逻辑，支持多子账户逐一调整
- 「调整余额」入口仅在账户编辑页，已从账户列表「更多」菜单移除
- 涉及文件：`pkg/services/transactions.go`、`pkg/models/transaction.go`、`src/stores/transaction.ts`、`src/views/mobile/accounts/EditPage.vue`、`src/views/desktop/accounts/list/dialogs/EditDialog.vue`

---

## 二、记账页面

### 4. 🟢 记账页选择账户后显示余额/可用额度
**描述：** 在记账页面选择账户后，在账户行显示该账户的当前余额或信用卡可用额度。

**已完成：**
- 信用卡账户（有 `creditLimit`）：显示「欠款金额 · 可用 ¥xxx」
- 普通负债账户：显示欠款正数；普通资产账户：显示余额
- 转账类型时源账户和目标账户均显示
- 移动端：账户列表项 `footer` 字段；桌面端：`two-column-select` 的 `custom-selection-secondary-text`
- 涉及文件：`src/views/mobile/transactions/EditPage.vue`、`src/views/desktop/transactions/list/dialogs/EditDialog.vue`

### 5. ❓ 记录上次选择的账户（待定）
**描述：** 新建交易时，默认选中上次使用的账户。

**实现思路：**
- 保存账户 ID 到 `localStorage`，打开记账页时读取并预选
- 涉及文件：`src/views/mobile/transactions/EditPage.vue`、`src/lib/settings.ts`

---

## 三、小键盘

### 6. 🟢 小键盘布局调整
**描述：** 调整数字键盘布局。

**已完成：**
```
[数值显示区              ] [ ⌫ ]
  7     8     9      ×
  4     5     6      −
  1     2     3      +
  C     0     .     OK
```
- ⌫ 单击退格；按住不放先删一位、约 500ms 后清空全部（长按响应细节见 #11 第二阶段）
- C 一键清除全部
- 涉及文件：`src/components/mobile/NumberPadSheet.vue`

---

## 四、交易详情

### 7. 🟢 交易详情页增加「编辑」和「删除」入口（仅移动端）
**描述：** 移动端交易详情页三点菜单中增加编辑和删除操作。桌面端交互见下方「桌面交易操作」。

**已完成：**
- 三点菜单：第一项「Edit」跳转编辑页，最后一项红色「Delete」确认后删除并返回
- 从详情返回编辑页后自动刷新数据
- 涉及文件：`src/views/mobile/transactions/EditPage.vue`

---

## 五、交易时间选择

### 8. ❌ 点击交易时间标题默认打开日期选择（已回滚）
**描述：** 原想让点击「Transaction Time」标题行时默认弹日期选择器。

**为何回滚：** 改动改的是 `template #header` 那行 label 的点击 handler（`'time'` → `'date'`），实际操作中用户点的是 `template #title` 里的日期/时间文本。上游早在 commit `368322f9` 已实现"点哪走哪"的智能路由——点日期开日期选择器、点时间开时间选择器。所以这条改动**用户视角无可见差异**，纯空改，回滚到上游行为。

**留档教训：** 改 UI 行为前先把"用户实际点哪个元素"摸清楚，别只看着 DOM 结构想当然。`#header` slot 只是上方的 label 行，正常用户极少触发。

---

## 六、分类选择

### 9. 🟢 分类选择默认全部展开（仅移动端）
**描述：** 在移动端记账页选择分类时，默认展开所有一级分类。PC 端使用不同的分类选择组件，无需此设置。

**已完成：**
- 设置存 localStorage（字段 `expandCategoryTreeByDefault`，默认 `false`），即时生效无需 reload；已加入云同步白名单（`ALL_ALLOWED_CLOUD_SYNC_APP_SETTING_KEY_TYPES`），可跨设备同步
- `TreeViewSelectionSheet` 新增可选 prop `defaultExpanded`，`:opened` 改为 `props.defaultExpanded || isPrimaryItemHasSecondaryValue(item)`
- 移动端 EditPage 三个分类 sheet（支出/收入/转账）均传入 `:default-expanded`
- 设置仅在移动端设置页显示，PC 端无对应入口
- 涉及文件：`src/components/mobile/TreeViewSelectionSheet.vue`、`src/views/mobile/transactions/EditPage.vue`、`src/views/mobile/SettingsPage.vue`

---

## 七、性能与动画

### 10. 🟢 全局动画加速（仅移动端）
**描述：** 移动端全局页面跳转及各类弹层动画加速。

**已完成：**
- 页面跳转、Sheet、ActionSheet、Popup、Dialog、Popover 动画时长从 300ms → 150ms
- Tab 切换动画保持原样（设置中已有开关可控制）
- 涉及文件：`src/styles/mobile/global.scss`

### 11. 🟢 小键盘点击卡顿（三次修正）
**描述：** 移动端小键盘点击有延迟感。

**第一阶段（2026-05-02）`touch-action: none` 引发的 300ms 双击延迟：** 上游在 `.numpad-button` 上设了 `touch-action: none`（commit `e178a079` "code refactor" by MaysWind），与浏览器双击缩放检测叠加后保留了老式 300ms 点击延迟。
- 修复：`.numpad-button` 的 `touch-action: none` 改为 `touch-action: manipulation`（W3C 标准"快速点击"值，禁双击缩放）
- **2026-07-22 更新：上游 1.6 已自行改为 `touch-action: manipulation`，这一阶段不再是 fork delta**；第二、三阶段（pointerdown 零延迟 + 退格长按清空）仍是 fork 独有

**第二阶段（2026-05-08）退格键 `@taphold` 等待 750ms：** backspace 单点仍可感知延迟。根因是 `@click` + `@taphold` 让 F7 必须等 ~750ms 判别 tap vs hold，期间 click 被抑制。
- 修复：弃用 `@click="backspace" @taphold="clear()"`，改为原生 `pointerdown`/`pointerup`/`pointercancel`/`pointerleave` + 自管定时器
- 行为：单击立即删一位；按住不放先删一位、约 500ms 后清空全部

**第三阶段（2026-05-08）所有数字/运算键也延迟：** 第一阶段修完后用户反馈数字键仍有"等一拍"感。怀疑 F7 整套 tap 处理（含 active-state 检测、`fastClicks` 兼容代码、tap-hold 全局监听）即便不显式声明 `@taphold` 也会给 `@click` 加上判别期。
- 修复：把所有按键（数字 0-9、运算 ×−+、C 清空、小数点/双零、OK 确认）的 `@click` 全部换成 `@pointerdown.left`
- 原理：`pointerdown` 在按下瞬间触发，绕开 F7 的 tap 合成路径。`.left` 修饰符限制只响应主键（触屏 button=0 始终满足，桌面右键不会误触发）
- F7 的 `.active-state` 视觉反馈基于独立的 touchstart/touchend 监听，不依赖 `@click`，按下视觉效果保留

涉及文件：`src/components/mobile/NumberPadSheet.vue`

**附带认知：** 原 #11 假设是"全局点击响应慢"或"接口慢"，与 #12 离线缓存挂钩调研。实际诊断后跟那两条都无关——纯 F7 框架 tap 合成 + 双击缩放 + taphold 检测三者叠加。最终通过完全弃用 `@click` 改 pointer 事件解决。该认知值得记录避免后续误诊路径。

---

## 八、离线 / 缓存

### 12. ❌ 本地优先 / 离线数据缓存（暂缓）
**描述：** 交易数据本地缓存，优先展示缓存数据，后台静默拉取更新。

**现状：** Service Worker 已实现静态资源缓存，但交易业务数据目前不做本地缓存。

**为何难：**
- 需引入 IndexedDB 存储交易/账户/分类数据
- 需处理本地与服务端的数据同步、冲突解决
- 属于架构级改动，工作量较大

---

## 九、后端 / cron

### 13. 🟢 cron 运行锁完成后释放（修整月漏单 + DB 锁拖慢 /mcp）
**描述：** 上游 `doRun()` 用 TTL≈调度周期的内存缓存条目当运行锁，完成后从不释放（`RemoveCronJobRunningInfo` 上游全仓无调用）。tick 迟到几秒就会撞上一次的残留锁，被 `already running` 误判跳过；跳过的正好是每月触发 tick 时，整月定时交易不生成（2026-07-04 实例：闪电贷两笔等额本息整月未生成）。2026-08-05 还观察到 cron 卡死数小时伴随 `token_record` 表锁，把 `/mcp` initialize 拖到 4-10 秒，导致 NAS butler 的 claude.ai connector 重连连续失败。

**修复：** `doRun()` 拿锁成功后 `defer duplicatechecker.Container.RemoveCronJobRunningInfo(j.Name)`（commit `32de5cad`）。单实例 + gocron SingletonMode 本已防重入，完成即释放是安全的。

## 十、登录 / OAuth

### 14. 🟢 OIDC 自动注册的新用户默认币种 CNY
**描述：** 2026-10-02 起网页登录改走 nas-auth（OIDC），新人首登自动建号。上游 `CallbackHandler` 建号时 `currencyCode := "USD"`，只有 IdP 发了 currency claim 才覆盖（nas-auth 不发），新人都得自己改。

**修改：** `pkg/api/oauth2_authentications.go` 默认值改 `"CNY"`，其余逻辑不动（IdP 带合法 currency claim 时仍以它为准）。

### 15. 🟢 关闭密码登录时，敏感操作不再要求输入当前密码
**描述：** OIDC 自动注册的账号密码为空（`noPassword`），而上游的 `IsPasswordEqualsUserPassword` 对空密码永远返回 false，这些账号生成 API / MCP 令牌、批量删除交易、清空数据全部失败。上游留的出路是让用户在个人资料里设一个密码，但密码登录关着时这个密码只用来做确认，等于又让人记一个密码（2026-10-04，用户决定去掉）。

**修改：** 判据是 `enable_internal_auth=false`（密码登录关闭），不是「该用户有没有密码」——老账号（有密码）同样不再要求。
- 后端：`UserService.IsCurrentPasswordConfirmed`（`pkg/services/users.go`）在密码登录关闭时直接放行，否则走原来的 `IsPasswordEqualsUserPassword`。替换 6 处调用：`pkg/api/tokens.go`（API / MCP 令牌）、`pkg/api/data_managements.go`（清空全部数据 / 全部交易 / 某账户交易）、`pkg/api/transactions.go`（批量删除）。测试 `pkg/services/users_test.go`。
- 前端：`src/lib/server_settings.ts` 加 `isPasswordConfirmationEnabled()`（= `isInternalAuthEnabled()`）。为 false 时隐藏密码框、按钮不再因密码为空而禁用、提示语换成不带「请输入当前密码」的版本。桌面端 `UserGenerateTokenDialog` / `BatchDeleteDialog` / `ClearAllTransactionsDialog` / `UserDataManagementSettingTab`；手机端 `PasswordInputSheet` 加 `passwordOptional` 属性，`accounts/ListPage`、`users/DataManagementPage` 传入（后者把 `!password` 判断改成 `password === null`，否则空密码确认后会再弹一次）。
- 语言包：en / zh_Hans / zh_Hant 各加 5 条不带密码提示的文案（其他语言回落英文）。

**没改的（仍要密码）：** 解绑外部登录（`user_external_auths.go`，密码登录关着时解绑等于把自己锁在外面，空密码账号解不了正好）、关闭 / 重置两步验证（密码登录关着时两步验证不参与登录）、改密码、重发验证邮件。

**安全取舍：** 密码登录关闭时，上述操作只靠登录会话保护；登录本身走 nas-auth（Google / 微软的两步验证）。恢复密码登录（`EBK_AUTH_ENABLE_INTERNAL_AUTH=true`）后自动回到要密码。

**合上游注意：** 上游若新增「要当前密码确认」的操作，默认会对空密码账号失败，要不要纳入本条逐个判断。

---

## 进度总览

| # | 需求 | 状态 |
|---|------|------|
| 1 | 信用卡额度 | 🟢 已完成 |
| 2 | 账户信息卡片 | 🟢 已完成 |
| 3 | 调整余额入口 | 🟢 已完成 |
| 4 | 记账页显示余额 | 🟢 已完成 |
| 5 | 记住上次账户 | ❓ 待定 |
| 6 | 小键盘布局 | 🟢 已完成 |
| 7 | 详情编辑/删除 | 🟢 已完成 |
| 8 | 点击时间默认日期 | ❌ 已回滚（无效改动） |
| 9 | 分类默认展开 | 🟢 已完成 |
| 10 | 全局动画加速 | 🟢 已完成 |
| 11 | 小键盘点击卡顿（touch-action 修复） | 🟢 已完成 |
| 12 | 离线缓存 | ❌ 暂缓 |
| 13 | cron 锁完成后释放 | 🟢 已完成 |
| 14 | OIDC 新用户默认币种 CNY | 🟢 已完成 |
| 15 | 关闭密码登录时敏感操作免输密码 | 🟢 已完成 |
| 16 | 单笔交易改删的可选版本校验 | 🟢 已完成 |

> 2026-10-26 合并上游 v2.1.1 后，#1 已转为上游原生能力（fork 只留旧数据读兼容），其余条目的代码 delta 仍在 `src/` / `pkg/` 的 46 个文件里，见下节。

---

## 附：上游 v2.1.1 合并后的 delta 现状（2026-10-26）

- 同步：merge commit `ce8de48b`（父 `e92dae4f` + 上游 `v2.1.1` = `3dcc316e`），313 个上游 commit，719 文件变更；`main` 已重置到 v2.1.1。
- **fork delta = `git diff origin/main custom`：46 文件 / 约 +1.3k 行（含本文件与 `CLAUDE.md` 的更新；合并当时是 +1332 −247）**。其中 `.gitea/workflows/` 5 个、`CLAUDE.md` / `FORK.md` / `LICENSE` / `README.md` 属 fork 自带；代码部分是下面这些能力。
- #1 信用卡额度：模型采用上游实现；保留 `pkg/models/account.go` 的旧字段读兼容及移动端账户列表同时展示两项的定制（见第一节）。
- 仍为 fork delta 的：#2 账户信息卡（`src/views/*/transactions/ListPage.vue`）、#3 调整余额（`pkg/services/transactions.go`、`pkg/models/transaction.go`、`src/stores/transaction.ts`）、#4 记账页余额（`src/views/*/transactions/EditPage.vue`、`.../list/dialogs/EditDialog.vue`）、#6 小键盘布局（`src/components/mobile/NumberPadSheet.vue`）、#7 详情编辑/删除、#9 分类默认展开（`TreeViewSelectionSheet.vue`）、#10 动画加速（`src/styles/mobile/override/_framework7.scss`）、#13 cron 锁（`pkg/cron/cron_job.go`）、#14 CNY 默认币种（`pkg/services/users.go`）、#15 免密敏感操作（`pkg/api/tokens.go`、`pkg/api/data_managements.go`、`PasswordInputSheet.vue` 等）。
- 合并后验证与遗留：Go 测试 / `go vet` / `vue-tsc` / 38,606 项前端测试 / 生产 build 通过；全目录 ESLint 因本机内存不足未跑完（改动文件级通过），`npm audit` 8 项漏洞未处理。
- 2026-11-25 前端依赖更新：Vite 8.2.6、Vitest 5.0.5、DOMPurify 3.4.18，保留锁文件的 Linux 原生包 libc 约束。全新安装、类型检查、38,606 项前端测试和生产构建通过。同次审计未标记这三项，其他依赖仍有 23 项待评估。

## 附：上游 v2.2.0 同步

- 将上游正式标签 v2.2.0（`056a1ea2`）合入 `custom`。保留账户信息卡、余额调整和 OIDC 免密码确认定制，并采用上游批量新增、交易附件标记和新版反馈组件。
- 依赖锁文件以上游版本为基础。Vite 更新到 8.3.5，Vitest 为 5.0.5，继续将 DOMPurify 锁定到 3.4.18。
- 升级时应用自动创建导入预设表。v2.2.0 仍支持旧格式 API／MCP 令牌，上游预告 v2.3.0 将移除该兼容。
- 首版 NAS 上线通过健康检查和现有 API／MCP 令牌验证。SQLite 完整性通过，13,768 笔交易与迁移前一致。

## 十一、桌面交易操作

- 可编辑交易打开即进入编辑状态。关闭弹窗丢弃草稿，保存时提交。受日期范围限制的交易仍以只读方式打开。
- 复制从已保存的原单恢复表单，保留收支金额和转账两端金额。打开即编辑的定制改动曾在复制时触发金额联动，把收支金额清零。
- 交易列表和图库的「每页交易数」位于左侧筛选栏的交易类型下方，沿用现有偏好保存选择。
- 单笔新增、修改及批量新增的金额框可直接输入算式。勾选计算只更新表单，保存自动计算。无效算式就地提示，转账的两栏独立校验。

## 十二、单笔交易的并发保护

单笔交易详情 `GET /api/v1/transactions/get.json` 可传 `with_revision=true&with_pictures=true`，响应增加 `revision`。客户端应将它作为不透明值，和刚看到的交易 ID 一起保存。

条件修改或删除时，把原来的顶层 `id` 换成 `"ifMatch":{"id":"<交易ID>","revision":"<原版本>"}`。修改请求的其他字段照旧。两种 ID 形式互斥，旧服务会因缺少顶层 ID 拒绝条件请求。普通客户端仍传原有的顶层 `id`，无需版本字段。

版本覆盖所属用户、精确的交易时间、金额、账户、分类、备注、位置、隐藏标记、标签及图片关联，转账还包括另一端。写事务在调整余额和关联记录前重新核对，冲突时返回 HTTP 412 和错误码 `205049`。应重新读取原笔、确认差异，再决定是否提交。没有收到明确响应时先核对结果，避免重放。

验证使用 `CGO_ENABLED=1 go test ./pkg/api -run 'TestConditional|TestRevision'`，覆盖临时 SQLite、MCP 新增预演、实际新增、同秒变更、原笔冲突、转账对端和普通客户端。

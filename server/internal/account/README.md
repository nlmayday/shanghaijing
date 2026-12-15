# server/internal/account

归属：B。

账号与会话。

- 会话、票据、顶号确认存在 Redis（`persist/README.md` §6），会话版本以 PostgreSQL 为准；有效期读 `ACCOUNT-SESSION-V1`。
- 一个账号只有一个权威会话（P1-B10，`takeover.go`）：登录时账号有角色在线（`lease:acct`）回 `TAKEOVER_REQUIRED` 与顶号令牌；否则登录就绪并取代之前的会话。确认顶号按令牌记下的版本比较加一，经 `ConnectionEnder`（网关）结束旧连接并等旧角色离开存档后才签发新会话。
- 选角时本会话自己的租约直接签票（接回）；被取代会话的租约先清理，仍在回 `AUTH_CHARACTER_SETTLING`。
- 角色删除与恢复（P2-B16，`lifecycle.go`、`delete.go`、`reverify.go`）：删除要角色名与再验证令牌（`ReverifyIdentity` 校验密码，受登录限流约束，令牌一次性、绑会话版本与角色、有效期 `reverify.ttl_ms`）；进入回收期后角色仍在角色列表里、仍占原槽位，不能选角（`CHARACTER_PENDING_DELETE`），资产不动；回收期内可免费恢复到原槽位；30 日内最多删 3 次（`account/deletion`）。到期由 `RunPurge` 永久删除：名字保留 30 天，实例与账本按 ID 保留。三条路径都不重发账号级一次性内容、不移动绑定资产。后续阶段要补的删除前置检查（宗主、悬赏、灵脉战名单、市场托管）列在 `lifecycle.go` 文件头。

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。

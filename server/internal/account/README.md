# server/internal/account

归属：B。

账号与会话。

- 会话、票据、顶号确认存在 Redis（`persist/README.md` §6），会话版本以 PostgreSQL 为准；有效期读 `ACCOUNT-SESSION-V1`。
- 一个账号只有一个权威会话（P1-B10，`takeover.go`）：登录时账号有角色在线（`lease:acct`）回 `TAKEOVER_REQUIRED` 与顶号令牌；否则登录就绪并取代之前的会话。确认顶号按令牌记下的版本比较加一，经 `ConnectionEnder`（网关）结束旧连接并等旧角色离开存档后才签发新会话。
- 选角时本会话自己的租约直接签票（接回）；被取代会话的租约先清理，仍在回 `AUTH_CHARACTER_SETTLING`。

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。

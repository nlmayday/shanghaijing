# server/internal/asset

归属：B。

资产内核：物品实例、钱包、账本、幂等、事务。

| 包 | 内容 |
|---|---|
| `eligibility` | 市场、交易、邮件的转移资格：测试账号（`TEST_ACCOUNT`）与测试来源（`TEST_ASSET`）两条件（P2-B17）；读取测试标记只经 `TestAccounts.IsTestAccount` |
| `instance` | 物品实例与堆叠的位置枚举、登记的迁移边、堆叠规则、根事件校验，以及创建、移动、销毁、拆分、合并五个事务内原语（P2-B01）。原语只经 `instance.Store` 读写，实现是 `persist/itemdb`；事件由 `Op` 收集，提交成功后由调用方发出 |
| `tx` | 资产命令执行器（P2-B03）：信封 `Command`（`FromProto` 从 `AssetCommand` 生成，内容哈希判 `REQUEST_ID_REUSED`）、幂等键 `Key`（角色或账号作用域，DEC-2026-163①）、登记表 `Registry`（每个命令声明幂等键、锁、领域事件、错误码，§19）、`Executor.Execute`（同一发起者按顺序号串行；按类型序加业务锁；结果行与业务变更同一事务；REJECTED/FAILED_FINAL 回滚后另起事务记下；提交阶段出错按 request_id 回查）与 `Executor.Query`（FOUND / IN_PROGRESS / NOT_FOUND）。除 UNKNOWN 外的结果都在 `views.pending_cleared` 带上本 request_id。PostgreSQL 实现在 `persist/requestdb`；处理函数用 `Work.Tx` 建 `itemdb.New`、`walletdb.WithTx` |
| `wallet` | 钱包与账本（P2-B02；PostgreSQL 实现在 `persist/walletdb`，资产命令用 `walletdb.WithTx(tx)` 把分录与其他变更放进同一事务）：`Ledger.PostIn` 在调用方事务里按钱包 ID 升序加行锁、锁内查余额、每笔变动写一条不可变分录并改余额，提交后 `Announce` 发 `wallet.entry.posted`；`ReverseIn` 冲正（新分录 `business_type = REVERSAL`、`business_id` 为原分录 ID、`leg` 同原分录，引用原分录，每条只冲正一次）；`OpenCharacterWallet` 只开角色维度币种（玄玉没有入口）；`Reservations` 是地图循环内存里的预留额（可用 = 余额 − 预留，事务结束释放）。没有直接设置余额的函数。`GM`、`TEST` 来源的入账只进测试账号的钱包（ISS-230 暂定），测试标记只经 `TestAccounts`（`persist/accountdb.Store.IsTestAccount`）读取，且只在开事务之前读（`Ledger.TestMarks`，结果传给 `PostIn`/`ReverseIn`）：它走连接池，事务持有连接与行锁时再取连接，并发下会把池耗尽而死锁 |

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。

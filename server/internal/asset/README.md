# server/internal/asset

归属：B。

资产内核：物品实例、钱包、账本、幂等、事务。

| 包 | 内容 |
|---|---|
| `eligibility` | 市场、交易、邮件的转移资格：测试账号（`TEST_ACCOUNT`）与测试来源（`TEST_ASSET`）两条件（P2-B17）；读取测试标记只经 `TestAccounts.IsTestAccount` |
| `instance` | 物品实例与堆叠的位置枚举、登记的迁移边、堆叠规则、根事件校验，以及创建、移动、销毁、拆分、合并五个事务内原语（P2-B01）。原语只经 `instance.Store` 读写，实现是 `persist/itemdb`；事件由 `Op` 收集，提交成功后由调用方发出 |

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。

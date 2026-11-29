# P1-D21 毕业周期全量仿真提速报告

依据：DEC-2026-104⑤（百万角色全量 30 分钟内）；`docs/tasks/P1/proposal-d20.md`“第二步正式复测”（单独计时 38 分 26 秒）。本任务只改实现，不改口径：样本量、精度、随机流、判定规则全部不变，报告除生成时间一行外逐字节相同。

## 0. 结论

| 项 | 优化前（`origin/main` a75a3f6） | 优化后 | 倍数 |
|---|---|---|---|
| `shj-sim graduation -samples 20000` | 42.72 s | 8.95 s | 4.8× |
| `shj-sim graduation -samples 100000` | 175.52 s | 42.80 s | 4.1× |
| `shj-sim graduation -samples 1000000`（独占单独计时） | 38 分 26 秒（P1-D20 记录） | **7 分 4 秒**（424.27 s） | 5.4× |
| 报告（2 万、10 万、100 万） | — | 与优化前除生成时间外逐字节相同 | — |

百万全量 7 分 4 秒，低于 30 分钟目标。

机器：Apple M4 Pro，12 核，GOMAXPROCS 12。种子 1，正式配置（配置哈希 `a280c68ee5b41ed52cd002577a93a3f4517e1f249ba71ff14cc8cc09d42b1c16`）。

## 1. 剖析（优化前，10 万样本）

新增 `shj-sim -cpuprofile <文件>`（`server/cmd/shj-sim/profile.go`），对 `graduation -samples 100000` 取样。机器空闲时单独运行，用时 175.49 s，样本合计 1345.79 s（平均 7.7 核）。前十个函数（按自身耗时）：

| # | 函数 | 自身 | 自身占比 | 累计占比 |
|---|---|---|---|---|
| 1 | `runtime.usleep` | 304.77 s | 22.65% | 22.65% |
| 2 | `band.(*Stock).dpStep` | 298.50 s | 22.18% | 36.06% |
| 3 | `band.(*Stock).dp` | 276.70 s | 20.56% | 57.69% |
| 4 | `runtime.madvise` | 128.37 s | 9.54% | 9.54% |
| 5 | `band.(*Stock).dpStep.func1` | 85.33 s | 6.34% | 6.48% |
| 6 | `band.(*Stock).roleIdx` | 61.24 s | 4.55% | 4.63% |
| 7 | `runtime.pthread_kill` | 33.40 s | 2.48% | 2.48% |
| 8 | `runtime.pthread_cond_wait` | 23.08 s | 1.71% | 1.71% |
| 9 | `band.(*Stock).freeQ` | 21.04 s | 1.56% | 2.36% |
| 10 | `runtime.asyncPreempt` | 18.74 s | 1.39% | 1.39% |

累计口径：`sim.(*condChar).check`（每次库存改进后判定 15 个装备条件组合）58.13%，`runtime.(*mheap).allocSpan` 11.68%。`usleep`、`madvise`、`pthread_*` 是堆分配锁竞争与向系统取页：内存剖析显示 G3 每 2000 名角色分配 320 MB，其中 83% 是 `band.(*Stock).dp` 为每个尝试的套装组合分配的 16 KB 回溯表（只有 `Assign` 需要，失败的组合白分配），其余主要是每名角色新建的库存表。

预期中的“装备生成”不是热点：`streamDraw` 与掉落抽取合计不到 1%。

另有一次 10 万样本剖析与另一 agent 的 `make check` 重叠（用时 5 分 38 秒，平均 3.8 核），热点排序相同，不作计时依据。

## 2. 优化项

| # | 改动 | 位置 | 依据 |
|---|---|---|---|
| 1 | 条件组合剪枝：去掉一个条件只会放宽判定（套装件、等效件都在自由表里，资质 0 级表含全部件，品阶、词条下限降为 0），所以子组合不成立时它的超组合必不成立，不再求解；按组合编号升序判定，子组合总是先定 | `sim/graduation_cond_char.go` `check`、`skip` | 剖析：`check` 占 58% |
| 2 | `graduation` 只读终止组合的时刻：只判终止组合内的单条件与终止组合本身（`stopOnly`）；`graduation-conds` 仍判全部 15 个组合 | `sim/graduation_unify.go` `runBandTarget` | 同上 |
| 3 | `Assign` 先用不记回溯的 DP 找到第一个成立的组合，再对它重跑一次带回溯的 DP；回溯表放在库存里复用 | `rules/item/band/stock_dp.go`、`stock.go` | 剖析：`allocSpan`、`madvise` |
| 4 | 每个工作协程复用一份角色与库存（`Stock.Reset`），不再每名角色新建 | `rules/item/band/stock.go`、`sim/graduation_cond_char.go`、`sim/graduation_unify.go` | 同上 |
| 5 | 工作协程按完成先后取下一名角色（原子计数），代替固定交错分配；每名角色的随机流只由编号决定，结果按编号写回，与分配方式无关 | `sim/graduation_unify.go` `run` | G3 角色时长差别大，固定分配尾部空等 |

`rules` 仍无全局状态、确定性不变：库存的回溯表是该实例自己的暂存（文档注明库存不可并发使用，原本每个角色、每次 `Judge` 各有一份）。

试过把 DP 每层的候选预先展开（避免每个状态重复查表），基准上与原实现持平，未采用。

## 3. 等价性测试

每项优化前先写，优化后保持通过：

| 测试 | 内容 |
|---|---|
| `sim.TestGraduationReportEquivalent` | 正式配置、种子 1、2 万样本：优化路径与参考路径（`refJudge`：每次改进判定全部组合、固定交错、每名角色新建库存）的 `graduation` Markdown 与 JSON 报告逐字节相同。2 万样本只在非 race 步骤（`check-go-norace`）跑，`-race` 下 200 |
| `sim.TestGraduationCondsEquivalent` | 同上，`graduation-conds` 报告（2000 样本；`-race` 下 100），覆盖剪枝在全部 15 个组合上的判定 |
| `band.TestStockMatchesReference` | 优化前的求解器原样保留在测试里作参考；400 个随机库存 × 24 件 × 16 个条件组合（138 112 次，41 181 次成立），`Feasible`、`Assign` 的结论与所选件逐一相同 |
| `band.TestStockResetLikeNew` | 重置后复用的库存（含复用的回溯表）与新建库存的 `Add`、`Assign` 结果相同（先以空实现的 `Reset` 在断言上失败） |
| `shj-sim.TestCPUProfileFlag` | `-cpuprofile` 写出非空剖析文件（先在断言上失败：未知参数退出码 2） |

为确认等价性测试能抓到错误，临时把剪枝条件写反（子组合成立时跳过），`TestGraduationCondsEquivalent` 在断言上失败（报告不同），恢复后通过。

另用优化前后的二进制直接比对：2 万、10 万、100 万样本的报告除“生成时间”一行外逐字节相同（JSON 去掉生成时间后相同）。100 万结果与 P1-D20 第二步正式复测一致：G2 P50 / P90 32.66 / 58.36，G3 114.12 / 260.10。

## 4. 基准

`go test -bench`，Apple M4 Pro，机器空闲时：

| 基准 | 优化后 | 参考（优化前路径） |
|---|---|---|
| `sim.BenchmarkGraduationG2`（2000 角色，一个档位目标） | 9.0 ms，2.5 MB，9.6 千次分配 | 35.9 ms，45.1 MB，35.3 千次分配 |
| `sim.BenchmarkGraduationG3` | 188 ms，3.2 MB，23.1 千次分配 | 760 ms，56.9 MB，52.7 千次分配 |
| `band.BenchmarkStockAssign`（4+2 只在最后一对套装成立） | 20.0 µs，32 B，1 次分配 | 20.7 µs，131 KB，9 次分配 |
| `band.BenchmarkStockFeasible`（15 个组合） | 19.1 µs，0 分配 | 18.2 µs，0 分配（DP 本身未改，差异在测量噪声内） |

sim 基准的“参考”走 `refJudge` 路径，内含优化 3 的库存；它与优化前的差别只在分配（G3 2000 角色优化前 320 MB）。

## 5. 优化后剖析（10 万样本，空闲单独运行）

用时 42.79 s，样本合计 335.18 s（平均 7.8 核）：

| # | 函数 | 自身占比 | 累计占比 |
|---|---|---|---|
| 1 | `band.(*Stock).dp` | 32.98% | 86.88% |
| 2 | `band.(*Stock).dpStep` | 29.35% | 53.79% |
| 3 | `band.(*Stock).dpStep.func1` | 11.13% | 11.15% |
| 4 | `band.(*Stock).roleIdx` | 9.32% | 9.33% |
| 5 | `band.(*Stock).freeQ` | 3.11% | 4.26% |
| 6 | `runtime.madvise` | 2.08% | 2.08% |
| 7 | `band.(*Stock).setCount` | 2.04% | 2.30% |
| 8 | `sort.Search` | 1.32% | 1.35% |
| 9 | `band.(*Stock).freeIdx` | 1.14% | 1.14% |
| 10 | `sim.(*gradWorld).streamDraw` | 0.76% | 3.00% |

分配与锁竞争（`usleep`、`madvise`）从约 35% 降到 2%；剩下的几乎全是六条件 DP 本身（`check` 累计 86.57%）。再提速的方向：按库存改动的部位只重算受影响的 DP 层，或对“该组合上次不成立且本次改进的表项不在它的候选里”的判定直接沿用结论。目前已达标，未做。

## 6. 百万全量单独计时

```sh
cd server && go build -o $OUT/shj-sim ./cmd/shj-sim && cd ..
$OUT/shj-sim graduation -config $PWD/data/config -samples 1000000 -out 1m.md -json 1m.json
```

| 次 | 开始 | 用时 | 期间其他进程 |
|---|---|---|---|
| 第 1 次 | 12:12:41 | 10 分 31 秒（631.16 s，user 4516.75 s） | 12:13–12:21 另一 agent 的 `make check`（`calc.test`、`sim.test`、`shj-sim.test` 等，多时占 5 核以上），作废 |
| 第 2 次（计入） | 12:23:38 | **7 分 4 秒**（424.27 s，user 4721.74 s） | 开跑前确认没有其他 `shj-sim`、`go test`；每 15 秒采样一次，只在 12:30:25 有一个 `node` 进程占约 2 核（不足 15 秒），其余时间独占 |

两次报告除生成时间外逐字节相同。

## 7. 结论型测试改造（`gmapi/calc`，只改测试）

| 测试 | 原来钉死 | 改为 |
|---|---|---|
| `TestCalcGraduationCycleFormal` | G1 五境界全部 PASS、G2 BLOCKING；G2 强化占比按 275 ÷ 40 = 6.875 小时；G1 炼气占比 3000 bps | 每行判定由该行自己的 P50 / P90 与目标推出（00§5）；G1 炼气与 G2 两行用同一输入直接跑 `shj-sim` 再经同一换算，整行（目标、分位数、强化占比与红线、判定、来源、流量）须相等 |
| `TestListReviewItemsSetItems` | g2-four-set、g3-six-set 都满足（DEC-2026-112） | 满足与否由该项列出的基准 P50 / P90 与目标推出 |
| `TestListReviewItemsFormal` | 炼气黄级凡品魂比值 0.96、封顶 24 灵石；碎片 24 个结果、首个键名、设计取舍句 | 每个格子的价目比值与封顶成本按 `sim.RepairCapRows` 从当前配置计算，满足与否 = 无格子封顶后超限；碎片结果数与键名按 `sim.FragmentCombos`，设计取舍句只在有组合供不应求时出现 |
| `TestCalcGrowthTimeFormal` | 节点 20 修为 704000、设计 140 小时、93–94 天 | 按 `sim.GrowthArrivals` 从当前配置计算后比对 |
| `TestCalcRewardLedgerFormal`、`TestCalcRewardLedgerQuestOccupancy` | 主数值表的上限与用量 | 保留为**配置快照测试**：注释标明，失败信息带“配置快照测试：改配置时同步更新本期望” |

改造后的测试仍会抓错：把对照用的种子改为 5+1，`TestCalcGraduationCycleFormal` 在两行比对上失败，恢复后通过。`gmapi` 代码未改，未碰 WorldDebugger 与 contract 相关文件。

## 8. 只记录的数字

本任务不改任何数值口径，报告内容未变，没有前后不同的记录数字。新增基准的数字见 §4。

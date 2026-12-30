# 基准基线

- `baseline-linux-arm64.txt`：开发机 Docker（linux/arm64）上跑出的基线，84 个基准各 5 次（比较时取最小）。
- `overrides.txt`：个别基准的放宽门槛，由 `shj-check bench -overrides` 读取；没列的基准用 `BENCH_MAX_SLOWDOWN`（30%）。

## 怎样跑

`make check-bench`（完整 `make check` 与 `check-main` 里会跑，`check-quick` 不跑）：本机交叉编译各包测试二进制，
拷到开发机临时目录，在一次性容器里逐个运行，结果与基线比较。跑前跑后把 `docker system df` 与 Docker 数据目录的
`df` 打印到标准错误；无论成败都删容器与临时目录，不建卷；开发机上没有基准镜像时才拉取，跑完删掉。
开发机连不上（或没设 `SHJ_DEV_HOST`、不是 linux/arm64）时打印“跳过”并以 0 退出，不挡 `check-main`。
`caps.txt` 是绝对上限（不依赖基线）：`BenchmarkWalletPost` ≤ 2 ms（P2-B02）。它要连开发机库，所以与别的基准一起在开发机的容器里同机跑，连库地址由 Makefile 的 `STORE_ENV` 机制给出（口令由 Makefile 读口令文件，经 ssh 标准输入进容器，不上命令行）；没有口令文件或库不通时这一项不测，不算失败。
`make check-persist`（P2-B04，故障注入入口）同样进 `check-main`，开发机库连不上时记“跳过”。

## 为什么两项放宽到 50%

2026-12-30 在开发机上（当时还有别的容器在跑，负载约 3.8）相同代码跑了两轮基线，两轮之间：

- `scene.BenchmarkAreaTick/targets=32`：+34.5%
- `scene.BenchmarkSettleDotKernel`：+44.8%（反向比较）

两项都是微基准（百纳秒到微秒级），对机器负载敏感，同一份代码就超过 30%。其余 82 项两轮一致。
所以只这两项放宽到 50%，其余仍 30%。连续三次 `check-main` 稳定后收回 30%（删 `overrides.txt` 里对应行；这是人工操作，不是自动的）。

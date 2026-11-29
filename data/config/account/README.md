# data/config/account

账号基础（CFG-ACCOUNT）。归属：D（`docs/tasks/README.md`§2）。Schema 在 `data/schema/account/`（P0-D07），字段只写到 `06_data/04` 已列出的为止；没有字段清单的表是只有公共元数据的骨架，缺口见 `docs/tasks/ISSUES.md`。

## 正式数据由哪个阶段录入

- P1：`slots`、`names`、`deletion`（FR-ACC、FR-ROLE-001）
- P1-S02：登录限流参数集 `params/ACCOUNT-AUTH-RATE-V1`（DEC-2026-106②，Schema 在 `data/schema/account/params/`）
- P1（ISS-150 裁决）：账号名与密码长度、Argon2id 参数 `params/ACCOUNT-PASSWORD-V1`（B 线按裁决录入，D 线复核）
- P2：`inventory_rules`（背包、仓库、地面掉落时限，FR-BAG、FR-WH）；P5：`mail`（FR-MAIL）

阶段与需求编号见 `docs/tasks/README.md`§1；录入前先读该阶段的任务文件。

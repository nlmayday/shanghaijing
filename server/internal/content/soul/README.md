# server/internal/content/soul

归属：F。

兽魂神通的行为（`api.SkillBehavior`，神通是 `skills` 里 `soul_owner` 非空的一行）与兽魂被动、异变效果的处理器（`api.EffectHandler`），P3 起。

重型神通必须有前摇和可见预警，可以被打断或躲开（`AGENTS.md`§4）：前摇与预警由内核按配置执行，行为模块不能跳过。规则见上一级 `README.md`。

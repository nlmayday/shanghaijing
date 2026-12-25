# P2-D07 主线第一章文案键清单

主线第一章（MQ101–MQ106）配置里用到的全部文案键与中文文本，供前端加进 `web/src/i18n/locales/zh-CN*.ts`。任务文件里只放键，不放中文。

- 对白按 `03_content/09`§2 的剧情节拍改写，不是原文；键与原文行号对应：`loc.dialogue.mq101.a01` 对应 `D_MQ101_A01`，依此类推。
- 每句不超过 70 字（`server/internal/gamedata/formal/p2d07_test.go` 读本表核对）。
- 类型：A 接取、M 过程、S 系统提示、C 完成。说话者为“系统”的行显示成系统提示，“玩家”的行是玩家台词（选择项或旁白）。
- 本任务没有新增或改名 `loc.tutorial.*` 键，`web/src/i18n/tutorial-copy.test.ts` 不受影响。

## 对白（24 个）

| 键 | 说话者 | 类型 | 中文 |
|---|---|---|---|
| `loc.dialogue.mq101.a01` | 陆沉舟 | A | 先把路认清，再去认敌人。雾里动的东西，未必都要拔剑。 |
| `loc.dialogue.mq101.m01` | 系统 | S | 锁定狐灵，留意它出手前的动作；击败后拾取绑定武器。 |
| `loc.dialogue.mq101.c01` | 陆沉舟 | C | 这块行路玉只说明你从这里起步，对错要你自己去证明。 |
| `loc.dialogue.mq101.c02` | 玩家 | C | 那我往后走的每一步，都会留下自己的凭据。 |
| `loc.dialogue.mq102.a01` | 陆沉舟 | A | 这阵子的狐火不往林里引人了，反倒成群往古祠外头退。 |
| `loc.dialogue.mq102.m01` | 玩家 | M | 火痕都朝外，旁边还有一道重物拖出来的沟。 |
| `loc.dialogue.mq102.m02` | 鹿青崖 | M | 只说迁徙，等于什么都没说。先弄清它们在躲什么。 |
| `loc.dialogue.mq102.c01` | 鹿青崖 | C | 把方向记好。异兽觉出的变化，往往比人早一步。 |
| `loc.dialogue.mq103.a01` | 阿绫 | A | 断尾石昨夜裂开了，裂口齐得很，不像山魈抓出来的。 |
| `loc.dialogue.mq103.m01` | 系统 | M | 石后有新撬的痕迹，山魈不过是占了这块地方。 |
| `loc.dialogue.mq103.m02` | 玩家 | M | 封泥是从里面破开的，边上还留着铜器压出的圆印。 |
| `loc.dialogue.mq103.c01` | 阿绫 | C | 有人开过古祠，既不想被人发现，也不管让谁替他背锅。 |
| `loc.dialogue.mq104.a01` | 白砚 | A | 本命不是把一头兽收来使唤，是借一段安稳的魂影同行。 |
| `loc.dialogue.mq104.m01` | 白砚 | M | 穷奇擅攻，玄武擅守，九尾擅惑。三个都试过再定。 |
| `loc.dialogue.mq104.s01` | 系统 | S | 本命与你永久绑定，最高可成长到宝品；每次大境界突破后，第一次重选免费。 |
| `loc.dialogue.mq104.c01` | 白砚 | C | 记住今天的感觉。契合靠的是理解，不是占有。 |
| `loc.dialogue.mq105.a01` | 闻溪照 | A | 妖卫守着的不是宝箱，是一扇不该随手打开的门。 |
| `loc.dialogue.mq105.s01` | 系统 | S | 离开红色预警区域；成功躲开一次重击即可完成机制目标。 |
| `loc.dialogue.mq105.m01` | 闻溪照 | M | 它甲片缝里沾着黑水的铜锈，有人从泽地那边过来过。 |
| `loc.dialogue.mq105.c01` | 闻溪照 | C | 带走线索，别动封门的东西。门后该不该开，还说不准。 |
| `loc.dialogue.mq106.a01` | 陆沉舟 | A | 狐王露面时，别急着把罪名扣在它头上，先看它在守护什么。 |
| `loc.dialogue.mq106.m01` | 系统 | S | 当前没有公共事件，可改为调查三处月祠残影来推进主线。 |
| `loc.dialogue.mq106.m02` | 玩家 | M | 器形出自黑水，上面的刻纹却在抽取青丘的灵息。 |
| `loc.dialogue.mq106.c01` | 陆沉舟 | C | 去黑水泽吧。不是去问谁有罪，是去查这件器物的来历。 |

## 通用选择项

| 键 | 用处 | 中文 |
|---|---|---|
| `loc.dialogue.ch1.nod` | MQ101、MQ104 的第二个选项（不影响结果） | （点头示意） |
| `loc.dialogue.ch1.opt_go` | MQ104 的确认选项（不影响结果） | 我明白了，这就去试。 |

## 任务名

| 键 | 中文 |
|---|---|
| `loc.quest.mq101.name` | 山海初行 |
| `loc.quest.mq102.name` | 狐火不语 |
| `loc.quest.mq103.name` | 断尾石 |
| `loc.quest.mq104.name` | 三魂试契 |
| `loc.quest.mq105.name` | 妖卫之门 |
| `loc.quest.mq106.name` | 月祠真影 |

## 任务目标描述

| 键 | 中文 |
|---|---|
| `loc.quest.obj.obj_mq101_meet` | 与引路人陆沉舟交谈 |
| `loc.quest.obj.obj_mq102_trace_1` | 调查第一处狐火痕迹 |
| `loc.quest.obj.obj_mq102_trace_2` | 调查第二处狐火痕迹 |
| `loc.quest.obj.obj_mq102_trace_3` | 调查第三处狐火痕迹 |
| `loc.quest.obj.obj_mq103_find` | 找到断尾石 |
| `loc.quest.obj.obj_mq103_kill` | 击败占据断尾石的山魈 |
| `loc.quest.obj.obj_mq104_trial` | 听白砚讲解三种本命 |
| `loc.quest.obj.obj_mq105_kill` | 击败青丘妖卫 |
| `loc.quest.obj.obj_mq105_dodge` | 躲开妖卫的一次重击 |
| `loc.quest.obj.obj_mq106_alt_1` | 调查第一处月祠残影 |
| `loc.quest.obj.obj_mq106_alt_2` | 调查第二处月祠残影 |
| `loc.quest.obj.obj_mq106_alt_3` | 调查第三处月祠残影 |

## 奖励包名与地标名

| 键 | 中文 |
|---|---|
| `loc.quest.reward.bundle_mq101` | 山海初行·奖励 |
| `loc.quest.reward.bundle_mq102` | 狐火不语·奖励 |
| `loc.quest.reward.bundle_mq103` | 断尾石·奖励 |
| `loc.quest.reward.bundle_mq104` | 三魂试契·奖励 |
| `loc.quest.reward.bundle_mq105` | 妖卫之门·奖励 |
| `loc.quest.reward.bundle_mq106` | 月祠真影·奖励 |
| `loc.world.landmark.qh_duanwei` | 断尾石 |

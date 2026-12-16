# 美术资源的存放、命名与发布

本文规定游戏用到的图片怎样命名、放在哪里、怎样发布。目标有三个：

- 资源可以整体放到对象存储或 CDN（如 OSS），不走游戏服务器。
- 换皮时不改代码。
- 每张图能查到来源和版本。

资源 ID 的格式与资产状态以 `03_content/13`（§2、§12、§13）为准，本文只补存放与发布的工程约定。用户 2026-12-16 要求。

## 1. 三个原则

1. **代码只认资源 ID，不认路径。** 客户端经资源清单（`manifest.json`）把 ID 换成文件地址。代码、配置、任务文件里不写图片路径。原先的开发预览例外（`qmj-dev.ts`）已在主角正式序列帧接入时取消（2026-12-16）。
2. **一个 ID 对应一份运行文件，加一份可选的同名说明文件。**
   - 单张图：`<ID>.webp`。
   - 序列帧图集：`<ID>.webp` 加 `<ID>.json` 帧表（第 4 节）。
3. **资源包是纯静态文件。** 清单和全部图片可以原样上传到任何静态托管，客户端只需要知道资源包的根地址（第 5 节）。

## 2. 资源 ID

格式：`{域}_{对象}_{变体}_{资产类型}_V{三位版本}`。

- 域：CHR、SKL、EQP、SOL、MON、ENV、VFX、UI、CIN（`03_content/13`§2）。
- 对象：取配置表里的稳定编号并去掉连字符，例如 M101、QMJM、EQLQWPNQM。
- 变体：没有真正的变体时写 `DEFAULT`。外观变体、皮肤也写在这一段，例如 `CHR_QMJM_SKINXUE_SPRITE_V001`。
- 资产类型：ICON、PORTRAIT、ART、SPRITE、TILESET、LANDMARK、GROUND、DECOR、EMBLEM、FX 等。
- 版本：重画或改规格时加一（V001→V002），旧版本保留，可以回滚。

角色、怪物的动画全部动作合在一个 SPRITE 里，例如 `MON_M101_DEFAULT_SPRITE_V001`。不按动作拆 ID，动作写在帧表里。

## 3. 本机美术目录 `art/`（不进 git）

```text
art/
  <类别>/<资源ID>.png        定稿运行图（打包工具从这里取；现有类别目录不变）
  _src/<资源ID>/             这个 ID 的全部工作文件
    prompt.md                提示词、参考图、生成工具与模型、人工修改记录、日期
    ref/                     参考图
    raw/                     网页或模型原始输出（按批次、日期命名）
    frames/                  切好的单帧（序列帧资源才有）
    review/                  审图用的小样、动图
  _prompts/                  批量出图的提示词文件（如 DEC173-ANIM-WEB.md）
  _wip/                      旧的试验目录，只读；新工作不再往里放
```

- 定稿后只改两处：`art/<类别>/<资源ID>.png`（或图集加 `.json`），以及 `ASSET_LICENSES.csv` 的一行。
- `_src/<资源ID>/` 里能找到这张图怎么来的。换版本时开新 ID 目录，不覆盖旧的。
- 序列帧的类别目录统一用 `art/sprites/`。管线（P2-D16）只把同时有 `<ID>.png` 和 `<ID>.json` 的序列帧当正式图；只有图没有帧表的告警并跳过，照旧用 Flare 或占位。定稿进 `art/sprites/` 的同一笔提交里，要把 `ASSET_LICENSES.csv` 里这个 ID 的许可行从占位改成原创。

## 4. 序列帧图集与帧表

图集规格：

- 每格大小固定：角色、中型怪 224×192；大型怪、首领按需另定，写进帧表。
- 每格的脚底锚点固定，例如 (112,164)。
- 一行一个方向，顺序为 S、SW、W、NW、N、NE、E、SE（屏幕方向）。
- 一列一帧，各动作按列连续排。
- 1 像素深色描边 (28,34,30)，透明底。
- 整张图集任一边不超过 8192 像素（很多显卡的纹理上限）。超了 `make assets` 报错；减小格宽或拆成两张。

帧表 `<ID>.json`：

```json
{
  "id": "MON_M101_DEFAULT_SPRITE_V001",
  "image": "MON_M101_DEFAULT_SPRITE_V001.webp",
  "cell": [224, 192],
  "anchor": [112, 164],
  "scale": 0.73,
  "directions": ["S", "SW", "W", "NW", "N", "NE", "E", "SE"],
  "actions": {
    "idle":   { "first": 0,  "frames": 4, "ms": 1200, "loop": true },
    "walk":   { "first": 4,  "frames": 8, "ms": 800,  "loop": true, "stride_m": 1.3 },
    "attack": { "first": 12, "frames": 6, "ms": 600,  "loop": false, "hit_frame": 3 },
    "hit":    { "first": 18, "frames": 2, "ms": 250,  "loop": false },
    "death":  { "first": 20, "frames": 4, "ms": 800,  "loop": false }
  }
}
```

- 客户端从帧表读格子、锚点、显示比例、动作列和时长，不在代码里写死。
- `hit_frame` 是攻击命中那一帧，用于对齐伤害飘字和受击。
- 缺的动作不写；客户端退回最近的动作，例如没有 attack 就用 idle。

## 5. 发布：资源包与对象存储

`make assets` 产出的资源包：

```text
packs/
  manifest.json                    清单：ID → 文件、尺寸、许可、占位标记；带 build 内容哈希
  <类别>/<资源ID>.<哈希8>.webp      文件名带内容哈希
  <类别>/<资源ID>.<哈希8>.json
  licenses.json
```

- **根地址可配。** 客户端的资源包根地址由部署配置给出，默认 `packs/`（同域）。上 OSS 或 CDN 时改成桶地址，例如 `https://<桶域名>/shj/packs/`，代码不改。
- **格式。** 序列帧打成无损 WebP；其余单张图按各自的压缩档（多为带透明的有损 WebP）。
- **缓存。** 文件名带内容哈希，可以永久缓存；只有 `manifest.json` 不缓存，或者短缓存。图片换了，清单指向新文件名，旧文件留在桶里，不影响旧客户端。
- **跨域。** 图片要给 PixiJS 当纹理，桶需要开 CORS（允许游戏域名 GET），客户端加载时用 `crossOrigin = "anonymous"`。
- **上传。** 部署脚本先传图，再传 `manifest.json`，保证清单生效时图已经在。
- 开发机照旧用同域 `packs/`，不依赖外网。

## 6. 换皮

分两种：

1. **整体换皮**（换一整套美术风格、节日版、渠道版）：做一个皮肤包 `skins/<皮肤名>/manifest.json`，里面的 ID 与基础清单相同、文件不同。客户端先读基础清单，再用皮肤清单覆盖同 ID 的条目；皮肤里没有的 ID 用基础图。换皮只换上传的文件和一项配置。
2. **单件外观**（时装、坐骑外观、付费外观）：这是新的资源 ID（变体段不同），由配置表引用，与整体换皮无关。

皮肤图的许可行写成 `<ID>@<皮肤名>`。

两种都要求帧表的规格（格子、锚点、方向顺序、动作名）与被替换的资源一致，不一致的打包时报错。

## 7. 现状与待办

已有的部分：

- 资源 ID 与校验（`web/src/assets/manifest.ts`）。
- 清单生成、占位与许可检查（`tools/placeholder`）。
- 按 ID 加载、内容哈希版本参数（`web/src/assets/loader.ts`）。
- 资源包根地址目前写死为 `packs/`（`web/src/assets/runtime.ts`）。

待办，前后端恢复后派给对应的线：

| 项 | 线 |
|---|---|
| 资源包根地址改为部署配置，加 CORS 加载 | 前端 |
| 文件名带内容哈希、先图后清单的上传脚本 | 管线 D / 后端 |
| 序列帧 `<ID>.json` 帧表进清单；客户端按帧表播放，取消 `qmj-dev.ts` 里写死的格子与列号（已完成：玩家按门派用 `CHR_<门派>_DEFAULT_SPRITE_V001`，走路周期按帧表 `stride_m` 与单位实际移速；`qmj-dev.ts` 已删除） | 管线 D、前端 |
| 皮肤清单覆盖 | 前端、管线 D，排在上线前 |
| PNG 转 WebP（无损带透明）打包 | 管线 D |

## 8. 资源总表

换皮、补图、查“这张图在哪”时看资源总表 `art/CATALOG.csv`。它是生成的，不手填；改了配置、地图或美术后重新生成即可（2026-12-16 加入）。

**生成。** `make asset-catalog` 生成；`make assets` 最后一步也会生成。读这几处：

- `make assets` 产出的资源清单 `web/public/packs/manifest.json` 与皮肤清单 `packs/skins/<皮肤名>/manifest.json`（没有资源清单时报错，先跑 `make assets`）；
- `data/config`、`data/maps`、`data/assets/registry.yaml` 里出现的资源 ID；
- 文案表 `web/src/i18n/locales/zh-CN*.ts`；
- 本机 `art/`：定稿图与 `_src/<资源ID>/` 工作目录。

总表写在 `art/` 里，和美术原图一样只在开发机上，不进 git，不进资源包，不上传。没有 `art/` 的地方（CI、新检出）跳过。文件是带 BOM 的 UTF-8、CRLF 换行，Excel 直接打开不乱码。表里只有仓库相对路径。代码在 `tools/placeholder/src/catalog.ts`、`catalog-refs.ts`。

**每个资源 ID 一行**（资源清单、配置、地图、资源清单增量、`art/` 里出现过的 ID 的并集），各列：

| 列 | 含义 |
|---|---|
| 资源ID | 第 2 节格式的 ID |
| 中文名 | 按可靠程度查：① 直接引用这个 ID 的配置行的 `display_name_key` / `name_key` 在文案表里的中文；② 同域同对象（如 `MON_M101` 的立绘、原画、序列帧）只有一个已知文案键时沿用；③ 怪物、NPC 的对象段对上 `loc.monster.<模板>.name`、`loc.npc.<编号>.name`。查不到或有歧义留空 |
| 类别 | 按 ID：怪物、人物、NPC（`CHR_NPC…`）、地图地面（ENV 的 ATLAS、GROUND、TILESET）、地标、场景（其余 ENV）、技能图标、技能、物品图标、物品、兽魂、特效、界面、过场 |
| 用在哪 | 引用它的地方，多处用 `; ` 隔开：配置写 `<相对 data/config 的文件> <行 id>`（如 `monster/monster_templates.yaml m101`），地图写 `地图 <地图> <点位 id>`，资源清单增量写 `data/assets/registry.yaml ids` 或 `… flare_sprites`。空表示只有美术、还没有配置引用 |
| 状态 | `正式原创`：清单里不是占位（用的是 `art/` 定稿图）；`Flare 临时`：清单指向 Flare 包 `flare/…`；`生成占位`：工具按 ID 生成的占位图；`缺图`：被引用了，但资源清单里没有这一项 |
| 当前运行文件 | 资源清单里的文件（相对资源包根，带内容哈希）；序列帧后面跟帧表 |
| 定稿源文件 | `art/<类别>/<资源ID>.png`；序列帧写 `art/sprites/<资源ID>.png+json`，`art/sprites/` 里只有图没有帧表的标“缺帧表”；没有写“无” |
| 工作目录 | `art/_src/<资源ID>/`，并注明有没有 `prompt.md`；没有写“无” |
| 许可行 | 清单条目用的 `ASSET_LICENSES.csv` 行：定稿图是 `<资源ID>`，借用 Flare 的是 `<资源ID>@flare`（或 ID 自己那行），占位是 `SHJ_PLACEHOLDER`，Flare 原包是 `FLARE_EMPYREAN_CAMPAIGN` |
| 皮肤 | 覆盖这个 ID 的皮肤包 `skins/<皮肤名>`（第 6 节） |

**换皮时怎样用：**

1. 用 Excel 打开，按“类别”或“用在哪”筛出要换的一批，例如筛 `地图 w01` 得到这张图上的全部地标。
2. “定稿源文件”是要替换的原图位置；“工作目录”里有原来的提示词和参考图，同类新图沿用同一份风格前缀。
3. 整体换皮：把新图按同样的 `<类别>/<资源ID>.png` 放进 `art/_skins/<皮肤名>/`，许可行写 `<资源ID>@<皮肤名>`（第 6 节）。单件替换：定稿图放回原位，许可行改成原创。
4. 重跑 `make assets`，总表随之更新；确认“状态”变成“正式原创”、“皮肤”列出了新皮肤。
5. 状态为 `Flare 临时`、`生成占位`、`缺图` 的行就是还要出图的清单。

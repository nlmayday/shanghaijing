import { useState, type ReactElement } from "react";
import { hasCopy, lookupCopy } from "../../i18n";
import { tb } from "../../i18n/bag";
import { realmNodeLabel } from "../../i18n/realm";
import { tr } from "../../i18n/realm-panel";
import { tw } from "../../i18n/warehouse";
import { Button, Icon, IconButton, ItemSlot, ProgressBar, SlotGrid, Tabs, Window, WindowStack, WindowToolbar } from "../../ui";
import type { BagItem } from "../panels/bag/bag-model";
import { ladderOf } from "../panels/realm/realm-ladder";
import type { ArtsView } from "../panels/realm/realm-model";
import { BAG_FULLER } from "./gallery-panel-samples";
import { SAMPLE_ARTS, SAMPLE_REALM } from "./gallery-realm-samples";
import { CHARACTER_WAREHOUSE } from "./gallery-warehouse-samples";
import "./spec-drafts.css";

// 《窗口通用规格》设计稿（web/src/ui/WINDOW_SPEC.md）：仓库（背包停靠右侧）、境界、功法三张，给总指挥审。
// 审过后各窗口按规格改，届时这份稿子删掉。数据全是写死的示例。

const noop = (): void => undefined;
const CATEGORIES = ["all", "equipment", "soul", "material", "consumable"] as const;
const copyOf = (key: string): string => (hasCopy(key) ? lookupCopy(key) : "");

/** 仓库 10 列 × 8 行可见，背包 8 列 × 9 行可见（规格 5）。 */
const WH = { cols: 10, rows: 8 } as const;
const BAG = { cols: 8, rows: 9 } as const;
const SLOT = 44;
const GAP = 4;
const PAD = 16;
const gridWidth = (cols: number): number => cols * SLOT + (cols - 1) * GAP;
/** 窗口宽 = 格子区 + 滚动条槽 + 两侧留白。 */
const SCROLL_GUTTER = 16;
const winWidth = (cols: number): number => gridWidth(cols) + SCROLL_GUTTER + PAD * 2;
/** 停靠的两扇窗同高（总指挥 2026-12-16）：按较高的背包（工具条 + 9 行）算，仓库格子区下方留出的几像素在格子区里。 */
const DOCK_H = 46 + PAD * 2 + 32 + 8 + BAG.rows * SLOT + (BAG.rows - 1) * GAP + 4;

const STORED: readonly BagItem[] = Array.from({ length: 27 }, (_, i) => {
  const base = BAG_FULLER.items[(i * 5) % BAG_FULLER.items.length] as BagItem;
  return { ...base, instanceId: `w${i}` };
});

function Filter({ active, onChange }: { readonly active: string; readonly onChange: (id: string) => void }): ReactElement {
  return (
    <div className="draft-seg" role="radiogroup">
      {CATEGORIES.map((c) => (
        <button key={c} type="button" role="radio" aria-checked={c === active} className="draft-seg__item" onClick={() => onChange(c)}>
          {tw(`loc.ui.wh.category.${c}`)}
        </button>
      ))}
    </div>
  );
}

function Grid({ items, total, cols, rows, label }: { readonly items: readonly BagItem[]; readonly total: number; readonly cols: number; readonly rows: number; readonly label: string }): ReactElement {
  return (
    <SlotGrid cols={cols} rows={rows} label={label}>
      {Array.from({ length: total }, (_, i) => {
        const item = items[i];
        return item === undefined ? <ItemSlot key={`e${i}`} view="empty" /> : <ItemSlot key={item.instanceId} view="ready" item={item} {...(item.iconId === undefined ? {} : { iconId: item.iconId })} placeholder={{ category: item.category, name: item.name }} />;
      })}
    </SlotGrid>
  );
}

/** 设计稿一：仓库是独立窗口，背包作为另一扇窗口停靠在右侧（规格 7）。 */
export function DraftWarehouse(): ReactElement {
  const [kind, setKind] = useState("character");
  const [cat, setCat] = useState("all");
  const [bagCat, setBagCat] = useState("all");
  const whW = winWidth(WH.cols);
  const bagW = winWidth(BAG.cols);
  const left = Math.round((window.innerWidth - whW - bagW - 8) / 2);
  const top = 120;
  const wh = { ...CHARACTER_WAREHOUSE.capacity, used: STORED.length };
  const bag = BAG_FULLER.capacity;
  return (
    <div data-viewport="hud-pc" data-draft="">
      <WindowStack>
        <Window view="ready" title={tw("loc.ui.wh.title.window")} help={tw("loc.ui.wh.hint")} initial={{ x: left, y: top }} widthU={whW} heightU={DOCK_H} onClose={noop}>
          <div className="draft-win">
            <Tabs
              view="ready"
              variant="window"
              tabs={[
                { id: "character", label: tw("loc.ui.wh.title.character") },
                { id: "account", label: tw("loc.ui.wh.title.account") },
              ]}
              activeId={kind}
              onChange={setKind}
            >
              <div className="draft-win__stack">
                <WindowToolbar info={`${wh.used}/${wh.total}`} filter={<Filter active={cat} onChange={setCat} />}>
                  <IconButton icon="search" label={tw("loc.ui.wh.search")} onPress={noop} />
                  <IconButton icon="sort" label={tw("loc.ui.wh.sort")} onPress={noop} />
                </WindowToolbar>
                <Grid items={STORED} total={wh.total} cols={WH.cols} rows={WH.rows} label={tw("loc.ui.wh.grid.warehouse")} />
              </div>
            </Tabs>
          </div>
        </Window>
        <Window view="ready" title={tb("loc.ui.bag.title")} initial={{ x: left + whW + 8, y: top }} widthU={bagW} heightU={DOCK_H} onClose={noop}>
          <div className="draft-win draft-win__stack">
            <WindowToolbar info={tb("loc.ui.bag.capacity", { used: bag.used, total: bag.total })} filter={<Filter active={bagCat} onChange={setBagCat} />}>
              <IconButton icon="search" label={tb("loc.ui.bag.search")} onPress={noop} />
              <IconButton icon="sort" label={tb("loc.ui.bag.sort")} onPress={noop} />
            </WindowToolbar>
            <Grid items={BAG_FULLER.items} total={bag.total} cols={BAG.cols} rows={BAG.rows} label={tw("loc.ui.wh.grid.bag")} />
          </div>
        </Window>
      </WindowStack>
    </div>
  );
}

/** 境界与功法两页共用一个窗口尺寸，切页签不跳（总指挥 2026-12-16）。 */
const REALM_WIN = { w: 720, h: 500 } as const;

/** 境界阶梯：高境界在上，当前大境界高亮放大并列出四个小阶，节点用 CSS 画。 */
function Ladder({ node }: { readonly node: number }): ReactElement {
  const steps = [...ladderOf(node)].reverse();
  return (
    <ol className="draft-ladder" aria-label={tr("loc.ui.realm.tab.realm")}>
      {steps.map((s) => (
        <li key={s.id} className="draft-ladder__step" data-state={s.state}>
          <span className="draft-ladder__node" aria-hidden="true" />
          <span className="draft-ladder__name">{copyOf(s.nameKey)}</span>
          {s.state === "current" ? (
            <span className="draft-ladder__stages">
              {s.stages.map((st, i) => (
                <span key={s.nodes[i]} className="draft-ladder__pip" data-state={st} title={realmNodeLabel(s.nodes[i] ?? 0)} />
              ))}
            </span>
          ) : null}
        </li>
      ))}
    </ol>
  );
}

function RealmPage(): ReactElement {
  // 修为圆满、突破入口已开的状态（突破按钮在右下角）。
  const r = { ...SAMPLE_REALM, cultivation: { current: SAMPLE_REALM.cultivation.needed, needed: SAMPLE_REALM.cultivation.needed } };
  const expand = r.nextFreeExpand;
  const major = ladderOf(r.node).find((st) => st.state === "current");
  return (
    <div className="draft-realm">
      <Ladder node={r.node} />
      <div className="draft-realm__main">
        <span className="draft-realm__mark" aria-hidden="true">
          {major === undefined ? "" : copyOf(major.nameKey)}
        </span>
        <section className="draft-realm__now">
          <span className="draft-realm__node">{realmNodeLabel(r.node)}</span>
          <ProgressBar view="ready" label={tr("loc.ui.realm.cultivation")} value={r.cultivation.current} max={r.cultivation.needed} />
        </section>
        <section className="draft-card">
          <h3 className="draft-card__title">{tr("loc.ui.realm.next_title", { node: realmNodeLabel(r.nextNode ?? r.node) })}</h3>
          <ul className="draft-list">
            {r.nextUnlocks.map((u) => (
              <li key={u}>{u}</li>
            ))}
          </ul>
        </section>
        {expand === null ? null : (
          <section className="draft-card draft-card--row">
            <span className="draft-dim">{tr("loc.ui.realm.next_expand", { node: realmNodeLabel(expand.node) })}</span>
            <span>{tr("loc.ui.realm.next_expand_slots", { bag: expand.bagSlots, warehouse: expand.warehouseSlots })}</span>
          </section>
        )}
        <footer className="draft-foot draft-realm__foot">
          <span className="draft-dim">{tr("loc.ui.realm.full")}</span>
          <Button label={tr("loc.ui.realm.breakthrough")} state="idle" onPress={noop} />
        </footer>
      </div>
    </div>
  );
}

function ArtsPage({ arts }: { readonly arts: ArtsView }): ReactElement {
  const equipped = new Set(arts.slots.map((s) => s.skillId));
  return (
    <div className="draft-arts">
      <section className="draft-arts__manuals">
        <div className="draft-arts__head">
          <h3 className="draft-card__title">{tr("loc.ui.art.manuals")}</h3>
          <span className="draft-dim">{tr("loc.ui.art.switch_free")}</span>
        </div>
        {arts.manuals.map((m) => (
          <article key={m.id} className="draft-manual" data-active={m.active ? true : undefined}>
            <header className="draft-manual__head">
              {m.iconId === undefined ? null : <Icon id={m.iconId} label={copyOf(m.nameKey)} />}
              <strong>{copyOf(m.nameKey)}</strong>
              {m.active ? (
                <span className="draft-tag">{tr("loc.ui.art.active")}</span>
              ) : (
                <button type="button" className="draft-small-btn" onClick={noop}>
                  {tr("loc.ui.art.switch")}
                </button>
              )}
            </header>
            <ol className="draft-manual__nodes">
              {m.nodes.map((n) => (
                <li key={n.node} data-locked={n.unlocked ? undefined : true}>
                  {n.text}
                  {n.unlocked ? null : <span className="draft-dim"> · {tr("loc.ui.art.node_locked", { node: realmNodeLabel(n.node) })}</span>}
                </li>
              ))}
            </ol>
          </article>
        ))}
      </section>
      <section className="draft-arts__loadout">
        <h3 className="draft-card__title">{tr("loc.ui.art.loadout")}</h3>
        <div className="draft-arts__slots">
          {arts.slots.map((s, i) => {
            const skill = arts.skills.find((k) => k.id === s.skillId);
            return (
              <div key={i} className="draft-skill" data-empty={skill === undefined ? true : undefined}>
                {skill?.iconId === undefined ? <span className="draft-skill__empty">{tr("loc.ui.art.slot_empty")}</span> : <Icon id={skill.iconId} label={copyOf(skill.nameKey)} />}
                <span className="draft-skill__name">{skill === undefined ? "" : copyOf(skill.nameKey)}</span>
              </div>
            );
          })}
        </div>
        <h3 className="draft-card__title">{tr("loc.ui.art.skills")}</h3>
        <div className="draft-arts__pool">
          {arts.skills.map((k) => (
            <div key={k.id} className="draft-skill draft-skill--small" data-equipped={equipped.has(k.id) ? true : undefined} data-locked={k.unlockNode === null ? undefined : true}>
              {k.iconId === undefined ? null : <Icon id={k.iconId} label={copyOf(k.nameKey)} />}
              <span className="draft-skill__name">{k.unlockNode === null ? copyOf(k.nameKey) : tr("loc.ui.art.skill_locked", { node: realmNodeLabel(k.unlockNode) })}</span>
            </div>
          ))}
        </div>
      </section>
      <footer className="draft-foot draft-arts__foot">
        <Button label={tr("loc.ui.art.submit")} state="idle" onPress={noop} />
      </footer>
    </div>
  );
}

/** 设计稿二、三：境界与功法一扇窗口，顶部小页签。 */
export function DraftRealm({ tab }: { readonly tab: "realm" | "arts" }): ReactElement {
  const [active, setActive] = useState<string>(tab);
  const w = REALM_WIN.w;
  return (
    <div data-viewport="hud-pc" data-draft="">
      <WindowStack>
        <Window view="ready" title={tr("loc.ui.realm.title")} {...(active === "arts" ? { help: tr("loc.ui.art.loadout_hint") } : {})} initial={{ x: Math.round((window.innerWidth - w) / 2), y: 140 }} widthU={w} heightU={REALM_WIN.h} onClose={noop}>
          <div className="draft-win">
            <Tabs
              view="ready"
              variant="window"
              tabs={[
                { id: "realm", label: tr("loc.ui.realm.tab.realm") },
                { id: "arts", label: tr("loc.ui.realm.tab.arts") },
              ]}
              activeId={active}
              onChange={setActive}
            >
              {active === "arts" ? <ArtsPage arts={SAMPLE_ARTS} /> : <RealmPage />}
            </Tabs>
          </div>
        </Window>
      </WindowStack>
    </div>
  );
}

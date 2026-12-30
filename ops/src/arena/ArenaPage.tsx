// GM 测试页（P2-D09）：给测试账号的角色发物品与装备、设节点、给修为与灵石、跳转任务、只读查询，掉落抽样与测试角色改名。
// 朴素表单，只为完成试玩清单里的 GM 步骤（工作台界面低优先）；不做手机适配。
// GM 口令由操作者粘贴，只在组件内存里（不写浏览器存储与 cookie，刷新即清），只发往同源 GM 路由。
import { useMemo, useState, type ReactNode } from "react";
import { ARENA_TEXT as T } from "../i18n/arena";
import { newSession, type ArenaCtx } from "./api";
import { buildInspect, buildInspectByName } from "./forms";
import { GrantPanel } from "./GrantPanel";
import { GrowthPanel } from "./GrowthPanel";
import { InspectPanel } from "./InspectPanel";
import { LootPanel } from "./LootPanel";
import { QuestPanel } from "./QuestPanel";
import { RenamePanel } from "./RenamePanel";
import { Field, useArena, type PanelProps } from "./ui";

const TABS = [
  ["inspect", T.tabInspect],
  ["grant", T.tabGrant],
  ["growth", T.tabGrowth],
  ["quest", T.tabQuest],
  ["loot", T.tabLoot],
  ["rename", T.tabRename],
] as const;

type TabId = (typeof TABS)[number][0];

function Body({ tab, props }: { tab: Exclude<TabId, "inspect">; props: PanelProps }): ReactNode {
  switch (tab) {
    case "grant":
      return <GrantPanel {...props} />;
    case "growth":
      return <GrowthPanel {...props} />;
    case "quest":
      return <QuestPanel {...props} />;
    case "loot":
      return <LootPanel {...props} />;
    case "rename":
      return <RenamePanel {...props} />;
  }
}

export function ArenaPage(): ReactNode {
  const session = useMemo(newSession, []);
  const [key, setKey] = useState("");
  const [operator, setOperator] = useState("");
  const [characterId, setCharacterId] = useState("");
  const [name, setName] = useState("");
  const [tab, setTab] = useState<TabId>("inspect");
  const ctx: ArenaCtx = useMemo(() => ({ key, session, operator }), [key, session, operator]);
  const [inspected, runInspect] = useArena(ctx);
  const inspect = (): void => {
    setTab("inspect");
    void runInspect("InspectCharacter", () => buildInspect(characterId));
  };
  const inspectByName = (): void => {
    setTab("inspect");
    void runInspect("InspectCharacter", () => buildInspectByName(name), (json) => setCharacterId(typeof json.characterId === "string" ? json.characterId : ""));
  };
  return (
    <div className="range-tools arena-page">
      <h2>{T.pageTitle}</h2>
      <p className="arena-banner" role="note">
        {T.testOnly}
      </p>
      <div className="range-row">
        <Field id="a-key" type="password" label={T.gmKey} value={key} onChange={setKey} />
        <Field id="a-op" label={T.operator} value={operator} onChange={setOperator} />
        <span className="page-note">
          {T.session} <code>{session}</code>
        </span>
      </div>
      <p className="page-note">{T.keyNote}</p>
      <div className="range-row">
        <Field id="a-char" label={T.characterId} value={characterId} onChange={setCharacterId} />
        <button type="button" className="btn btn-primary" onClick={inspect}>
          {T.inspect}
        </button>
        <Field id="a-name" label={T.characterName} value={name} onChange={setName} />
        <button type="button" className="btn" onClick={inspectByName}>
          {T.inspectByName}
        </button>
      </div>
      <div className="range-tabs" role="tablist">
        {TABS.map(([id, label]) => (
          <button key={id} type="button" role="tab" className="btn" aria-selected={tab === id} onClick={() => setTab(id)}>
            {label}
          </button>
        ))}
      </div>
      <div role="tabpanel">{tab === "inspect" ? <InspectPanel state={inspected} /> : <Body tab={tab} props={{ ctx, characterId }} />}</div>
    </div>
  );
}

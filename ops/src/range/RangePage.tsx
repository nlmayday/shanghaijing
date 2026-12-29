// 试验场页第一版（P1-D16，docs/architecture/test-range.md §2）：左侧嵌入玩家客户端的试验场会话，右侧工具栏页签。
// 本机试验场（make range）自动连上测试角色的试验场；开发机填 GM 口令、会话与操作者后连接。功能优先，不做手机适配。
import { useCallback, useEffect, useState, type ReactNode } from "react";
import { RANGE_TEXT } from "../i18n/range";
import { browserDownload, connect, gm, type RangeConn, type RangeSession } from "./api";
import { CaseTab } from "./CaseTab";
import { ControlTab } from "./ControlTab";
import { ObserveTab } from "./ObserveTab";
import { FieldTab, LoadoutTab } from "./SetupTabs";
import { characterTarget, type TabProps } from "./tab";
import { Act, CallView, Input, optionalInt, useCall } from "./ui";

const TABS = [
  ["field", RANGE_TEXT.tabField],
  ["loadout", RANGE_TEXT.tabLoadout],
  ["observe", RANGE_TEXT.tabObserve],
  ["control", RANGE_TEXT.tabControl],
  ["case", RANGE_TEXT.tabCase],
] as const;

type TabId = (typeof TABS)[number][0];

interface RangePageProps {
  readonly conn: RangeConn;
  /** 左侧嵌入的玩家网页地址（本机试验场由 make range 给出）。 */
  readonly webUrl?: string;
  readonly download?: (name: string, text: string) => void;
}

interface DevConnProps {
  readonly value: { key: string; session: string; operator: string };
  readonly onChange: (v: { key: string; session: string; operator: string }) => void;
}

function DevConn({ value, onChange }: DevConnProps): ReactNode {
  return (
    <div className="range-row">
      <Input id="gm-key" type="password" label={RANGE_TEXT.gmKey} value={value.key} onChange={(key) => onChange({ ...value, key })} />
      <Input id="gm-session" label={RANGE_TEXT.gmSession} value={value.session} onChange={(session) => onChange({ ...value, session })} />
      <Input id="gm-operator" label={RANGE_TEXT.gmOperator} value={value.operator} onChange={(operator) => onChange({ ...value, operator })} />
    </div>
  );
}

function TabBody({ tab, props, reconnect }: { tab: TabId; props: TabProps; reconnect: () => void }): ReactNode {
  switch (tab) {
    case "field":
      return <FieldTab {...props} reconnect={reconnect} />;
    case "loadout":
      return <LoadoutTab {...props} />;
    case "observe":
      return <ObserveTab {...props} />;
    case "control":
      return <ControlTab {...props} />;
    case "case":
      return <CaseTab {...props} />;
  }
}

export function RangePage({ conn: initial, webUrl = "", download = browserDownload }: RangePageProps): ReactNode {
  const [dev, setDev] = useState(initial.kind === "dev" ? { key: initial.key, session: initial.session, operator: initial.operator } : { key: "", session: "", operator: "" });
  const conn: RangeConn = initial.kind === "local" ? initial : { kind: "dev", ...dev };
  const [session, setSession] = useState<RangeSession | undefined>();
  const [web, setWeb] = useState(webUrl);
  const [tab, setTab] = useState<TabId>("field");
  const [state, fire] = useCall();
  const [tp, fireTp] = useCall();
  const [tx, setTx] = useState("");
  const [ty, setTy] = useState("");
  const doConnect = useCallback(() => {
    setSession(undefined);
    void fire(async () => {
      const r = await connect(conn);
      if (r.session) setSession(r.session);
      return r.error ?? { ok: true, json: {} };
    });
  }, [initial.kind, dev.key, dev.session, dev.operator, fire]);
  useEffect(() => {
    if (initial.kind === "local") doConnect();
  }, []);
  const teleport = (): void => {
    if (!session) return;
    void fireTp(() => gm(conn, "Teleport", { target: characterTarget(session.characterId), mapInstanceId: session.instance, position: { xMm: Number(optionalInt(tx) ?? 0), yMm: Number(optionalInt(ty) ?? 0) } }));
  };
  const props: TabProps = { conn, session, download };
  return (
    <div className="range-page">
      <div className="range-view">
        <Input id="web-url" label={RANGE_TEXT.webUrl} value={web} onChange={setWeb} />
        {web ? <iframe className="range-frame" title={RANGE_TEXT.pageTitle} src={web} /> : <div className="result result-empty">{RANGE_TEXT.webEmpty}</div>}
        <p className="page-note">{RANGE_TEXT.webHint}</p>
      </div>
      <div className="range-tools">
        <header className="range-block">
          <h2>{RANGE_TEXT.pageTitle}</h2>
          <p className="page-note">{initial.kind === "local" ? RANGE_TEXT.modeLocal : RANGE_TEXT.modeDev}</p>
          {initial.kind === "dev" ? <DevConn value={dev} onChange={setDev} /> : null}
          <Act label={state.kind === "loading" ? RANGE_TEXT.connecting : RANGE_TEXT.connect} primary onClick={doConnect} />
          {session ? (
            <p>
              {RANGE_TEXT.instance} <code>{session.instance}</code>
              {initial.kind === "local" ? (
                <>
                  {" "}
                  · {RANGE_TEXT.character} <code>{session.characterId}</code>
                </>
              ) : null}
            </p>
          ) : (
            <CallView state={state.kind === "ok" ? { kind: "empty" } : state} />
          )}
          {initial.kind === "dev" && session ? (
            <div className="range-row">
              <Input id="char-id" label={RANGE_TEXT.characterId} value={session.characterId} onChange={(characterId) => setSession({ ...session, characterId })} />
              <Input id="tp-x" label={RANGE_TEXT.posX} value={tx} onChange={setTx} />
              <Input id="tp-y" label={RANGE_TEXT.posY} value={ty} onChange={setTy} />
              <Act label={RANGE_TEXT.teleportIn} disabled={session.characterId === ""} onClick={teleport} />
              {tp.kind === "error" ? <CallView state={tp} /> : null}
            </div>
          ) : null}
        </header>
        <div className="range-tabs" role="tablist">
          {TABS.map(([id, label]) => (
            <button key={id} type="button" role="tab" className="btn" aria-selected={tab === id} onClick={() => setTab(id)}>
              {label}
            </button>
          ))}
        </div>
        <div role="tabpanel">
          <TabBody tab={tab} props={props} reconnect={doConnect} />
        </div>
      </div>
    </div>
  );
}

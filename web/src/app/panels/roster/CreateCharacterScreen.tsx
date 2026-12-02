import { useEffect, useState, type KeyboardEvent, type ReactElement } from "react";
import { lookupCopy, t, type CopyKey } from "../../../i18n";
import type { AccountError } from "../../../state/account";
import { ArtImage, Button, Frame, TextField } from "../../../ui";
import { KeyArtBackdrop } from "../../account/KeyArtBackdrop";
import { motionAttrs, useMotionState } from "../../account/useMotionState";
import { advisoryNameIssue, CLASS_IDS, classView, NAME_RULES, type ClassView, type NameIssue } from "./roster-data";
import { randomRoleName } from "./random-name";
import { sectArt } from "./sect-art";
import "./roster.css";
import "./roster-skin.css";
import "./create.css";

export const CREATE_SCREEN_ID = "UI-ROLE-002";

export interface CreateCharacterScreenProps {
  /** 服务端给出的本阶段开放创建的门派 ID；不在名单里的显示“本阶段未开放”。 */
  readonly openClassIds: readonly string[];
  readonly pending: boolean;
  readonly error: AccountError | null;
  readonly onSubmit: (input: { readonly name: string; readonly classId: string }) => void;
  readonly onBack: () => void;
  /** 随机名用的随机源，默认 Math.random；测试注入固定值。 */
  readonly rng?: () => number;
}

const NAME_KINDS: ReadonlySet<string> = new Set(["validation", "name-taken"]);
// 预检提示与服务端同一套文案：同一条规则，玩家看到的话一致。
const ADVICE_COPY = {
  length: "loc.err.character_name_length",
  symbol: "loc.err.character_name_symbol",
  "latin-digit": "loc.err.character_name_latin_digit",
} as const satisfies Record<NameIssue, CopyKey>;
const FIELDS = ["role", "team"] as const;

interface ClassCardProps {
  readonly view: ClassView;
  readonly open: boolean;
  readonly selected: boolean;
  readonly onSelect: () => void;
}

function ClassCard({ view, open, selected, onSelect }: ClassCardProps): ReactElement {
  const art = sectArt(view.id);
  return (
    <div className="class-card" data-testid={`class-card-${view.id}`} data-open={open} data-sect={art?.tone}>
      <button
        type="button"
        role="radio"
        className="class-card__radio"
        aria-checked={selected}
        aria-disabled={open ? undefined : true}
        onClick={() => (open ? onSelect() : undefined)}
      >
        {art !== null ? <ArtImage id={art.emblem} className="class-card__emblem" /> : null}
        <span className="class-card__name">{view.name}</span>
        {FIELDS.map((f) => (
          <span key={f} className="class-card__row">
            <span className="class-card__label">{t(`loc.ui.role.field.${f}`)}</span>
            <span>{view[f]}</span>
          </span>
        ))}
        {open ? null : <span className="class-card__closed">{t("loc.ui.role.class_not_open")}</span>}
      </button>
    </div>
  );
}

// 左侧大图：当前选中门派的建角展示图与门派名、定位（图未到时只剩门派色底与文字）。
function Showcase({ classId }: { readonly classId: string | null }): ReactElement {
  const art = classId === null ? null : sectArt(classId);
  const view = classId === null ? null : classView(classId);
  return (
    <section className="create-showcase" data-testid="create-showcase" data-sect={art?.tone}>
      {art !== null && view !== null ? <ArtImage key={art.portrait} id={art.portrait} className="create-showcase__art" alt={view.name} /> : null}
      {view !== null ? (
        <div className="create-showcase__caption">
          <span className="create-showcase__name">{view.name}</span>
          <span className="create-showcase__role">{view.role}</span>
          <span className="create-showcase__team">{view.team}</span>
        </div>
      ) : null}
    </section>
  );
}

/** 不能提交的原因；awaiting：还没输名字这种可预期的未就绪（待填写态），没有开放门派是真正不可用。 */
function submitReason(name: string, classId: string | null): { readonly text: string; readonly awaiting: boolean } | null {
  if (classId === null) return { text: t("loc.ui.role.need_class"), awaiting: false };
  if (name.length === 0) return { text: t("loc.ui.role.need_name"), awaiting: true };
  return null;
}

interface NamePanelProps {
  readonly name: string;
  readonly pending: boolean;
  readonly nameError: AccountError | null;
  readonly otherError: AccountError | null;
  readonly onChange: (name: string) => void;
  /** 点过“创建”：必填类（名字为空）这之后才提示。 */
  readonly attempted: boolean;
  /** 离开过名字框：格式类（长度、字符）离开时才提示。 */
  readonly left: boolean;
  readonly onLeave: () => void;
  readonly rng: (() => number) | undefined;
}

// 右侧名字面板：输入框（五态）、常驻规则、随机名、非名称类错误。
function NamePanel({ name, pending, nameError, otherError, onChange, attempted, left, onLeave, rng }: NamePanelProps): ReactElement {
  const issue = left ? advisoryNameIssue(name) : null;
  const required = attempted && name.length === 0;
  const hint = t("loc.ui.role.name_hint", { min: NAME_RULES.minChars, max: NAME_RULES.maxChars });
  const fieldProps = { label: t("loc.ui.role.name_label"), value: name, onChange, hint };
  let field: ReactElement;
  if (pending) field = <TextField {...fieldProps} view="loading" />;
  else if (nameError !== null) field = <TextField {...fieldProps} view="error" errorText={lookupCopy(nameError.copyKey)} />;
  else if (issue !== null) field = <TextField {...fieldProps} view="error" errorText={t(ADVICE_COPY[issue])} />;
  else if (required) field = <TextField {...fieldProps} view="error" errorText={t("loc.ui.role.need_name")} />;
  else field = <TextField {...fieldProps} view="ready" />;
  const randomLabel = t("loc.ui.role.random_name");
  return (
    <Frame as="aside" variant="glass" className="create-form">
      <h2 className="role-side__title">{t("loc.ui.role.name_panel")}</h2>
      <div onBlur={onLeave}>{field}</div>
      <p className="create-form__rule" data-testid="name-rule">
        {t("loc.ui.role.name_rule")}
      </p>
      {pending ? (
        <Button state="disabled" variant="secondary" hideNote disabledReason={t("loc.ui.role.creating_reason")} label={randomLabel} onPress={() => undefined} />
      ) : (
        <Button state="idle" variant="secondary" label={randomLabel} onPress={() => onChange(randomRoleName(rng))} />
      )}
      {otherError !== null ? (
        <p className="role-card__error" role="alert">
          {lookupCopy(otherError.copyKey)}
        </p>
      ) : null}
    </Frame>
  );
}

interface CreateButtonProps {
  readonly pending: boolean;
  readonly reason: { readonly text: string; readonly awaiting: boolean } | null;
  readonly onCreate: () => void;
}

// 底部居中的“创建”：进行中、不可提交（带原因）、可提交三态。
function CreateButton({ pending, reason, onCreate }: CreateButtonProps): ReactElement {
  const hero = { size: "hero", hotkey: "Enter", label: t("loc.ui.role.create_submit"), onPress: onCreate } as const;
  if (pending) return <Button {...hero} state="pending" />;
  if (reason !== null) return <Button {...hero} state="disabled" awaiting={reason.awaiting} disabledReason={reason.text} />;
  return <Button {...hero} state="idle" />;
}

// UI-ROLE-002 角色创建：选门派、输名称。名称的即时提示只是辅助，不拦截提交，最终以服务端返回为准。
export function CreateCharacterScreen(props: CreateCharacterScreenProps): ReactElement {
  const { openClassIds, pending, error } = props;
  const [name, setName] = useState("");
  const [picked, setPicked] = useState<string | null>(null);
  const [attempted, setAttempted] = useState(false);
  const motion = useMotionState();
  const [left, setLeft] = useState(false);
  const [seenError, setSeenError] = useState<AccountError | null>(null);

  const classId = picked !== null && openClassIds.includes(picked) ? picked : (CLASS_IDS.find((id) => openClassIds.includes(id)) ?? null);
  const shown = error !== null && error !== seenError ? error : null;
  const nameError = shown !== null && NAME_KINDS.has(shown.kind) ? shown : null;
  const otherError = shown !== null && nameError === null ? shown : null;
  const changeName = (v: string): void => {
    setSeenError(error);
    setName(v);
  };
  useBackOnEscape(props.onBack, pending);

  return (
    <main className="create-screen" data-screen={CREATE_SCREEN_ID} {...motionAttrs(motion)} onKeyDown={pressCreateOnEnter} onClickCapture={(e) => e.target instanceof Element && e.target.closest(".ui-button--hero") !== null && setAttempted(true)}>
      <KeyArtBackdrop variant="dim" motion={motion} />
      <header className="role-screen__bar">
        <h1 className="role-screen__title">{t("loc.ui.role.create_title")}</h1>
        <span className="role-screen__logout">
          <Button state="idle" variant="secondary" label={t("loc.ui.role.create_back")} hotkey="Esc" onPress={() => props.onBack()} />
        </span>
      </header>
      <div className="create-stage">
        <Frame as="aside" variant="glass" className="create-classes">
          <div className="class-list" role="radiogroup" aria-label={t("loc.ui.role.class_label")}>
            {CLASS_IDS.map((id) => (
              <ClassCard key={id} view={classView(id)} open={openClassIds.includes(id)} selected={classId === id} onSelect={() => setPicked(id)} />
            ))}
          </div>
        </Frame>
        <Showcase classId={classId} />
        <NamePanel name={name} pending={pending} nameError={nameError} otherError={otherError} onChange={changeName} attempted={attempted} left={left} onLeave={() => setLeft(true)} rng={props.rng} />
      </div>
      <footer className="role-footer">
        <CreateButton pending={pending} reason={submitReason(name, classId)} onCreate={() => classId !== null && props.onSubmit({ name, classId })} />
      </footer>
    </main>
  );
}

// 创建页：Esc 返回选角（创建进行中不响应，避免绕过）。
function useBackOnEscape(onBack: () => void, pending: boolean): void {
  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent): void => {
      if (e.key === "Escape" && !pending) onBack();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onBack, pending]);
}

// 在名字框里按 Enter 等同点“创建”。
function pressCreateOnEnter(e: KeyboardEvent<HTMLElement>): void {
  if (e.key !== "Enter" || !(e.target instanceof HTMLInputElement)) return;
  e.currentTarget.querySelector<HTMLButtonElement>(".ui-button--hero")?.click();
}

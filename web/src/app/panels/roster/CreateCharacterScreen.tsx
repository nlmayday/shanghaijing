import { useState, type ReactElement } from "react";
import { lookupCopy, t, type CopyKey } from "../../../i18n";
import type { AccountError } from "../../../state/account";
import { ArtImage, Button, TextField } from "../../../ui";
import { KeyArtBackdrop } from "../../account/KeyArtBackdrop";
import { advisoryNameIssue, CLASS_IDS, classView, NAME_RULES, type ClassView, type NameIssue } from "./roster-data";
import { sectArt } from "./sect-art";
import "./roster.css";
import "./roster-skin.css";

export const CREATE_SCREEN_ID = "UI-ROLE-002";

export interface CreateCharacterScreenProps {
  /** 服务端给出的本阶段开放创建的门派 ID；不在名单里的显示“本阶段未开放”。 */
  readonly openClassIds: readonly string[];
  readonly pending: boolean;
  readonly error: AccountError | null;
  readonly onSubmit: (input: { readonly name: string; readonly classId: string }) => void;
  readonly onBack: () => void;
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
        </div>
      ) : null}
    </section>
  );
}

function submitReason(name: string, classId: string | null): string | null {
  if (classId === null) return t("loc.ui.role.need_class");
  if (name.length === 0) return t("loc.ui.role.need_name");
  return null;
}

// UI-ROLE-002 角色创建：选门派、输名称。名称的即时提示只是辅助，不拦截提交，最终以服务端返回为准。
export function CreateCharacterScreen(props: CreateCharacterScreenProps): ReactElement {
  const { openClassIds, pending, error } = props;
  const [name, setName] = useState("");
  const [picked, setPicked] = useState<string | null>(null);
  const [seenError, setSeenError] = useState<AccountError | null>(null);

  const classId = picked !== null && openClassIds.includes(picked) ? picked : (CLASS_IDS.find((id) => openClassIds.includes(id)) ?? null);
  const shown = error !== null && error !== seenError ? error : null;
  const nameError = shown !== null && NAME_KINDS.has(shown.kind) ? shown : null;
  const otherError = shown !== null && nameError === null ? shown : null;
  const issue = advisoryNameIssue(name);
  const advice = issue === null ? null : t(ADVICE_COPY[issue]);
  const reason = submitReason(name, classId);

  const changeName = (v: string): void => {
    setSeenError(error);
    setName(v);
  };
  const fieldProps = { label: t("loc.ui.role.name_label"), value: name, onChange: changeName };
  const hint = t("loc.ui.role.name_hint", { min: NAME_RULES.minChars, max: NAME_RULES.maxChars });

  let field: ReactElement;
  if (pending) field = <TextField {...fieldProps} view="loading" hint={hint} />;
  else if (nameError !== null) field = <TextField {...fieldProps} view="error" errorText={lookupCopy(nameError.copyKey)} hint={hint} />;
  else if (advice !== null) field = <TextField {...fieldProps} view="error" errorText={advice} hint={hint} />;
  else field = <TextField {...fieldProps} view="ready" hint={hint} />;

  return (
    <main className="create-screen" data-screen={CREATE_SCREEN_ID}>
      <KeyArtBackdrop variant="dim" />
      <header className="role-screen__bar">
        <h1 className="role-screen__title">{t("loc.ui.role.create_title")}</h1>
        <button type="button" className="role-screen__logout" onClick={props.onBack}>
          {t("loc.ui.role.create_back")}
        </button>
      </header>
      <div className="create-layout">
        <Showcase classId={classId} />
        <div className="create-side">
          <div className="class-list" role="radiogroup" aria-label={t("loc.ui.role.class_label")}>
            {CLASS_IDS.map((id) => (
              <ClassCard
                key={id}
                view={classView(id)}
                open={openClassIds.includes(id)}
                selected={classId === id}
                onSelect={() => setPicked(id)}
              />
            ))}
          </div>
          <div className="create-form">
            {field}
            <p className="create-form__rule" data-testid="name-rule">
              {hint}
            </p>
            {otherError !== null ? (
              <p className="role-card__error" role="alert">
                {lookupCopy(otherError.copyKey)}
              </p>
            ) : null}
            {pending ? (
              <Button state="pending" label={t("loc.ui.role.create_submit")} onPress={() => undefined} />
            ) : reason !== null ? (
              <Button state="disabled" disabledReason={reason} label={t("loc.ui.role.create_submit")} onPress={() => undefined} />
            ) : (
              <Button
                state="idle"
                label={t("loc.ui.role.create_submit")}
                onPress={() => classId !== null && props.onSubmit({ name, classId })}
              />
            )}
          </div>
        </div>
      </div>
    </main>
  );
}

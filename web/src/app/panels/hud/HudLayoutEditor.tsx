// HUD 布局编辑模式（UI-SET-002 后一半，04_ux/02 §2、§5.1；总指挥 2026-12-26）：盖在 HUD 上的一层，五块各一个外框，
// 拖动移动、按钮缩放；每次改动先在四档分辨率下检查（layout-edit.ts），不合法的不采用并标红。预览经 onPreview 给 HUD，
// 保存交出布局（调用方存本机），取消由调用方恢复已保存的布局。
import { useRef, useState, type PointerEvent as ReactPointerEvent, type ReactElement } from "react";
import { th, type HudCopyKey } from "../../../i18n/hud";
import { Button } from "../../../ui";
import { cssNumbers } from "../../../ui/css-vars";
import { HUD_PRESETS, blockBounds, layoutProblems, snapEdit, stepScale, type HudPreset } from "./layout-check";
import { EDIT_BLOCKS, type BlockEdit, type EditBlock, type EditBlockId, type HudLayoutEdits } from "./layout-edit";
import "./hud-layout-editor.css";

export interface HudLayoutEditorProps {
  readonly edits: HudLayoutEdits;
  readonly viewW: number;
  readonly viewH: number;
  readonly onPreview: (edits: HudLayoutEdits) => void;
  readonly onSave: (edits: HudLayoutEdits) => void;
  readonly onCancel: () => void;
}

const NO_EDIT: BlockEdit = { dx: 0, dy: 0, scale: 1 };
const PERCENT = 100;
const BLOCK_KEY = {
  "quest-tracker": "loc.ui.hud.layout.block.quest_tracker",
  chat: "loc.ui.hud.layout.block.chat",
  minimap: "loc.ui.hud.layout.block.minimap",
  hotbar: "loc.ui.hud.layout.block.hotbar",
  target: "loc.ui.hud.layout.block.target",
} as const satisfies Record<EditBlockId, HudCopyKey>;
const PRESET_KEY = { default: "loc.ui.hud.layout.preset.default", compact: "loc.ui.hud.layout.preset.compact", wide: "loc.ui.hud.layout.preset.wide" } as const satisfies Record<HudPreset["id"], HudCopyKey>;
const valid = (edits: HudLayoutEdits): boolean => layoutProblems(edits).length === 0;

interface Drag {
  readonly id: EditBlockId;
  readonly pointerId: number;
  readonly x: number;
  readonly y: number;
  readonly base: BlockEdit;
}

export function HudLayoutEditor(props: HudLayoutEditorProps): ReactElement {
  const [draft, setDraft] = useState<HudLayoutEdits>(props.edits);
  const [invalid, setInvalid] = useState<EditBlockId | null>(null);
  const current = useRef(draft);
  const drag = useRef<Drag | null>(null);
  const commit = (next: HudLayoutEdits): void => {
    current.current = next;
    setDraft(next);
    props.onPreview(next);
  };
  const editOf = (id: EditBlockId): BlockEdit => current.current[id] ?? NO_EDIT;

  const onDown = (id: EditBlockId, e: ReactPointerEvent<HTMLElement>): void => {
    if (e.button !== 0) return;
    drag.current = { id, pointerId: e.pointerId, x: e.clientX, y: e.clientY, base: editOf(id) };
    e.currentTarget.setPointerCapture?.(e.pointerId);
  };
  const onMove = (e: ReactPointerEvent<HTMLElement>): void => {
    const d = drag.current;
    if (d === null || d.pointerId !== e.pointerId) return;
    const moved = { ...d.base, dx: d.base.dx + e.clientX - d.x, dy: d.base.dy + e.clientY - d.y };
    const next = { ...current.current, [d.id]: snapEdit(d.id, moved, current.current, props.viewW, props.viewH) };
    if (valid(next)) {
      setInvalid(null);
      commit(next);
    } else setInvalid(d.id);
  };
  const onUp = (e: ReactPointerEvent<HTMLElement>): void => {
    if (drag.current?.pointerId !== e.pointerId) return;
    drag.current = null;
    setInvalid(null);
  };
  const scaled = (id: EditBlockId, dir: 1 | -1): HudLayoutEdits | null => {
    const e = editOf(id);
    const scale = stepScale(e.scale, dir);
    const next = { ...current.current, [id]: { ...e, scale } };
    return scale !== e.scale && valid(next) ? next : null;
  };

  return (
    <div className="hud-edit" data-viewport="hud-pc" data-testid="hud-edit">
      {EDIT_BLOCKS.map((b) => (
        <BlockFrame key={b.id} block={b} draft={draft} view={props} invalid={invalid === b.id} scaled={scaled} onCommit={commit} handlers={{ onDown, onMove, onUp }} />
      ))}
      <Toolbar onPreset={(edits) => commit(edits)} onSave={() => props.onSave(current.current)} onCancel={props.onCancel} />
    </div>
  );
}

interface FrameProps {
  readonly block: EditBlock;
  readonly draft: HudLayoutEdits;
  readonly view: Pick<HudLayoutEditorProps, "viewW" | "viewH">;
  readonly invalid: boolean;
  readonly scaled: (id: EditBlockId, dir: 1 | -1) => HudLayoutEdits | null;
  readonly onCommit: (edits: HudLayoutEdits) => void;
  readonly handlers: {
    readonly onDown: (id: EditBlockId, e: ReactPointerEvent<HTMLElement>) => void;
    readonly onMove: (e: ReactPointerEvent<HTMLElement>) => void;
    readonly onUp: (e: ReactPointerEvent<HTMLElement>) => void;
  };
}

function BlockFrame({ block, draft, view, invalid, scaled, onCommit, handlers }: FrameProps): ReactElement {
  const b = blockBounds(block.id, draft, view.viewW, view.viewH);
  const scale = draft[block.id]?.scale ?? 1;
  return (
    <div
      className="hud-edit__block"
      data-testid={`hud-edit-${block.id}`}
      {...(invalid ? { "data-invalid": "true" } : {})}
      style={cssNumbers({ "--bl": b.left, "--bt": b.top, "--bw": b.right - b.left, "--bh": b.bottom - b.top })}
      onPointerDown={(e) => handlers.onDown(block.id, e)}
      onPointerMove={handlers.onMove}
      onPointerUp={handlers.onUp}
      onPointerCancel={handlers.onUp}
    >
      <span className="hud-edit__name">{th(BLOCK_KEY[block.id])}</span>
      {block.scalable ? <ScaleButtons id={block.id} scale={scale} scaled={scaled} onCommit={onCommit} /> : null}
    </div>
  );
}

function ScaleButtons({ id, scale, scaled, onCommit }: { readonly id: EditBlockId; readonly scale: number; readonly scaled: FrameProps["scaled"]; readonly onCommit: FrameProps["onCommit"] }): ReactElement {
  const button = (dir: 1 | -1, label: string): ReactElement => {
    const next = scaled(id, dir);
    const common = { label, variant: "secondary", size: "small", local: true, hideNote: true } as const;
    return next === null ? (
      <Button {...common} state="disabled" disabledReason={th("loc.ui.hud.layout.scale_blocked")} onPress={() => undefined} />
    ) : (
      <Button {...common} state="idle" onPress={() => onCommit(next)} />
    );
  };
  return (
    // 按钮区不触发拖动。
    <div className="hud-edit__scale" onPointerDown={(e) => e.stopPropagation()}>
      {button(-1, th("loc.ui.hud.layout.scale_down"))}
      <span className="hud-edit__percent">{th("loc.ui.hud.layout.scale_value", { percent: Math.round(scale * PERCENT) })}</span>
      {button(1, th("loc.ui.hud.layout.scale_up"))}
    </div>
  );
}

function Toolbar({ onPreset, onSave, onCancel }: { readonly onPreset: (edits: HudLayoutEdits) => void; readonly onSave: () => void; readonly onCancel: () => void }): ReactElement {
  const local = { local: true, state: "idle", size: "small" } as const;
  return (
    <div className="hud-edit__toolbar" data-testid="hud-edit-toolbar" role="toolbar" aria-label={th("loc.ui.hud.layout.title")}>
      <strong className="hud-edit__title">{th("loc.ui.hud.layout.title")}</strong>
      {HUD_PRESETS.map((p) => (
        <Button key={p.id} {...local} variant="secondary" label={th(PRESET_KEY[p.id])} onPress={() => onPreset(p.edits)} />
      ))}
      <Button {...local} variant="secondary" label={th("loc.ui.hud.layout.reset")} onPress={() => onPreset({})} />
      <Button {...local} variant="secondary" label={th("loc.ui.hud.layout.cancel")} onPress={onCancel} />
      <Button {...local} variant="primary" label={th("loc.ui.hud.layout.save")} onPress={onSave} />
      <p className="hud-edit__hint">{th("loc.ui.hud.layout.hint")}</p>
      <p className="hud-edit__sync">{th("loc.ui.hud.layout.sync_off")}</p>
    </div>
  );
}

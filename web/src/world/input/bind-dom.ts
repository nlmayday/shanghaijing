// 把浏览器事件接到输入层：鼠标点地（PC）、触控摇杆（手机）、键盘方向。只转发，不做判定。
import type { Joystick, JoystickState } from "./joystick";
import config from "./combat-config.json";
import { isMoveKey, type MoveInput, type Vec } from "./move-input";

export interface DomBindings {
  readonly host: HTMLElement;
  readonly input: MoveInput;
  readonly joystick: Joystick;
  /** 窗口像素 → 世界米坐标（地面）。 */
  readonly toWorld: (clientX: number, clientY: number) => Vec;
  readonly onJoystick: (state: JoystickState) => void;
  /** 选怪与追击（可选）。 */
  readonly combat?: CombatBindings;
  /** 按住左键时重新取鼠标下世界点的间隔（毫秒）；不给用配置值。 */
  readonly holdRepathMs?: number;
}

/** 可改的战斗键位（UI-SET-002）：每次按键都取一次，改键立即生效。 */
export interface CombatKeyset {
  readonly attack: readonly string[];
  /** 技能栏技能位的键位（按技能位顺序）。 */
  readonly skills: readonly string[];
  /** 切换目标（PC 缺省 Tab）。 */
  readonly cycle: readonly string[];
}

export interface CombatBindings {
  /** 窗口坐标换成实体 ID；没点到实体返回 null。 */
  readonly pick: (clientX: number, clientY: number) => bigint | null;
  /** 当前键位（普攻、技能、切换目标）。 */
  readonly keys: () => CombatKeyset;
  readonly clickEntity: (id: bigint) => void;
  readonly attackKey: () => void;
  /** 技能快捷键按下一次调用一次；pointer 是鼠标最后的窗口位置，没动过鼠标为 null。 */
  readonly skillKey: (index: number, pointer: { readonly x: number; readonly y: number } | null) => void;
  readonly cancelTarget: () => void;
  /** 取消目标的键位（PC：Esc；右键改为放技能，P1-C18）。 */
  readonly cancelKeys: readonly string[];
  /** 任何直接移动输入发生时调用（取消追击）。 */
  readonly directMove: () => void;
  /** 方向键与摇杆全部松开时调用一次（恢复被方向键打断的自动攻击，总指挥 2026-12-26）。 */
  readonly directMoveEnd: () => void;
  /** 右键：对鼠标位置（或当前目标）放当前技能。 */
  readonly rightCast: (pointer: { readonly x: number; readonly y: number }) => void;
  /** 鼠标在画面上移动时报告窗口位置（点技能图标释放时取它朝鼠标放，2026-12-15）。 */
  readonly trackPointer?: (pointer: { readonly x: number; readonly y: number }) => void;
  /** 鼠标悬停的实体变化（没按左键时）；移出画面为 null。 */
  readonly hover: (id: bigint | null) => void;
  /** 设置“左键点地移动”：关掉后左键点地面不走，点怪照常（总指挥 2026-12-02）。 */
  readonly clickMove: () => boolean;
  readonly cycleTarget: () => void;
  /** 回城键（P2-C10）：每次按下先问它，返回 true 表示收下（回城键、读条中的 Esc），不再按别的键处理。 */
  readonly recallKey?: (code: string) => boolean;
}

/** 事件来自窗口或对话框内部。 */
function inDialog(target: EventTarget | null): boolean {
  if (typeof HTMLElement === "undefined" || !(target instanceof HTMLElement)) return false;
  return target.closest("[role='dialog'], .ui-window") !== null;
}

/** 焦点在界面控件（输入框、下拉框、按钮、链接）或窗口、对话框里。 */
/** 焦点在可输入文字的控件里：字母键是打字，不是快捷键。 */
function isTyping(target: EventTarget | null): boolean {
  if (typeof HTMLElement === "undefined" || !(target instanceof HTMLElement)) return false;
  return target.closest("input, select, textarea, [contenteditable='true']") !== null;
}

function isUiFocus(target: EventTarget | null): boolean {
  if (typeof HTMLElement === "undefined" || !(target instanceof HTMLElement)) return false;
  return target.closest("input, select, textarea, button, a, [contenteditable='true'], [role='dialog'], .ui-window") !== null;
}

export function bindDom({ host, input, joystick, toWorld, onJoystick, combat, holdRepathMs = config.holdRepathMs }: DomBindings): () => void {
  let mouseLeft = false;
  let holdTimer: ReturnType<typeof setInterval> | null = null;
  const stopHold = (): void => {
    if (holdTimer !== null) clearInterval(holdTimer);
    holdTimer = null;
  };
  // 按住左键：镜头跟着角色走，鼠标不动时鼠标下的世界点也在变，按间隔重新取（P1-C18 按住持续走）。
  const startHold = (): void => {
    stopHold();
    holdTimer = setInterval(() => {
      if (pointer !== null) input.pointerMove(toWorld(pointer.x, pointer.y));
    }, holdRepathMs);
  };
  let pointer: { x: number; y: number } | null = null;
  let hovered: bigint | null = null;
  const setHover = (id: bigint | null): void => {
    if (id === hovered) return;
    hovered = id;
    combat?.hover(id);
  };

  const down = (e: PointerEvent): void => {
    if (e.pointerType === "mouse") {
      if (e.button === 0) {
        const hit = combat?.pick(e.clientX, e.clientY) ?? null;
        if (combat && hit !== null) {
          combat.clickEntity(hit);
          return;
        }
        if (combat && !combat.clickMove()) return;
        combat?.directMove();
        mouseLeft = true;
        pointer = { x: e.clientX, y: e.clientY };
        host.setPointerCapture(e.pointerId);
        input.pointerDown("left", toWorld(e.clientX, e.clientY));
        startHold();
      } else if (e.button === 2 && combat) {
        combat.rightCast({ x: e.clientX, y: e.clientY });
      }
      return;
    }
    const rect = host.getBoundingClientRect();
    if (joystick.press(e.pointerId, e.clientX - rect.left, e.clientY - rect.top, rect.width)) {
      combat?.directMove();
      host.setPointerCapture(e.pointerId);
      onJoystick(joystick.state());
    }
  };

  const move = (e: PointerEvent): void => {
    if (e.pointerType === "mouse") {
      pointer = { x: e.clientX, y: e.clientY };
      combat?.trackPointer?.(pointer);
      if (mouseLeft) input.pointerMove(toWorld(e.clientX, e.clientY));
      else if (combat) setHover(combat.pick(e.clientX, e.clientY));
      return;
    }
    const rect = host.getBoundingClientRect();
    joystick.move(e.pointerId, e.clientX - rect.left, e.clientY - rect.top);
    const s = joystick.state();
    if (s.active) {
      input.joystick(s.direction);
      onJoystick(s);
    }
  };

  // 按住的方向键：全部松开那一刻报一次 directMoveEnd。
  const heldMoveKeys = new Set<string>();
  const trackMoveKey = (down: boolean, code: string): void => {
    if (down) {
      heldMoveKeys.add(code);
      return;
    }
    if (heldMoveKeys.delete(code) && heldMoveKeys.size === 0) combat?.directMoveEnd();
  };

  const up = (e: PointerEvent): void => {
    if (e.pointerType === "mouse") {
      if (e.button === 0 || e.type === "pointercancel") {
        mouseLeft = false;
        stopHold();
        input.pointerUp("left");
      }
      return;
    }
    const wasActive = joystick.state().active;
    joystick.release(e.pointerId);
    if (wasActive && !joystick.state().active) {
      input.joystick(null);
      onJoystick(joystick.state());
      combat?.directMoveEnd();
    }
  };

  const leave = (): void => setHover(null);

  const key = (e: KeyboardEvent): void => {
    if (combat?.recallKey && e.type === "keydown" && !e.repeat && !isTyping(e.target) && !inDialog(e.target) && combat.recallKey(e.code)) {
      e.preventDefault();
      return;
    }
    const keys = combat?.keys();
    if (keys?.cycle.includes(e.code)) {
      // Tab 也是界面的键盘导航：焦点在界面控件或窗口里时让给界面，只在世界画面上切换目标。
      if (isUiFocus(e.target)) return;
      e.preventDefault();
      if (e.type === "keydown" && !e.repeat) combat?.cycleTarget();
      return;
    }
    if (combat?.cancelKeys.includes(e.code)) {
      // 窗口与对话框自己处理 Esc（关自己）；世界只处理来自画面或 HUD 的 Esc。
      if (inDialog(e.target)) return;
      if (e.type === "keydown" && !e.repeat) combat.cancelTarget();
      return;
    }
    if (keys?.attack.includes(e.code)) {
      e.preventDefault();
      if (e.type === "keydown" && !e.repeat) combat?.attackKey();
      return;
    }
    const skillIndex = keys?.skills.indexOf(e.code) ?? -1;
    if (combat && skillIndex >= 0) {
      e.preventDefault();
      // 一次按下只发一次意图：按住产生的重复事件和松开都忽略。
      if (e.type === "keydown" && !e.repeat) combat.skillKey(skillIndex, pointer);
      return;
    }
    if (combat && e.type === "keydown" && isMoveKey(e.code)) combat.directMove();
    if (isMoveKey(e.code)) trackMoveKey(e.type === "keydown", e.code);
    if (e.repeat || !isMoveKey(e.code)) return;
    e.preventDefault();
    if (e.type === "keydown") input.keyDown(e.code);
    else input.keyUp(e.code);
  };

  const noMenu = (e: Event): void => e.preventDefault();

  // 失焦、切后台、指针锁丢失时浏览器不会再送松键与松开左键：主动全部释放并停步，否则角色会一直走。
  const releaseAll = (): void => {
    if (heldMoveKeys.size > 0) {
      heldMoveKeys.clear();
      combat?.directMoveEnd();
    }
    mouseLeft = false;
    stopHold();
    input.releaseAll();
  };
  const visibility = (): void => {
    if (document.hidden) releaseAll();
  };
  const lockChange = (): void => {
    if ((document.pointerLockElement ?? null) === null) releaseAll();
  };

  host.addEventListener("pointerdown", down);
  host.addEventListener("pointermove", move);
  host.addEventListener("pointerup", up);
  host.addEventListener("pointercancel", up);
  host.addEventListener("contextmenu", noMenu);
  host.addEventListener("pointerleave", leave);
  window.addEventListener("keydown", key);
  window.addEventListener("keyup", key);
  window.addEventListener("blur", releaseAll);
  document.addEventListener("visibilitychange", visibility);
  document.addEventListener("pointerlockchange", lockChange);
  return () => {
    window.removeEventListener("blur", releaseAll);
    document.removeEventListener("visibilitychange", visibility);
    document.removeEventListener("pointerlockchange", lockChange);
    stopHold();
    host.removeEventListener("pointerdown", down);
    host.removeEventListener("pointermove", move);
    host.removeEventListener("pointerup", up);
    host.removeEventListener("pointercancel", up);
    host.removeEventListener("contextmenu", noMenu);
    host.removeEventListener("pointerleave", leave);
    window.removeEventListener("keydown", key);
    window.removeEventListener("keyup", key);
  };
}

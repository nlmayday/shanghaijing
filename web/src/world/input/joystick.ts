// 浮动触控摇杆（04_ux/02 §9）：在屏幕左侧规定宽度内按下处生成；小于死区不产生方向；
// 拖出底盘后摇杆头贴边、方向继续有效。尺寸由调用方从 tokens 量出（随界面缩放），比例取配置。

export interface JoystickConfig {
  /** 生成区域占屏幕宽度的比例。 */
  readonly zoneWidthRatio: number;
  /** 死区占底盘半径的比例。 */
  readonly deadzoneRatio: number;
}

export interface JoystickSizes {
  readonly baseDiameterPx: number;
  readonly knobDiameterPx: number;
}

export interface JoystickState {
  readonly active: boolean;
  readonly originX: number;
  readonly originY: number;
  /** 摇杆头相对底盘中心的偏移（像素，已夹在底盘内）。 */
  readonly knobX: number;
  readonly knobY: number;
  /** 屏幕方向单位向量（y 向下）；在死区内为 null。 */
  readonly direction: { readonly x: number; readonly y: number } | null;
}

export interface Joystick {
  /** 按下；在生成区内返回 true 并接管这根手指。 */
  press(pointerId: number, x: number, y: number, viewportWidth: number): boolean;
  move(pointerId: number, x: number, y: number): void;
  release(pointerId: number): void;
  state(): JoystickState;
  geometry(): { baseRadiusPx: number; knobRadiusPx: number; deadzonePx: number };
}

const IDLE: JoystickState = { active: false, originX: 0, originY: 0, knobX: 0, knobY: 0, direction: null };

export function createJoystick(config: JoystickConfig, sizes: JoystickSizes): Joystick {
  const baseRadius = sizes.baseDiameterPx / 2;
  const deadzone = baseRadius * config.deadzoneRatio;
  let owner: number | null = null;
  let current: JoystickState = IDLE;

  return {
    press(pointerId, x, y, viewportWidth) {
      if (owner !== null || x > viewportWidth * config.zoneWidthRatio) return false;
      owner = pointerId;
      current = { ...IDLE, active: true, originX: x, originY: y };
      return true;
    },
    move(pointerId, x, y) {
      if (pointerId !== owner) return;
      const dx = x - current.originX;
      const dy = y - current.originY;
      const len = Math.hypot(dx, dy);
      const k = len > baseRadius ? baseRadius / len : 1;
      const direction = len < deadzone ? null : { x: dx / len, y: dy / len };
      current = { ...current, knobX: dx * k, knobY: dy * k, direction };
    },
    release(pointerId) {
      if (pointerId !== owner) return;
      owner = null;
      current = IDLE;
    },
    state: () => current,
    geometry: () => ({ baseRadiusPx: baseRadius, knobRadiusPx: sizes.knobDiameterPx / 2, deadzonePx: deadzone }),
  };
}

// 设备设置作用到页面根节点（UI-SET-003；04_ux/02 §10）：字号三档、高对比、三套色觉方案、界面动效写成根节点的
// data 属性，tokens.css 按属性换变量（世界画面的颜色也从这些变量读）。登录前的首屏也要生效，所以本模块不导入
// 设置清单（settings-model 带渲染配置等，体积大）；选项表与清单一致由 device-prefs.test.ts 保证；不放在 panels/ 下，因为首屏分包不许带面板代码。
// 危险预警与判定范围不在这里控制：这几项只换颜色、字号和动效，不隐藏任何东西。

/** 本地存储里设备设置的键（settings-store 共用）。 */
export const DEVICE_SETTINGS_KEY = "shj.settings.device";

export const PREF_OPTIONS = {
  font_scale: ["100", "115", "130"],
  contrast: ["standard", "high"],
  color_vision: ["off", "protan", "deutan", "tritan"],
} as const satisfies Readonly<Record<string, readonly string[]>>;

type PrefId = keyof typeof PREF_OPTIONS;

const pick = (prefs: Readonly<Record<string, unknown>>, id: PrefId): string => {
  const v = prefs[id];
  const options: readonly string[] = PREF_OPTIONS[id];
  return typeof v === "string" && options.includes(v) ? v : (options[0] ?? "");
};

const setAttr = (root: HTMLElement, name: string, value: string | null): void => {
  if (value === null) delete root.dataset[name];
  else root.dataset[name] = value;
};

/** 按设备设置改根节点的 data 属性；缺项或取值不合法按缺省（不写属性）。 */
export function applyDevicePrefs(prefs: Readonly<Record<string, unknown>>, root: HTMLElement): void {
  const font = pick(prefs, "font_scale");
  const contrast = pick(prefs, "contrast");
  const cvd = pick(prefs, "color_vision");
  setAttr(root, "fontScale", font === "100" ? null : font);
  setAttr(root, "contrast", contrast === "high" ? "high" : null);
  setAttr(root, "cvd", cvd === "off" ? null : cvd);
  setAttr(root, "motion", prefs["ui_motion"] === false ? "reduced" : null);
}

/** 读本地存储里的设备设置；存储不可用或内容损坏时为空对象。 */
export function readDevicePrefs(storage: Pick<Storage, "getItem"> | null): Readonly<Record<string, unknown>> {
  if (storage === null) return {};
  try {
    const parsed: unknown = JSON.parse(storage.getItem(DEVICE_SETTINGS_KEY) ?? "{}");
    return typeof parsed === "object" && parsed !== null && !Array.isArray(parsed) ? (parsed as Record<string, unknown>) : {};
  } catch {
    return {};
  }
}

/** 取浏览器本地存储；访问本身可能抛错（站点数据被禁用），取不到时返回 null。 */
export function browserStorage(): Storage | null {
  try {
    return typeof window === "undefined" ? null : window.localStorage;
  } catch {
    return null;
  }
}

/** 首屏启动时调用：在第一次渲染前把本设备的字号、对比度、色觉、动效作用到根节点。 */
export function applyStoredDevicePrefs(): void {
  if (typeof document === "undefined") return;
  applyDevicePrefs(readDevicePrefs(browserStorage()), document.documentElement);
}

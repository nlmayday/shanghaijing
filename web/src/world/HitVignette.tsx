// 自己受击的屏幕边缘轻红晕（总指挥 2026-12-26 手感裁定⑤）：每次受击重新挂载、重播一次淡出动画。
// 状态放在这个小组件里，受击不让整个世界页重渲染；触发函数经 bind 交给调用方。
import { useEffect, useState, type ReactElement } from "react";

export function HitVignette({ bind }: { readonly bind: (trigger: () => void) => void }): ReactElement | null {
  const [pulse, setPulse] = useState(0);
  useEffect(() => bind(() => setPulse((n) => n + 1)), [bind]);
  return pulse > 0 ? <div key={pulse} className="world__hit-vignette" data-testid="world-hit-vignette" aria-hidden="true" /> : null;
}

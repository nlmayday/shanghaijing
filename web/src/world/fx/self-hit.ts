// 受击主次（总指挥 2026-12-26 手感裁定⑤）：怪受击闪白照常；自己受击的闪白按 selfWhiteScale 减弱，
// 改由屏幕边缘的轻红晕提示（只在打到自己、扣了生命时）。只影响画面。
import config from "./fx-config.json";

export function selfWhite(white: number, isSelf: boolean): number {
  return isSelf ? white * config.hitReact.selfWhiteScale : white;
}

export function isSelfHpHit(d: { readonly targetEntityId: bigint; readonly hpDamage: bigint }, selfId: bigint | null): boolean {
  return selfId !== null && d.targetEntityId === selfId && d.hpDamage > 0n;
}

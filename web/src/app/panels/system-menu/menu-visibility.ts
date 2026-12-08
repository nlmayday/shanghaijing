// 系统菜单是否显示：会话已失效（被顶号、登录失效等，HUD 显示“返回登录”对话框）时一律不显示，
// 免得模态层的菜单遮罩盖住对话框（2026-12-08 开发机 e2e p1 第 16 步发现）。
export interface MenuVisibilityInput {
  readonly open: boolean;
  readonly sessionLost: boolean;
}

export function systemMenuShown({ open, sessionLost }: MenuVisibilityInput): boolean {
  return open && !sessionLost;
}

// 头顶名字与血条显示规则（P1-C19）：怪物挤在一起时名字条会叠成一串，
// 所以怪物只在选中、悬停或已受伤时显示；玩家与自己总显示。只影响画面。
export interface OverheadFacts {
  readonly isPlayer: boolean;
  readonly isSelf: boolean;
  /** 服务 NPC 名字总显示（P2-C14）；不给为 false。 */
  readonly isNpc?: boolean;
  readonly selected: boolean;
  readonly hovered: boolean;
  readonly hp: number;
  readonly hpMax: number;
}

export function overheadShown(f: OverheadFacts): boolean {
  if (f.isPlayer || f.isSelf || f.isNpc === true) return true;
  return f.selected || f.hovered || f.hp < f.hpMax;
}

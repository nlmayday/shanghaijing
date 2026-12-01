// 门派的美术资源 ID 与色调：选角卡头像、建角展示图、门派徽记（E 线已交付，按资源 ID 从清单加载）。
// 色调名对应 tokens 里的 --sect-<tone>-main / -accent。
import { rid, type ResourceId } from "../../../assets/manifest";

export type SectTone = "qingming" | "zhenyue" | "baicao" | "wanling";

export interface SectArt {
  readonly portrait: ResourceId;
  readonly emblem: ResourceId;
  readonly tone: SectTone;
}

const TONES: Readonly<Record<string, SectTone>> = { qmj: "qingming", zyw: "zhenyue", bcd: "baicao", wly: "wanling" };

/** 门派 ID（qmj 等）到美术；不认识的门派返回 null，界面退回纯色底。 */
export function sectArt(classId: string): SectArt | null {
  const tone = TONES[classId];
  if (tone === undefined) return null;
  const code = classId.toUpperCase();
  return { portrait: rid(`CHR_${code}_DEFAULT_PORTRAIT_V001`), emblem: rid(`UI_${code}_DEFAULT_EMBLEM_V001`), tone };
}

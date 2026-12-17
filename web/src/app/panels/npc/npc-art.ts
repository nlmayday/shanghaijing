// NPC 半身立绘的资源 ID（E 线已交付，CHR_NPC_<地区><序号>_BUST_V001，按资源 ID 从清单加载）。
import { rid, type ResourceId } from "../../../assets/manifest";

const NPC_ID = /^npc_([a-z]{2})_(\d{2})$/u;

/** NPC ID 到半身立绘；格式不认得返回 null，窗口不留立绘位。 */
export function npcBustId(npcId: string): ResourceId | null {
  const m = NPC_ID.exec(npcId);
  if (m === null) return null;
  return rid(`CHR_NPC_${(m[1] ?? "").toUpperCase()}${m[2] ?? ""}_BUST_V001`);
}

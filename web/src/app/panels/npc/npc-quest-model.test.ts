import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { QuestKind, QuestState } from "../../../gen/shj/v1/world_progress_pb";
import { NpcQuestEntrySchema, NpcServiceMenuSchema } from "../../../gen/shj/v1/world_npc_pb";
import { questRows, talkChoice, talkLines } from "./npc-quest-model";

const entry = (questId: string, over: MessageInitShape<typeof NpcQuestEntrySchema> = {}) =>
  create(NpcQuestEntrySchema, { questId, state: QuestState.AVAILABLE, kind: QuestKind.SIDE, titleKey: `loc.quest.${questId}.name`, ...over });
const menu = (...quests: ReturnType<typeof entry>[]) => create(NpcServiceMenuSchema, { npcId: "npc_qh_01", quests });
const line = (dialogueId: string, next = "", options: { optionId: string; textKey: string }[] = []) => ({ dialogueId, speakerNpcId: "npc_qh_01", textKey: `loc.dialogue.${dialogueId}`, nextDialogueId: next, options });

describe("NPC 任务行（P2-C08）", () => {
  it("只列可接与可交付；可交付在前，主线在支线前；其余状态不显示", () => {
    const rows = questRows(menu(entry("s1"), entry("m1", { kind: QuestKind.MAIN }), entry("c1", { state: QuestState.COMPLETABLE }), entry("x", { state: QuestState.COMPLETED })), 1);
    expect(rows.map((r) => [r.questId, r.action])).toEqual([["c1", "submit"], ["m1", "accept"], ["s1", "accept"]]);
  });

  it("节点门槛：服务端给的 required_node 高于角色节点时锁住并带上节点数；0、1 或节点未知不锁；交付不看门槛", () => {
    const rows = questRows(menu(entry("a", { requiredNode: 3 }), entry("b", { requiredNode: 1 }), entry("c", { state: QuestState.COMPLETABLE, requiredNode: 9 })), 2);
    expect(rows.map((r) => [r.questId, r.locked, r.requiredNode])).toEqual([["c", false, 9], ["a", true, 3], ["b", false, 1]]);
    expect(questRows(menu(entry("a", { requiredNode: 3 })), null)[0]!.locked).toBe(false);
    expect(questRows(menu(entry("a", { requiredNode: 3 })), 3)[0]!.locked).toBe(false);
  });
});

describe("任务对白展开", () => {
  it("从起始屏沿 next_dialogue_id 依次取；没有对白为空", () => {
    expect(talkLines({ dialogueId: "d1", lines: [line("d2"), line("d1", "d2")] }).map((l) => l.textKey)).toEqual(["loc.dialogue.d1", "loc.dialogue.d2"]);
    expect(talkLines(undefined)).toEqual([]);
  });

  it("门派视角屏（P2-B19）：带上本人门派；普通屏门派为空", () => {
    const lines = talkLines({ dialogueId: "d1", lines: [{ ...line("d1", "d2"), factionClassId: "" }, { ...line("d2"), factionClassId: "qmj", speakerNpcId: "npc_wenxizhao" }] });
    expect(lines.map((l) => l.factionClassId)).toEqual(["", "qmj"]);
    expect(lines[1]?.speakerNpcId).toBe("npc_wenxizhao");
    expect(talkLines({ dialogueId: "", lines: [] })).toEqual([]);
  });

  it("起始屏 ID 为空时从第一屏起；遇到环或缺屏就停，最多 4 屏", () => {
    expect(talkLines({ dialogueId: "", lines: [line("a", "b"), line("b", "a")] }).map((l) => l.textKey)).toEqual(["loc.dialogue.a", "loc.dialogue.b"]);
    expect(talkLines({ dialogueId: "a", lines: [line("a", "zz")] })).toHaveLength(1);
    const many = ["a", "b", "c", "d", "e"].map((id, i, all) => line(id, all[i + 1] ?? ""));
    expect(talkLines({ dialogueId: "a", lines: many })).toHaveLength(4);
  });

  it("带选项的屏是最后一屏（选项不在这里处理）", () => {
    expect(talkLines({ dialogueId: "a", lines: [line("a", "b", [{ optionId: "o", textKey: "k" }]), line("b")] })).toHaveLength(1);
  });
});

// P2-S07f：进行中、在等本 NPC 对白选择的任务（state ACTIVE），对白最后一屏带选项，选了发 DialogueChoose。
describe("等对白选择的任务", () => {
  it("ACTIVE 条目出行，动作为 choose，排在可交付之后、可接之前", () => {
    const rows = questRows(menu(entry("a1"), entry("c1", { state: QuestState.ACTIVE }), entry("s1", { state: QuestState.COMPLETABLE })), 1);
    expect(rows.map((r) => [r.questId, r.action])).toEqual([["s1", "submit"], ["c1", "choose"], ["a1", "accept"]]);
  });

  it("选项取对白里第一屏带选项的那屏：对白 ID 与选项", () => {
    const view = { dialogueId: "d1", lines: [line("d1", "d2"), line("d2", "", [{ optionId: "o1", textKey: "k1" }, { optionId: "o2", textKey: "k2" }])] };
    expect(talkChoice(view)).toEqual({ dialogueId: "d2", options: [{ optionId: "o1", textKey: "k1" }, { optionId: "o2", textKey: "k2" }] });
    expect(talkChoice({ dialogueId: "d1", lines: [line("d1")] })).toBeNull();
    expect(talkChoice(undefined)).toBeNull();
  });

  it("choose 行带上选项", () => {
    const dialogue = { dialogueId: "d1", lines: [line("d1", "", [{ optionId: "o1", textKey: "k1" }])] };
    const [row] = questRows(menu(entry("c1", { state: QuestState.ACTIVE, dialogue })), 1);
    expect(row!.choice?.options.map((o) => o.optionId)).toEqual(["o1"]);
  });
});

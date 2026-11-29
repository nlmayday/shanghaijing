// 预测器产出的移动消息 → 协议负载。移动意图不排队，离线即丢（net 层按负载类别处理）。
import { create } from "@bufbuild/protobuf";
import { MoveIntentSchema, MoveStopSchema } from "../../gen/shj/v1/world_pb";
import type { KnownPayload } from "../../net/codec";
import type { OutgoingMove } from "./types";

export function toPayload(m: OutgoingMove): KnownPayload {
  const reportedPosition = { xMm: m.reported.xMm, yMm: m.reported.yMm };
  if (m.kind === "direction") {
    return { case: "moveIntent", value: create(MoveIntentSchema, { seq: m.seq, mode: { case: "direction", value: { angleMdeg: m.angleMdeg } }, reportedPosition }) };
  }
  if (m.kind === "path") {
    const waypoints = m.waypoints.map((w) => ({ xMm: w.xMm, yMm: w.yMm }));
    return { case: "moveIntent", value: create(MoveIntentSchema, { seq: m.seq, mode: { case: "path", value: { waypoints } }, reportedPosition }) };
  }
  return { case: "moveStop", value: create(MoveStopSchema, { seq: m.seq, reportedPosition, facing: { angleMdeg: m.facingMdeg } }) };
}

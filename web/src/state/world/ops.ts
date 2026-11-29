// 状态更新顺带产生的插值缓冲操作。状态归约是纯函数，缓冲写入由容器统一执行。
import type { PoseSample } from "./interpolation";

export type PoseOp =
  | { readonly kind: "push"; readonly id: bigint; readonly sample: PoseSample }
  | { readonly kind: "drop"; readonly id: bigint };

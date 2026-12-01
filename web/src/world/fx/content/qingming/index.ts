// 青冥剑修的表现键登记（P1-F03）：每个键懒加载同一个分包里的模块。
import type { FxStage } from "../../stage";
import type { FxLoader, FxModule } from "../../types";
import type * as Modules from "./modules";

const load = (pick: (m: typeof Modules) => FxModule<FxStage>): FxLoader<FxStage> => () => import("./modules").then(pick);

export const qingmingLoaders: Readonly<Record<string, FxLoader<FxStage>>> = {
  fx_qmj_cast_slash: load((m) => m.castSlash),
  fx_qmj_cast_dash: load((m) => m.castDash),
  fx_qmj_s1_cast: load((m) => m.castCharge),
  fx_qmj_q1_cast: load((m) => m.castWhirl),
  fx_qmj_q2_cast: load((m) => m.castField),
  fx_qmj_hit_light: load((m) => m.hitLight),
  fx_qmj_hit_heavy: load((m) => m.hitHeavy),
  fx_qmj_q2_tick: load((m) => m.fieldTick),
  fx_qmj_q2_zone: load((m) => m.fieldZone),
};

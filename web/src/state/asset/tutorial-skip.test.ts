import { describe, expect, it } from "vitest";
import { AssetOperation } from "../../gen/shj/v1/asset_types_pb";
import { tutorialSkipSpec } from "./tutorial-skip";

// 一键跳过强制教学（P2-B15）：资产命令 TUTORIAL_SKIP，只带流程 ID；发什么由服务端定（结果的 grants）。
describe("一键跳过强制教学", () => {
  it("操作 TUTORIAL_SKIP，命令体带流程 ID，没有目标与期望版本", () => {
    const spec = tutorialSkipSpec("tut_forced");
    expect(spec.operation).toBe(AssetOperation.TUTORIAL_SKIP);
    expect(spec.key).toBe("tutorial-skip:tut_forced");
    expect(spec.targetIds).toEqual([]);
    const built = spec.build({ requestId: "r1", configHash: "c", clientBuild: "b" } as never);
    expect(built.value).toMatchObject({ requestId: "r1", operation: AssetOperation.TUTORIAL_SKIP, body: { case: "tutorialSkip", value: { flowId: "tut_forced" } } });
  });
});

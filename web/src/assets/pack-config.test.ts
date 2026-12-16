// 资源包根地址与皮肤（docs/architecture/assets.md §5、§6）：部署时改 index.html 里的 meta，不用重新构建。
import { describe, expect, it } from "vitest";
import { DEFAULT_PACK_BASE, packConfigFrom } from "./pack-config";

const meta = (values: Record<string, string>) => (name: string): string | null => values[name] ?? null;

describe("资源包根地址", () => {
  it("没配置时用同域 packs/", () => {
    expect(packConfigFrom(meta({}))).toEqual({ base: DEFAULT_PACK_BASE, skin: null });
    expect(DEFAULT_PACK_BASE).toBe("packs/");
  });

  it("可配成对象存储的桶地址；末尾补斜杠", () => {
    expect(packConfigFrom(meta({ "shj-pack-base": "https://cdn.example.com/shj/packs" })).base).toBe("https://cdn.example.com/shj/packs/");
    expect(packConfigFrom(meta({ "shj-pack-base": "assets/packs/" })).base).toBe("assets/packs/");
  });

  it("不合法的地址（javascript:、data:、空白、协议相对）退回默认", () => {
    for (const bad of ["javascript:alert(1)//", "data:text/plain,x/", "  ", "//evil.example.com/"]) {
      expect(packConfigFrom(meta({ "shj-pack-base": bad })).base).toBe(DEFAULT_PACK_BASE);
    }
  });
});

describe("皮肤", () => {
  it("配置了皮肤名就带上；名字只允许小写字母、数字、连字符、下划线（与 P2-D16 打包端一致）", () => {
    expect(packConfigFrom(meta({ "shj-skin": "spring_2027" })).skin).toBe("spring_2027");
    expect(packConfigFrom(meta({ "shj-skin": "Spring" })).skin).toBeNull();
    expect(packConfigFrom(meta({ "shj-skin": "../x" })).skin).toBeNull();
    expect(packConfigFrom(meta({ "shj-skin": "" })).skin).toBeNull();
  });
});

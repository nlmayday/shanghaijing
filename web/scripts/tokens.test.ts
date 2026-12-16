import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { basePx, contrast, parseBaseTokens, parseHex, resolve } from "./tokens-lib.ts";

const cssPath = fileURLToPath(new URL("../src/styles/tokens.css", import.meta.url));
const css = readFileSync(cssPath, "utf8");
const tokens = parseBaseTokens(css);
const names = [...tokens.keys()];
const color = (name: string) => parseHex(resolve(tokens, name));

// 命名约定：--<类别>-<名称>，小写，连字符分隔。类别前缀只能取下表。
const CATEGORY_PREFIXES: Record<string, readonly string[]> = {
  颜色: ["c", "sect", "q", "risk", "rel", "dmg"],
  字号: ["fs", "fw", "lh"],
  间距: ["sp", "safe", "gap"],
  圆角: ["r"],
  阴影: ["sh"],
  动效时长: ["dur", "ease"],
  触控尺寸: ["touch"],
};
// grad、pattern、corner、ls：P1 界面打磨的面板材质（渐变、云纹、角饰尺寸、标题字距）；row：PC 键鼠紧凑列表的行高（P2-C14）。
const SUPPORT_PREFIXES = ["u", "font", "shape", "border", "z", "joystick", "viewport", "world", "px", "grad", "pattern", "corner", "ls", "row", "win"];
const ALL_PREFIXES = new Set([...Object.values(CATEGORY_PREFIXES).flat(), ...SUPPORT_PREFIXES]);
const prefixOf = (n: string): string => n.slice(2).split("-")[0] ?? "";

const QUALITY = ["fan", "ling", "bao", "xian", "shen"];
const RISK = ["safe", "field", "huang", "xuan", "di", "tian"];
const RELATION = ["self", "party", "guild", "neutral", "grey", "red", "enemy", "monster"];
const DAMAGE = ["hit", "crit", "dot", "heal", "shield", "taken"];
const SECTS = ["qingming", "zhenyue", "baicao", "wanling"];

describe("tokens 清单", () => {
  it("命名符合约定", () => {
    for (const n of names) {
      expect(n, n).toMatch(/^--[a-z][a-z0-9]*(-[a-z0-9]+)*$/u);
      expect(ALL_PREFIXES.has(prefixOf(n)), `${n} 的类别前缀未登记`).toBe(true);
    }
  });

  it("七类都有", () => {
    for (const [cat, prefixes] of Object.entries(CATEGORY_PREFIXES)) {
      expect(names.some((n) => prefixes.includes(prefixOf(n))), cat).toBe(true);
    }
  });

  it("清单快照", () => {
    expect([...names].sort()).toMatchSnapshot();
  });

  it("国风面板材质齐全：面板与按钮三态渐变、云纹、金描边、辉光、标题字体", () => {
    const material = [
      "--grad-panel", "--grad-panel-hover",
      "--grad-gold", "--grad-gold-hover", "--grad-gold-press",
      "--grad-secondary", "--grad-secondary-hover", "--grad-input",
      "--grad-hp", "--grad-mp", "--grad-bar-back", "--grad-title", "--grad-divider",
      "--grad-mountain-sky", "--grad-mist", "--grad-vignette",
      "--pattern-cloud", "--pattern-cloud-size",
      "--c-gold-line", "--c-hover", "--c-press", "--c-glass",
      "--sh-inset", "--sh-glow", "--sh-hud", "--sh-input",
      "--font-title", "--corner-size",
    ];
    for (const n of material) expect(tokens.has(n), n).toBe(true);
  });

  it("全部 var() 引用都能解析", () => {
    for (const n of names) expect(() => resolve(tokens, n), n).not.toThrow();
  });
});

describe("颜色语义", () => {
  it("四门派各有主色与辅色", () => {
    for (const s of SECTS) {
      expect(tokens.has(`--sect-${s}-main`), s).toBe(true);
      expect(tokens.has(`--sect-${s}-accent`), s).toBe(true);
    }
  });

  const families: [string, readonly string[]][] = [
    ["q", QUALITY],
    ["risk", RISK],
    ["rel", RELATION],
    ["dmg", DAMAGE],
  ];

  it.each(families)("%s：每个颜色都配一个形状标识，且同族形状互不相同", (family, ids) => {
    const marks = ids.map((id) => {
      expect(tokens.has(`--${family}-${id}`), `--${family}-${id}`).toBe(true);
      const mark = `--${family}-${id}-mark`;
      expect(tokens.has(mark), mark).toBe(true);
      const shape = resolve(tokens, mark);
      expect(shape, mark).toMatch(/^(polygon|circle|ellipse|inset)\(/u);
      return shape;
    });
    expect(new Set(marks).size).toBe(ids.length);
  });

  it("族内没有未配标识的颜色", () => {
    const colorTokens = names.filter((n) => /^--(q|risk|rel|dmg)-[a-z]+$/u.test(n));
    for (const n of colorTokens) expect(tokens.has(`${n}-mark`), n).toBe(true);
  });

  it("品阶另有边框纹样", () => {
    const borders = QUALITY.map((q) => resolve(tokens, `--q-${q}-border`));
    expect(new Set(borders).size).toBe(QUALITY.length);
  });
});

describe("对比度", () => {
  const BODY = 7; // 正文：小屏 14px，取 AAA
  const SMALL = 4.5; // 次要文字、风险、金额、品阶名
  const LARGE = 3; // 世界里的名字与飘字（描边显示）

  it("正文对背景与面板", () => {
    for (const bg of ["--c-bg", "--c-surface", "--c-surface-raised"]) {
      expect(contrast(color("--c-text"), color(bg)), bg).toBeGreaterThanOrEqual(BODY);
      expect(contrast(color("--c-text-dim"), color(bg)), bg).toBeGreaterThanOrEqual(SMALL);
    }
  });

  it("状态标签文字（玄玉色“寻路中”“追踪中”）对背景与面板", () => {
    for (const bg of ["--c-bg", "--c-surface", "--c-surface-raised"]) {
      expect(contrast(color("--c-jade-text"), color(bg)), bg).toBeGreaterThanOrEqual(SMALL);
    }
  });

  it("风险与金额文字对面板", () => {
    const fg = [...RISK.map((r) => `--risk-${r}`), "--c-amount", "--c-danger", "--c-warn", "--c-success"];
    for (const f of fg) {
      for (const bg of ["--c-surface", "--c-surface-raised"]) {
        expect(contrast(color(f), color(bg)), `${f} / ${bg}`).toBeGreaterThanOrEqual(SMALL);
      }
    }
  });

  it("品阶名对面板", () => {
    for (const q of QUALITY) {
      expect(contrast(color(`--q-${q}`), color("--c-surface")), q).toBeGreaterThanOrEqual(SMALL);
    }
  });

  it("关系色与伤害色对世界背景", () => {
    for (const n of [...RELATION.map((r) => `--rel-${r}`), ...DAMAGE.map((d) => `--dmg-${d}`)]) {
      expect(contrast(color(n), color("--c-bg")), n).toBeGreaterThanOrEqual(LARGE);
    }
  });

  it("主按钮文字对主按钮底色", () => {
    expect(contrast(color("--c-on-accent"), color("--c-accent"))).toBeGreaterThanOrEqual(SMALL);
  });
});

describe("尺寸（844×390 基准）", () => {
  it("触控目标不小于 44，关键战斗键不小于 56", () => {
    expect(basePx(tokens, "--touch-min")).toBeGreaterThanOrEqual(44);
    expect(basePx(tokens, "--touch-combat")).toBeGreaterThanOrEqual(56);
  });

  it("同类目标间距至少 8，安全边距至少 12", () => {
    expect(basePx(tokens, "--gap-target")).toBeGreaterThanOrEqual(8);
    expect(basePx(tokens, "--safe-min")).toBeGreaterThanOrEqual(12);
  });

  it("正文最小 14，风险与金额 16", () => {
    expect(basePx(tokens, "--fs-body")).toBeGreaterThanOrEqual(14);
    expect(basePx(tokens, "--fs-risk")).toBeGreaterThanOrEqual(16);
    expect(basePx(tokens, "--fs-amount")).toBeGreaterThanOrEqual(16);
    const allFs = names.filter((n) => prefixOf(n) === "fs");
    for (const n of allFs) expect(basePx(tokens, n), n).toBeGreaterThanOrEqual(14);
  });

  it("尺寸都随 --u 缩放（PC 是同一套变量的放大）", () => {
    for (const n of names.filter((x) => ["fs", "sp", "gap", "safe", "r", "touch", "joystick"].includes(prefixOf(x)))) {
      expect(tokens.get(n), n).toMatch(/var\(--u\)|^var\(--/u);
    }
  });

  it("基准 --u 为 1px，PC 视口放大", () => {
    expect(tokens.get("--u")).toBe("1px");
    expect(css).toMatch(/@media[^{]*min-width:\s*1280px[^{]*\{\s*:root\s*\{[^}]*--u:\s*1\.\d+px/u);
  });
});

describe("辅助覆盖入口", () => {
  it("高对比与三套色觉方案都有覆盖块", () => {
    expect(css).toMatch(/:root\[data-contrast="high"\]/u);
    for (const cvd of ["protan", "deutan", "tritan"]) expect(css).toContain(`:root[data-cvd="${cvd}"]`);
  });

  it("字号 100%/115%/130% 三档", () => {
    expect(css).toMatch(/:root\[data-font-scale="115"\][^}]*--font-scale:\s*1\.15/u);
    expect(css).toMatch(/:root\[data-font-scale="130"\][^}]*--font-scale:\s*1\.3/u);
  });

  it("减少动效时动效时长归零", () => {
    expect(css).toMatch(/prefers-reduced-motion:\s*reduce/u);
  });
});

// 方案 C 样式参考单（art/ui_decor/UI_STYLEGUIDE_C_CONCEPT_V001，1× CSS 规格；总指挥 2026-12-02）：数值只在 tokens 里定义一次。
describe("方案 C 样式参考单", () => {
  const val = (n: string): string => resolve(tokens, n).toLowerCase().replace(/\s+/gu, " ");
  const SMALL = 4.5;

  it("窗口面板：#071D1E→#0B3533 渐变、2px #C9A55B 描边、圆角 12、阴影 0 8 24 / 42%", () => {
    expect(val("--grad-panel")).toContain("#071d1e");
    expect(val("--grad-panel")).toContain("#0b3533");
    expect(val("--c-gold")).toBe("#c9a55b");
    expect(basePx(tokens, "--r-panel")).toBe(12);
    expect(val("--sh-panel")).toContain("calc(8 * 1px) calc(24 * 1px) rgb(0 0 0 / 42%)");
  });

  it("小面板内描边 #2D9487；登录面板 #071D1E/94%、圆角 16", () => {
    expect(val("--c-panel-inner")).toBe("#2d9487");
    expect(val("--grad-login-panel")).toContain("rgb(7 29 30 / 94%)");
    expect(basePx(tokens, "--r-login")).toBe(16);
  });

  it("主按钮 #0F5E58；次按钮 #1F2D2B 底、#9E7A43 描边；按钮圆角 18；大号进入按钮 #0F6A60→#0B443F、圆角 22", () => {
    expect(val("--c-btn-primary")).toBe("#0f5e58");
    expect(val("--grad-btn-primary")).toContain("#0f5e58");
    expect(val("--c-btn-secondary")).toBe("#1f2d2b");
    expect(val("--c-btn-secondary-line")).toBe("#9e7a43");
    expect(basePx(tokens, "--r-btn")).toBe(18);
    expect(val("--grad-btn-hero")).toContain("#0f6a60");
    expect(val("--grad-btn-hero")).toContain("#0b443f");
    expect(basePx(tokens, "--r-hero")).toBe(22);
  });

  it("输入框 #061D1E/92%、圆角 10、focus 青玉辉光；提示框 #071D1E/96%、圆角 8、阴影 0 6 20 / 45%", () => {
    expect(val("--c-input")).toBe("rgb(6 29 30 / 92%)");
    expect(basePx(tokens, "--r-input")).toBe(10);
    expect(val("--sh-focus-jade")).toContain("rgb(");
    expect(val("--c-tip")).toBe("rgb(7 29 30 / 96%)");
    expect(basePx(tokens, "--r-tip")).toBe(8);
    expect(val("--sh-tip")).toContain("calc(6 * 1px) calc(20 * 1px) rgb(0 0 0 / 45%)");
  });

  it("技能格圆角 6；生命 #B13028、灵力 #18B5BE、槽底 #041718（从左到右渐变）；经验条圆角 6、填充 #6BC7A0", () => {
    expect(basePx(tokens, "--r-cell")).toBe(6);
    expect(val("--c-hp")).toBe("#b13028");
    expect(val("--c-mp")).toBe("#18b5be");
    expect(val("--c-bar-track")).toBe("#041718");
    expect(val("--grad-hp")).toContain("90deg");
    expect(val("--grad-mp")).toContain("90deg");
    expect(val("--c-exp")).toBe("#6bc7a0");
    expect(basePx(tokens, "--r-exp")).toBe(6);
  });

  it("动效 120–180ms ease-out", () => {
    for (const n of ["--dur-fast", "--dur-base"]) {
      const ms = Number(/^(\d+)ms$/u.exec(val(n))?.[1]);
      expect(ms, n).toBeGreaterThanOrEqual(120);
      expect(ms, n).toBeLessThanOrEqual(180);
    }
  });

  it("主按钮文字对主按钮底色", () => {
    expect(contrast(color("--c-on-primary"), color("--c-btn-primary"))).toBeGreaterThanOrEqual(SMALL);
  });
});

// 云纹是几层渐变，尺寸就要给几项：少给时 background-size 列表会循环，面板底色渐变被当成云纹小块平铺，
// 出现每 32 单位一道的横向明暗带（总指挥 2026-12-08 发现）。
describe("云纹层数与尺寸项数一致", () => {
  const layers = (v: string): number => v.split(/,(?![^(]*\))/u).filter((s) => s.trim() !== "").length;
  it("--pattern-cloud 的渐变层数等于 --pattern-cloud-size 的尺寸项数", () => {
    const pattern = resolve(tokens, "--pattern-cloud");
    const size = resolve(tokens, "--pattern-cloud-size");
    expect(layers(size)).toBe((pattern.match(/radial-gradient\(/gu) ?? []).length);
  });
});

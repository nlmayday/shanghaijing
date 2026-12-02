// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { t } from "../../../i18n";
import { makeAccountError } from "../../../state/account";
import { CreateCharacterScreen, type CreateCharacterScreenProps } from "./CreateCharacterScreen";
import { CLASS_IDS } from "./roster-data";

afterEach(cleanup);

function show(over: Partial<CreateCharacterScreenProps> = {}) {
  const props: CreateCharacterScreenProps = {
    openClassIds: ["qmj"],
    pending: false,
    error: null,
    onSubmit: vi.fn(),
    onBack: vi.fn(),
    ...over,
  };
  const view = render(<CreateCharacterScreen {...props} />);
  return { props, view };
}

const nameField = (): HTMLInputElement => screen.getByLabelText(t("loc.ui.role.name_label")) as HTMLInputElement;
const typeName = (v: string): void => {
  fireEvent.change(nameField(), { target: { value: v } });
};
const submitButton = (): HTMLElement => screen.getByRole("button", { name: t("loc.ui.role.create_submit") });

describe("UI-ROLE-002 门派说明", () => {
  it("四个门派各显示定位与团队作用，不显示攻击距离与操作复杂度（DEC-2026-118④）", () => {
    show();
    for (const id of CLASS_IDS) {
      const card = screen.getByTestId(`class-card-${id}`);
      for (const field of ["name", "role", "team"] as const) {
        expect(within(card).getByText(t(`loc.class.${id}.${field}`))).toBeTruthy();
      }
      for (const label of ["role", "team"] as const) {
        expect(within(card).getByText(t(`loc.ui.role.field.${label}`))).toBeTruthy();
      }
      for (const hidden of ["攻击距离", "操作复杂度"]) {
        expect(within(card).queryByText(hidden)).toBeNull();
      }
      expect(card.querySelectorAll(".class-card__row")).toHaveLength(2);
    }
  });

  it("只开放的门派可选；其余禁用并说明“本阶段未开放”", () => {
    show({ openClassIds: ["qmj"] });
    const open = screen.getByRole("radio", { name: new RegExp(t("loc.class.qmj.name"), "u") });
    expect(open.getAttribute("aria-checked")).toBe("true");
    for (const id of ["zyw", "bcd", "wly"]) {
      const card = screen.getByTestId(`class-card-${id}`);
      const radio = within(card).getByRole("radio");
      expect(radio.getAttribute("aria-disabled")).toBe("true");
      expect(within(card).getByText(t("loc.ui.role.class_not_open"))).toBeTruthy();
      fireEvent.click(radio);
      expect(radio.getAttribute("aria-checked")).toBe("false");
    }
  });

  it("开放名单由服务端给出：名单里多一个门派，它就可选，不写死剑修", () => {
    show({ openClassIds: ["qmj", "bcd"] });
    const radio = within(screen.getByTestId("class-card-bcd")).getByRole("radio");
    expect(radio.getAttribute("aria-disabled")).toBeNull();
    fireEvent.click(radio);
    expect(radio.getAttribute("aria-checked")).toBe("true");
  });

  it("没有任何开放门派：提交禁用并说明原因", () => {
    show({ openClassIds: [] });
    typeName("甲乙");
    expect(submitButton().getAttribute("aria-disabled")).toBe("true");
    expect(submitButton().dataset["awaiting"]).toBeUndefined();
    expect(screen.getByText(t("loc.ui.role.need_class"))).toBeTruthy();
  });
});

describe("UI-ROLE-002 门派展示（P1 界面打磨）", () => {
  it("左侧大图显示当前选中门派的建角展示图；换选门派后跟着换", () => {
    show({ openClassIds: ["qmj", "bcd"] });
    const showcase = (): string | null => screen.getByTestId("create-showcase").querySelector("[data-asset-id]")?.getAttribute("data-asset-id") ?? null;
    expect(showcase()).toBe("CHR_QMJ_DEFAULT_PORTRAIT_V001");
    expect(screen.getByTestId("create-showcase").dataset["sect"]).toBe("qingming");
    fireEvent.click(within(screen.getByTestId("class-card-bcd")).getByRole("radio"));
    expect(showcase()).toBe("CHR_BCD_DEFAULT_PORTRAIT_V001");
  });

  it("每张门派卡带门派徽记", () => {
    show();
    for (const id of CLASS_IDS) {
      const emblem = screen.getByTestId(`class-card-${id}`).querySelector("[data-asset-id]");
      expect(emblem?.getAttribute("data-asset-id")).toBe(`UI_${id.toUpperCase()}_DEFAULT_EMBLEM_V001`);
    }
  });

  it("展示区写出门派名与定位，读屏可读", () => {
    show();
    const showcase = screen.getByTestId("create-showcase");
    expect(within(showcase).getByText(t("loc.class.qmj.name"))).toBeTruthy();
    expect(within(showcase).getByText(t("loc.class.qmj.role"))).toBeTruthy();
  });
});

describe("UI-ROLE-002 名称输入", () => {
  // 总指挥验收意见：“2–8 个汉字”只在输入框占位符出现一次，下方常驻的是另一条规则说明，不重复。
  it("占位符写字数，输入框下方常驻规则说明（不含空格、字母、数字和符号），两处不重复，输入后仍在", () => {
    show();
    expect(screen.getByPlaceholderText("2–8 个汉字")).toBeTruthy();
    expect(screen.getByTestId("name-rule").textContent).toBe(t("loc.ui.role.name_rule"));
    expect(screen.getByTestId("name-rule").textContent).not.toContain("2–8");
    typeName("甲乙");
    expect(screen.getByTestId("name-rule").textContent).toBe(t("loc.ui.role.name_rule"));
  });

  it("1 个字：离开输入框时提示长度规则（格式类），但不拦截提交（以服务端为准）", () => {
    const { props } = show();
    typeName("甲");
    expect(screen.queryByRole("alert")).toBeNull();
    fireEvent.blur(nameField());
    expect(screen.getByRole("alert").textContent).toBe("角色名只能使用 2–8 个汉字");
    fireEvent.click(submitButton());
    expect(props.onSubmit).toHaveBeenCalledWith({ name: "甲", classId: "qmj" });
  });

  it.each([
    ["Abc", "角色名只能使用汉字，不能含字母或数字"],
    ["李白1", "角色名只能使用汉字，不能含字母或数字"],
    ["青 云", "角色名只能使用汉字，不能含符号或空格"],
  ])("输入 %s：提交前预检提示“%s”，仍可提交", (name, text) => {
    const { props } = show();
    typeName(name);
    expect(screen.queryByRole("alert")).toBeNull();
    fireEvent.blur(nameField());
    expect(screen.getByRole("alert").textContent).toBe(text);
    fireEvent.click(submitButton());
    expect(props.onSubmit).toHaveBeenCalledWith({ name, classId: "qmj" });
  });

  it("2 个字：没有即时提示", () => {
    show();
    typeName("甲乙");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("返回用通用次按钮（方案 C 样式）", () => {
    show();
    expect(screen.getByRole("button", { name: t("loc.ui.role.create_back") }).classList.contains("ui-button--secondary")).toBe(true);
  });

  it("必填类：名称为空时失焦不提示，点“创建”后才在输入框下提示", () => {
    show();
    fireEvent.blur(nameField());
    expect(screen.queryByRole("alert")).toBeNull();
    fireEvent.click(submitButton());
    expect(screen.getByRole("alert").textContent).toBe(t("loc.ui.role.need_name"));
    typeName("甲乙");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("名称为空：提交禁用并说明原因", () => {
    const { props } = show();
    expect(submitButton().getAttribute("aria-disabled")).toBe("true");
    expect(submitButton().dataset["awaiting"]).toBe("true");
    expect(screen.getByText(t("loc.ui.role.need_name"))).toBeTruthy();
    fireEvent.click(submitButton());
    expect(props.onSubmit).not.toHaveBeenCalled();
  });

  const serverCases: readonly [ErrorCode, string][] = [
    [ErrorCode.CHARACTER_NAME_TAKEN, "loc.err.character_name_taken"],
    [ErrorCode.CHARACTER_NAME_SENSITIVE, "loc.err.character_name_sensitive"],
    [ErrorCode.CHARACTER_NAME_FORBIDDEN_CHAR, "loc.err.character_name_forbidden_char"],
    [ErrorCode.CHARACTER_NAME_IMPERSONATION, "loc.err.character_name_impersonation"],
    [ErrorCode.CHARACTER_NAME_LENGTH, "loc.err.character_name_length"],
    [ErrorCode.CHARACTER_NAME_LATIN_DIGIT, "loc.err.character_name_latin_digit"],
    [ErrorCode.CHARACTER_NAME_SYMBOL, "loc.err.character_name_symbol"],
  ];
  it.each(serverCases)("服务端返回 %i：名称框下显示对应文案", (code, key) => {
    show({ error: makeAccountError(code, [], false) });
    const alerts = screen.getAllByRole("alert");
    expect(alerts).toHaveLength(1);
    expect(alerts[0]?.textContent).toContain(t(key as "loc.err.character_name_taken"));
  });

  it("名称改动后服务端错误不再显示，避免提示过期", () => {
    show({ error: makeAccountError(ErrorCode.CHARACTER_NAME_TAKEN, [], false) });
    expect(screen.getByRole("alert").textContent).toContain(t("loc.err.character_name_taken"));
    typeName("甲乙丙");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("请求号被不同内容重用（DEC-2026-144②）：表单底部说明，请重新提交", () => {
    show({ error: makeAccountError(ErrorCode.REQUEST_ID_REUSED, ["request_id"], false) });
    expect(screen.getByRole("alert").textContent).toBe("请求已变更，请重新提交");
  });

  it("非名称类错误（角色槽满）显示在表单底部", () => {
    show({ error: makeAccountError(ErrorCode.CHARACTER_SLOTS_FULL, [], false) });
    expect(screen.getByRole("alert").textContent).toContain(t("loc.err.character_slots_full"));
  });
});

describe("UI-ROLE-002 提交与返回", () => {
  it("提交中：按钮进行中，重复点击不再提交", async () => {
    const { props, view } = show();
    typeName("甲乙");
    await act(async () => {
      fireEvent.click(submitButton());
    });
    expect(props.onSubmit).toHaveBeenCalledTimes(1);
    view.rerender(<CreateCharacterScreen {...props} pending />);
    expect(submitButton().getAttribute("aria-busy")).toBe("true");
    fireEvent.click(submitButton());
    expect(props.onSubmit).toHaveBeenCalledTimes(1);
  });

  it("返回回到角色选择", () => {
    const { props } = show();
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.role.create_back") }));
    expect(props.onBack).toHaveBeenCalledTimes(1);
  });
});

describe("UI-ROLE-002 随机名与键盘（上线标准）", () => {
  it("点“随机名”：名字框填入一个通过预检的名字，没有即时提示，提交可用", () => {
    const { props } = show({ rng: () => 0.3 });
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.role.random_name") }));
    expect(nameField().value.length).toBeGreaterThanOrEqual(2);
    expect(screen.queryByRole("alert")).toBeNull();
    fireEvent.click(submitButton());
    expect(props.onSubmit).toHaveBeenCalledWith({ name: nameField().value, classId: "qmj" });
  });

  it("提交进行中：随机名按钮禁用", () => {
    show({ pending: true });
    expect(screen.getByRole("button", { name: t("loc.ui.role.random_name") }).getAttribute("aria-disabled")).toBe("true");
  });

  it("创建按钮标出 Enter；在名字框里按 Enter 提交；Esc 返回", () => {
    const { props } = show();
    expect(submitButton().querySelector(".ui-button__key")?.textContent).toBe("Enter");
    typeName("甲乙");
    fireEvent.keyDown(nameField(), { key: "Enter" });
    expect(props.onSubmit).toHaveBeenCalledWith({ name: "甲乙", classId: "qmj" });
    fireEvent.keyDown(window, { key: "Escape" });
    expect(props.onBack).toHaveBeenCalledTimes(1);
  });

  it("预览区写出所选门派的定位与团队作用；未开放的门派卡标明", () => {
    show();
    const showcase = screen.getByTestId("create-showcase");
    expect(within(showcase).getByText(t("loc.class.qmj.team"))).toBeTruthy();
    expect(within(screen.getByTestId("class-card-zyw")).getByText(t("loc.ui.role.class_not_open"))).toBeTruthy();
  });
});

import { describe, expect, it } from "vitest";
import { detectEnvelope, forwardEvents } from "./boot";
import { createBufferedTelemetry, type UiEvent } from "./ui-events";

const ev = (id: string): UiEvent => ({ name: "ui.screen.opened", screen_id: id, entry: "direct", navigation_id: "n1" });

describe("createBufferedTelemetry.subscribe", () => {
  it("notifies listeners of later events until unsubscribed", () => {
    const t = createBufferedTelemetry();
    const seen: UiEvent[] = [];
    const off = t.subscribe((e) => seen.push(e));
    t.emit(ev("A"));
    off();
    t.emit(ev("B"));
    expect(seen).toEqual([ev("A")]);
  });
});

describe("forwardEvents", () => {
  it("replays buffered events (pre-login) then forwards new ones", () => {
    const t = createBufferedTelemetry();
    t.emit(ev("PRE"));
    const got: UiEvent[] = [];
    const off = forwardEvents(t, { emit: (e) => got.push(e) });
    t.emit(ev("LIVE"));
    expect(got).toEqual([ev("PRE"), ev("LIVE")]);
    off();
    t.emit(ev("AFTER"));
    expect(got).toHaveLength(2);
  });
});

describe("detectEnvelope", () => {
  const base = { coarsePointer: false, narrowScreen: false, deviceMemoryGb: 8, cores: 8 };
  it("maps pointer and screen to platform and input type", () => {
    expect(detectEnvelope(base)).toEqual({ platform: "WEB_PC", deviceTier: "HIGH", inputType: "KEYBOARD_MOUSE" });
    expect(detectEnvelope({ ...base, coarsePointer: true, narrowScreen: true })).toMatchObject({ platform: "WEB_MOBILE", inputType: "TOUCH" });
  });
  it("derives device tier from memory and cores, MID when unknown", () => {
    expect(detectEnvelope({ ...base, deviceMemoryGb: 2 }).deviceTier).toBe("LOW");
    expect(detectEnvelope({ ...base, deviceMemoryGb: 4, cores: 4 }).deviceTier).toBe("MID");
    expect(detectEnvelope({ ...base, deviceMemoryGb: null, cores: null }).deviceTier).toBe("MID");
  });
});

import { describe, expect, it } from "vitest";
import { ffmpegFailure } from "./sounds.ts";

describe("ffmpegFailure", () => {
  it("asks whether ffmpeg is installed when it cannot be started", () => {
    const missing = Object.assign(new Error("spawn ffmpeg ENOENT"), { code: "ENOENT" });
    expect(ffmpegFailure(missing)).toContain("is ffmpeg installed");
  });

  it("says when ffmpeg had to be stopped", () => {
    const stuck = Object.assign(new Error("Command failed"), { killed: true, signal: "SIGTERM" });
    expect(ffmpegFailure(stuck)).toContain("was stopped");
  });

  it("passes any other failure on as it is", () => {
    expect(ffmpegFailure(new Error("Invalid data found when processing input"))).toBe("Invalid data found when processing input");
    expect(ffmpegFailure("odd")).toBe("odd");
  });
});

import { describe, expect, it } from "vitest";
import { parseIconSet } from "./icons.ts";

const ICONS = "icon_set=0,images/icons/icons.png\nicon_set=1024,images/icons/icons_overlay.png\n";
const RESOLUTIONS = "# Screen and icon resolution settings\nvirtual_height=600\nicon_size=64\n";

describe("parseIconSet", () => {
  it("finds the base sheet and the icon size", () => {
    expect(parseIconSet(ICONS, "icons.txt", RESOLUTIONS, "resolutions.txt")).toEqual({ image: "images/icons/icons.png", size: 64 });
  });

  it("ignores overlay sets and unrelated lines", () => {
    const source = "# comment\nother=1\nicon_set=1024,images/icons/overlay.png\nicon_set=0, images/icons/base.png \n";
    expect(parseIconSet(source, "icons.txt", RESOLUTIONS, "resolutions.txt").image).toBe("images/icons/base.png");
  });

  it.each([
    ["no base sheet", "icon_set=1024,images/icons/overlay.png\n", RESOLUTIONS, "icons.txt: no icon_set starts at index 0"],
    ["a set without a path", "icon_set=0\n", RESOLUTIONS, "icons.txt:1: icon_set needs a starting index and an image path"],
    ["a set without an index", "icon_set=first,images/a.png\n", RESOLUTIONS, "icons.txt:1: icon_set needs"],
    ["no icon size", ICONS, "virtual_height=600\n", "resolutions.txt: icon_size is missing"],
    ["an icon size that is not a number", ICONS, "icon_size=big\n", "resolutions.txt:1: icon_size must be"],
    ["an icon size of zero", ICONS, "icon_size=0\n", "resolutions.txt:1: icon_size must be"],
    ["a huge icon size", ICONS, "icon_size=100000\n", "resolutions.txt:1: icon_size must be"],
  ])("rejects %s", (_name, icons, resolutions, message) => {
    expect(() => parseIconSet(icons, "icons.txt", resolutions, "resolutions.txt")).toThrow(message);
  });
});

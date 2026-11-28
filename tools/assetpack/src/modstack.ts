import { readFile, readdir, stat } from "node:fs/promises";
import { isAbsolute, join } from "node:path";

async function exists(path: string): Promise<boolean> {
  try {
    await stat(path);
    return true;
  } catch {
    return false;
  }
}

/**
 * Flare layers "mods" on top of each other: a file in a later mod replaces
 * the file with the same relative path in an earlier one.
 */
export class ModStack {
  private readonly roots: readonly string[];

  constructor(sourceRoot: string, mods: readonly string[]) {
    this.roots = mods.map((mod) => join(sourceRoot, "mods", mod));
  }

  /** Absolute path of the winning copy of a mod-relative file, or null. */
  async resolve(relative: string): Promise<string | null> {
    // Definitions name other files; none of them may point outside the mods.
    if (isAbsolute(relative) || relative.split(/[\\/]/).includes("..")) {
      throw new Error(`path leads outside the mods: ${relative}`);
    }
    for (const root of [...this.roots].reverse()) {
      const candidate = join(root, relative);
      if (await exists(candidate)) return candidate;
    }
    return null;
  }

  /** Reads the winning copy of a file; throws naming the file when absent. */
  async read(relative: string): Promise<string> {
    const path = await this.resolve(relative);
    if (!path) {
      throw new Error(`missing file in every mod: ${relative}`);
    }
    return readFile(path, "utf8");
  }

  /** Base names (without .txt) of the definition files directly in a folder, across all mods. */
  async definitionNames(relativeDir: string): Promise<string[]> {
    const names = new Set<string>();
    for (const root of this.roots) {
      const dir = join(root, relativeDir);
      if (!(await exists(dir))) continue;
      for (const entry of await readdir(dir, { withFileTypes: true })) {
        if (entry.isFile() && entry.name.endsWith(".txt")) names.add(entry.name.slice(0, -".txt".length));
      }
    }
    return [...names].sort();
  }

  /** Base names of the files with an extension directly in a folder, across all mods. */
  async fileNames(relativeDir: string, extension: string): Promise<string[]> {
    const names = new Set<string>();
    for (const root of this.roots) {
      const dir = join(root, relativeDir);
      if (!(await exists(dir))) continue;
      for (const entry of await readdir(dir, { withFileTypes: true })) {
        if (entry.isFile() && entry.name.endsWith(extension)) names.add(entry.name.slice(0, -extension.length));
      }
    }
    return [...names].sort();
  }

  /** Contents of every .txt file under a folder, in every mod, at any depth. */
  async readAll(relativeDir: string): Promise<string[]> {
    const out: string[] = [];
    for (const root of this.roots) {
      const dir = join(root, relativeDir);
      if (!(await exists(dir))) continue;
      for (const entry of await readdir(dir, { withFileTypes: true, recursive: true })) {
        if (entry.isFile() && entry.name.endsWith(".txt")) {
          out.push(await readFile(join(entry.parentPath, entry.name), "utf8"));
        }
      }
    }
    return out;
  }
}

// 构建插件：把 `make maps` 烘焙出的 dist/maps/<id>/map.bake.json 放到页面的 maps/<id>/（开发服务器与正式构建都带），
// 客户端运行时按地图 ID 取。烘焙产物与服务端读的是同一份文件（data/maps/README.md §4）；没烘焙时什么也不放，世界页会报加载失败。
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import type { Plugin } from "vite";

const BAKE_FILE = "map.bake.json";
const URL_PREFIX = "/maps/";

function bakedIds(dir: string): string[] {
  if (!existsSync(dir)) return [];
  return readdirSync(dir).filter((id) => existsSync(join(dir, id, BAKE_FILE)));
}

export function bakedMaps(root: string): Plugin {
  const dir = resolve(root, "../dist/maps");
  return {
    name: "shj-baked-maps",
    configureServer(server) {
      server.middlewares.use(URL_PREFIX, (req, res, next) => {
        const id = (req.url ?? "").split("?")[0]?.split("/").filter(Boolean)[0] ?? "";
        const file = join(dir, id, BAKE_FILE);
        if (!/^[a-z0-9_]+$/u.test(id) || !existsSync(file)) return next();
        res.setHeader("content-type", "application/json");
        res.end(readFileSync(file));
        return undefined;
      });
    },
    generateBundle() {
      for (const id of bakedIds(dir)) {
        this.emitFile({ type: "asset", fileName: `maps/${id}/${BAKE_FILE}`, source: readFileSync(join(dir, id, BAKE_FILE)) });
      }
    },
  };
}

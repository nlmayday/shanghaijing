// 本机试验场入口（RangeEntry）导入它：只登记入口自己的两条文案，不把样张文案整表带上。
import { registerCopy } from "./index";
import { zhCNGallery } from "./locales/zh-CN-gallery";

registerCopy({
  "loc.ui.range.enter": zhCNGallery["loc.ui.range.enter"],
  "loc.ui.range.unavailable": zhCNGallery["loc.ui.range.unavailable"],
});

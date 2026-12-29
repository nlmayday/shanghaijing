// 试验场实例的地图 ID 带 #rN 后缀（test_range#r3、按 w01 复制的 w01#r1，总指挥 2026-12-29）：与原图共用烘焙文件和地图名。
const INSTANCE_SUFFIX = /#r\d+$/u;

/** 去掉试验场实例后缀，得到原图的地图 ID；没有后缀的原样返回。 */
export const baseMapId = (mapId: string): string => mapId.replace(INSTANCE_SUFFIX, "");

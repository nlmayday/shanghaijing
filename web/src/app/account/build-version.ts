// 登录页右下角显示的版本串：正式构建只显示版本号（package.json 的 version，构建时注入）；
// 开发构建再带资源包构建标识的前 7 位，方便对应是哪一次构建。
const SHORT_HASH_LENGTH = 7;

export function displayVersion(version: string, build: string, devPages: boolean): string {
  if (!devPages || build === "" || build === "dev") return version;
  return `${version}+${build.slice(0, SHORT_HASH_LENGTH)}`;
}

/** 当前构建的显示版本串。 */
export function currentDisplayVersion(build: string): string {
  return displayVersion(__SHJ_VERSION__, build, __SHJ_DEV_PAGES__);
}

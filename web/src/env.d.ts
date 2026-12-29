/// <reference types="vite/client" />

/** 构建时常量：开发页（样张页等）是否打包。见 vite.config.ts。 */
declare const __SHJ_DEV_PAGES__: boolean;
declare const __SHJ_RANGE__: boolean;

/** 构建时常量：客户端版本号（package.json 的 version）。见 vite.config.ts。 */
declare const __SHJ_VERSION__: string;

/** 构建时常量：资源包构建标识，没有时为 null。见 vite.config.ts。 */
declare const __SHJ_ASSET_BUILD__: string | null;

interface ImportMetaEnv {
  /** 账号接口地址；不设置则与页面同源。 */
  readonly VITE_SHJ_API_BASE?: string;
}

// 页头的审计信息：配置哈希、公式版本、种子，以及“复制输入与输出”。
import type { JsonObject } from "@bufbuild/protobuf";
import { useState, type ReactNode } from "react";
import { copyToClipboard } from "../api/clipboard";
import { copyText } from "../api/format";
import { TEXT } from "../i18n/zh";

const HASH_PREFIX = 12;

export interface MetaBarProps {
  readonly request?: JsonObject;
  readonly response?: JsonObject;
  readonly writeClipboard?: (text: string) => Promise<boolean | void>;
}

export function MetaBar({ request, response, writeClipboard }: MetaBarProps): ReactNode {
  const [copied, setCopied] = useState<"no" | "yes" | "failed">("no");
  const meta = response?.meta && typeof response.meta === "object" && !Array.isArray(response.meta) ? (response.meta as JsonObject) : undefined;
  const hash = typeof meta?.configHash === "string" ? meta.configHash : "";
  const copy = async (): Promise<void> => {
    if (!request || !response) return;
    const write = writeClipboard ?? copyToClipboard;
    const ok = await write(copyText(request, response));
    setCopied(ok === false ? "failed" : "yes");
  };
  return (
    <div className="meta-bar" data-testid="meta-bar">
      <span>
        {TEXT.configVersion} <code>{String(meta?.configVersion ?? "—")}</code>
      </span>
      <span title={hash}>
        {TEXT.configHash} <code data-testid="config-hash">{hash ? hash.slice(0, HASH_PREFIX) : "—"}</code>
      </span>
      <span>
        {TEXT.formulaVersion} <code>{String(meta?.formulaVersion ?? "—")}</code>
      </span>
      <span>
        {TEXT.seed} <code data-testid="seed">{String(meta?.seed ?? "—")}</code>
      </span>
      <button type="button" className="btn" disabled={!request || !response} onClick={() => void copy()}>
        {copied === "yes" ? TEXT.copied : copied === "failed" ? TEXT.copyFailed : TEXT.copy}
      </button>
    </div>
  );
}

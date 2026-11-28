import { createContext, useContext } from "react";
import { createRequestIdGenerator, type RequestIdGenerator } from "../net/request-id";

// 发起服务端请求的控件从这里取请求 ID 生成器；测试注入确定性实现。
const RequestIdContext = createContext<RequestIdGenerator | null>(null);
let fallback: RequestIdGenerator | null = null;

export const RequestIdProvider = RequestIdContext.Provider;

export function useRequestIdGenerator(): RequestIdGenerator {
  const injected = useContext(RequestIdContext);
  if (injected) return injected;
  fallback ??= createRequestIdGenerator();
  return fallback;
}

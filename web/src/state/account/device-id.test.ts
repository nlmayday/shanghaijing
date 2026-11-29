import { describe, expect, it } from "vitest";
import { createDeviceId, DEVICE_ID_KEY, type DeviceIdStorage } from "./device-id";

function memoryStorage(initial: Record<string, string> = {}): DeviceIdStorage & { data: Map<string, string> } {
  const data = new Map(Object.entries(initial));
  return {
    data,
    getItem: (k) => data.get(k) ?? null,
    setItem: (k, v) => void data.set(k, v),
  };
}

const counter = (): (() => string) => {
  let n = 0;
  return () => `uuid-${(n += 1)}`;
};

describe("设备 ID", () => {
  it("键名固定为 shj.device_id", () => {
    expect(DEVICE_ID_KEY).toBe("shj.device_id");
  });

  it("首次生成并写入存储，之后复用同一个", () => {
    const storage = memoryStorage();
    const id = createDeviceId({ storage: () => storage, randomUUID: counter() });
    const first = id();
    expect(first).toBe("uuid-1");
    expect(storage.data.get("shj.device_id")).toBe("uuid-1");
    expect(id()).toBe("uuid-1");
  });

  it("重新启动后读到已存的 ID，不再生成", () => {
    const storage = memoryStorage({ "shj.device_id": "kept-id" });
    const id = createDeviceId({ storage: () => storage, randomUUID: counter() });
    expect(id()).toBe("kept-id");
  });

  it("读写都抛错时退回会话内存 ID：不抛错，同一会话内保持不变", () => {
    const broken: DeviceIdStorage = {
      getItem: () => {
        throw new Error("denied");
      },
      setItem: () => {
        throw new Error("denied");
      },
    };
    const id = createDeviceId({ storage: () => broken, randomUUID: counter() });
    expect(id()).toBe("uuid-1");
    expect(id()).toBe("uuid-1");
  });

  it("只有写入抛错时同样退回内存 ID", () => {
    const readOnly: DeviceIdStorage = { getItem: () => null, setItem: () => { throw new Error("quota"); } };
    const id = createDeviceId({ storage: () => readOnly, randomUUID: counter() });
    expect(id()).toBe("uuid-1");
    expect(id()).toBe("uuid-1");
  });

  it("取存储本身抛错或为 null 时也不报错", () => {
    const thrower = createDeviceId({
      storage: () => {
        throw new Error("SecurityError");
      },
      randomUUID: counter(),
    });
    expect(thrower()).toBe("uuid-1");
    const none = createDeviceId({ storage: () => null, randomUUID: counter() });
    expect(none()).toBe("uuid-1");
  });

  it("存储里是空串视为没有", () => {
    const storage = memoryStorage({ "shj.device_id": "" });
    const id = createDeviceId({ storage: () => storage, randomUUID: counter() });
    expect(id()).toBe("uuid-1");
  });
});

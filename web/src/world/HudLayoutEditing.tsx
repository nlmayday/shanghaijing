// 游戏页的 HUD 布局编辑层（UI-SET-002）：跟着布局状态，编辑中盖上编辑层（窗口大小随窗口变化）；单独分包，进编辑才加载。
import { useEffect, useState, useSyncExternalStore, type ReactElement } from "react";
import { HudLayoutEditor } from "../app/panels/hud/HudLayoutEditor";
import type { HudLayoutStore } from "./hud-layout-store";

const viewSize = (): { readonly w: number; readonly h: number } => ({ w: window.innerWidth, h: window.innerHeight });

function useViewSize(): { readonly w: number; readonly h: number } {
  const [size, setSize] = useState(viewSize);
  useEffect(() => {
    const onResize = (): void => setSize(viewSize());
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, []);
  return size;
}

export default function HudLayoutEditing({ store }: { readonly store: HudLayoutStore }): ReactElement | null {
  const state = useSyncExternalStore(store.subscribe, store.get);
  const size = useViewSize();
  if (!state.editing) return null;
  return <HudLayoutEditor edits={state.saved} viewW={size.w} viewH={size.h} onPreview={store.preview} onSave={store.save} onCancel={store.cancel} />;
}

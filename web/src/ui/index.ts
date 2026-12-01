// 通用控件（AGENTS.md §7）：界面只用这一套，新控件先加到样张页。
export { Button, type ButtonProps } from "./Button";
export { ConnectionIndicator } from "./ConnectionIndicator";
export { ConfirmDialog, type ConfirmDialogProps } from "./ConfirmDialog";
export { Icon } from "./Icon";
export { ItemSlot, type ItemSlotProps, type SlotItem } from "./ItemSlot";
export { Panel, type PanelProps } from "./Panel";
export { ProgressBar, type ProgressBarProps } from "./ProgressBar";
export { RequestIdProvider, useRequestIdGenerator } from "./request-context";
export { StateView } from "./StateView";
export { Tabs, type TabDef, type TabsProps } from "./Tabs";
export { TextField, type TextFieldProps } from "./TextField";
export { Toast, ToastRegion, type ToastKind, type ToastProps } from "./Toast";
export type { QualityId, ViewKind, ViewState } from "./types";
export { ArtImage } from "./ArtImage";
export { Frame } from "./Frame";
export { Tooltip, placeTooltip } from "./Tooltip";
export { clampWindow, Window, WindowStack, type WindowProps } from "./Window";

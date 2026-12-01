// 资产状态层（P2-C01）对外接口。只随世界分包与资产面板懒加载，不进首屏。
export { assetCommandSpec, type AssetCommandBody, type AssetCommandSpec, type CommandContext } from "./command";
export { buttonStateOf, commandControl, dialogStateOf, type ButtonStateProps, type CommandControl, type DialogStateProps } from "./control";
export { useAssetCommand, useAssetSnapshot, type AssetCommandHandle } from "./react";
export { createAssetSession, type AssetNet, type AssetSession, type AssetSessionDeps } from "./session";
export { isActive, targetBusy, type AssetSnapshot, type CommandEntry, type CommandPhase, type SubmitOutcome } from "./table";
export { containerEntries, containerOf, EMPTY_ASSETS, isLoaded, walletOf, type AssetState, type ContainerEntry } from "./view";

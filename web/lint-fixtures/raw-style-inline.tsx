// 夹具：内联样式里写裸色值和裸像素值，检查必须拒绝。
export function Box(): JSX.Element {
  return <div style={{ color: "#ff0000", width: 12, padding: "4px 8px", opacity: 0.5 }} />;
}

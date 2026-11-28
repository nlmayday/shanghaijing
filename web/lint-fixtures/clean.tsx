// 夹具：符合规则的组件，检查不得告警。
interface CleanProps {
  readonly label: string;
}

export function Clean({ label }: CleanProps): JSX.Element {
  return <div className="clean" style={{ opacity: 0.5, zIndex: 2 }}>{label}</div>;
}

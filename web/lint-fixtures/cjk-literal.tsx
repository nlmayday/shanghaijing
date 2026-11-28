// 夹具：组件里写中文字面量，检查必须拒绝（注释里的中文不算）。
export function Greeting(): JSX.Element {
  const title = "欢迎";
  return <div title={title}>进入游戏</div>;
}

// 复制到剪贴板。开发机 ops-web 是内网 http，不是安全上下文，浏览器没有 navigator.clipboard：
// 这时退回隐藏文本框加 execCommand("copy")。两条路都失败返回 false，不抛错。
export async function copyToClipboard(text: string): Promise<boolean> {
  const clip = (navigator as { clipboard?: { writeText?: (t: string) => Promise<void> } }).clipboard;
  if (typeof clip?.writeText === "function") {
    try {
      await clip.writeText(text);
      return true;
    } catch {
      // 权限被拒等：落到下面的退路。
    }
  }
  const area = document.createElement("textarea");
  area.value = text;
  area.setAttribute("readonly", "");
  area.className = "visually-hidden";
  document.body.appendChild(area);
  area.focus();
  area.select();
  try {
    return document.execCommand("copy");
  } catch {
    return false;
  } finally {
    area.remove();
  }
}

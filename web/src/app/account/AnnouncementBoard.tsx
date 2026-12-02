import { Button } from "../../ui/Button";
import { ta } from "../../i18n/account";
import { useState, type ReactElement } from "react";
import { t } from "../../i18n";
import { sortAnnouncements, type AnnouncementListView } from "./login-data";
import "./login-panels.css";

interface AnnouncementBoardProps {
  readonly view: AnnouncementListView;
  readonly onRetry: () => void;
}

/** 矮窗口下公告收成的条数。 */
const COMPACT_COUNT = 2;

const pad = (n: number): string => String(n).padStart(2, "0");

function formatDate(ms: number): string {
  const d = new Date(ms);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

function body(view: AnnouncementListView, openId: string | null, setOpenId: (id: string | null) => void, onRetry: () => void): ReactElement {
  if (view.view === "loading") {
    return (
      <p className="notice-note" role="status">
        {ta("loc.ui.login.notice_loading")}
      </p>
    );
  }
  if (view.view === "error") {
    return (
      <div className="notice-note notice-note--error" role="alert">
        <span>{ta("loc.ui.login.notice_error")}</span>
        <Button state="idle" variant="secondary" label={t("loc.ui.common.retry")} onPress={() => onRetry()} />
      </div>
    );
  }
  const items = sortAnnouncements(view.items);
  if (items.length === 0) return <p className="notice-note">{ta("loc.ui.login.notice_empty")}</p>;
  const shown = openId;
  return (
    <ul className="notice-list">
      {items.map((n) => (
        <li key={n.id} className="notice-item" data-open={n.id === shown}>
          <button type="button" className="notice-item__head" aria-expanded={n.id === shown} onClick={() => setOpenId(n.id === shown ? "" : n.id)}>
            {n.priority > 0 ? <span className="server-tag">{ta("loc.ui.login.notice_pinned")}</span> : null}
            <span className="notice-item__title">{n.title}</span>
            <time className="notice-item__time">{formatDate(n.publishedAtMs)}</time>
          </button>
          {n.id === shown ? <p className="notice-item__body">{n.body}</p> : null}
        </li>
      ))}
    </ul>
  );
}

// 公告栏：标题行可展开正文，默认都收起；加载、空、错误各有提示。
// 窗口矮时（样式里按视口高度判断）只露前两条，多于两条时“更多”展开全部；窗口够高时“更多”不显示。
export function AnnouncementBoard({ view, onRetry }: AnnouncementBoardProps): ReactElement {
  const [openId, setOpenId] = useState<string | null>(null);
  const [expanded, setExpanded] = useState(false);
  const many = view.view === "ready" && view.items.length > COMPACT_COUNT;
  return (
    <aside className="notice-board" aria-label={ta("loc.ui.login.notice_title")} data-expanded={expanded}>
      <h2 className="notice-board__title">{ta("loc.ui.login.notice_title")}</h2>
      {body(view, openId, setOpenId, onRetry)}
      {many ? (
        <button type="button" className="notice-board__more" aria-expanded={expanded} onClick={() => setExpanded((v) => !v)}>
          {expanded ? ta("loc.ui.login.notice_less") : ta("loc.ui.login.notice_more")}
        </button>
      ) : null}
    </aside>
  );
}

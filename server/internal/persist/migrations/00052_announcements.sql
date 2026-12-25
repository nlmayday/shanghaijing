-- GM 发布的登录页公告（P2-B18；README §8.18；08_operations/02 §11）。配置公告（liveops/announcement）不在这里。
-- 标题与正文为原文（纯文本，非空）；生效与过期是绝对时刻，过期须晚于生效，expires_at 为空表示不过期。
-- 修改时 version 上升；撤回只写 withdrawn_at，撤回后不能再改、不能取消撤回；不许删除（不删除已发送历史）。
-- 违反守卫一律 restrict_violation。
CREATE TABLE announcements (
    announcement_id bigint      PRIMARY KEY,
    title           text        NOT NULL CHECK (title <> ''),
    body            text        NOT NULL CHECK (body <> ''),
    priority        integer     NOT NULL CHECK (priority >= 0),
    starts_at       timestamptz NOT NULL,
    expires_at      timestamptz,
    version         bigint      NOT NULL CHECK (version >= 1),
    withdrawn_at    timestamptz,
    created_by      text        NOT NULL CHECK (created_by <> ''),
    updated_by      text        NOT NULL CHECK (updated_by <> ''),
    created_at      timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL,
    CONSTRAINT announcements_window_ck CHECK (expires_at IS NULL OR expires_at > starts_at)
);

CREATE FUNCTION shj_announcements_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'announcement % cannot be deleted', OLD.announcement_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF NEW.announcement_id IS DISTINCT FROM OLD.announcement_id OR NEW.created_by IS DISTINCT FROM OLD.created_by
        OR NEW.created_at IS DISTINCT FROM OLD.created_at THEN
        RAISE EXCEPTION 'announcement % identity changed', OLD.announcement_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF OLD.withdrawn_at IS NOT NULL THEN
        RAISE EXCEPTION 'announcement % is withdrawn', OLD.announcement_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF NEW.version <= OLD.version THEN
        RAISE EXCEPTION 'announcement % version must rise', OLD.announcement_id USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER announcements_guard BEFORE UPDATE OR DELETE ON announcements
    FOR EACH ROW EXECUTE FUNCTION shj_announcements_guard();

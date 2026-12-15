-- 任务目标进度与进度事件（P2-B13；README §8.10.13；02_requirements/14 §5；05_technology/02 §10）。
-- quest_objective_progress：一个实例的每个目标一行，接取时按当时的配置建好并固化（目标类型、目标筛选 spec、
-- 需求数量 target、显示顺序 sort_order、文案键 desc_key），配置热更后进行中的任务目标数量不变。
-- quest_progress_events：每次计数一行，主键 (root_event_id, objective_id, quest_instance_id)——同一根事件对同一
-- 目标最多计一次（14 §5）；只追加。进度只由服务端领域事件推进，不读客户端自报进度。
-- 对话选择目标记下选中的选项（choice_option_id）；未提交的选择不落库，断线恢复到未选择。
-- 与草案的差别：quest_objective_progress 加 event_type、spec、sort_order、desc_key、choice_option_id、updated_at，
-- progress 不超过 target；quest_progress_events 加 progress_before、progress_after（审计），并以
-- (quest_instance_id, objective_id) 外键引用目标行。
CREATE TABLE quest_objective_progress (
    quest_instance_id bigint      NOT NULL REFERENCES quest_instances (quest_instance_id) ON DELETE RESTRICT,
    objective_id      text        NOT NULL CHECK (objective_id <> ''),
    event_type        text        NOT NULL CHECK (event_type IN ('KILL', 'INTERACT', 'COLLECT', 'VISIT', 'ESCORT',
        'DEFEND', 'CRAFT', 'TRADE', 'CHOICE', 'MECHANIC')),
    spec              jsonb       NOT NULL CHECK (jsonb_typeof(spec) = 'object'),
    sort_order        smallint    NOT NULL CHECK (sort_order >= 1),
    desc_key          text        NOT NULL CHECK (desc_key <> ''),
    progress          bigint      NOT NULL DEFAULT 0 CHECK (progress >= 0),
    target            bigint      NOT NULL CHECK (target > 0),
    choice_option_id  text        NULL CHECK (choice_option_id <> ''),
    version           bigint      NOT NULL DEFAULT 0 CHECK (version >= 0),
    updated_at        timestamptz NOT NULL,
    PRIMARY KEY (quest_instance_id, objective_id),
    CHECK (progress <= target),
    CHECK (choice_option_id IS NULL OR event_type = 'CHOICE')
);

CREATE TABLE quest_progress_events (
    root_event_id     text        NOT NULL CHECK (root_event_id <> ''),
    objective_id      text        NOT NULL,
    quest_instance_id bigint      NOT NULL,
    delta             bigint      NOT NULL CHECK (delta > 0),
    progress_before   bigint      NOT NULL CHECK (progress_before >= 0),
    progress_after    bigint      NOT NULL,
    request_id        text        NOT NULL CHECK (request_id <> '' AND length(request_id) <= 128),
    created_at        timestamptz NOT NULL,
    PRIMARY KEY (root_event_id, objective_id, quest_instance_id),
    FOREIGN KEY (quest_instance_id, objective_id) REFERENCES quest_objective_progress (quest_instance_id, objective_id)
        ON DELETE RESTRICT,
    CHECK (progress_after = progress_before + delta)
);
CREATE INDEX quest_progress_events_instance_idx ON quest_progress_events (quest_instance_id, objective_id);

CREATE TRIGGER quest_progress_events_append_only BEFORE UPDATE OR DELETE ON quest_progress_events
    FOR EACH ROW EXECUTE FUNCTION shj_reject_change();

-- 目标行不删除；固化列不改，进度不回退。
CREATE FUNCTION shj_quest_objective_progress_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'quest objective %/% cannot be deleted', OLD.quest_instance_id, OLD.objective_id
            USING ERRCODE = 'restrict_violation';
    END IF;
    IF (NEW.quest_instance_id, NEW.objective_id, NEW.event_type, NEW.spec, NEW.sort_order, NEW.desc_key, NEW.target)
        IS DISTINCT FROM
       (OLD.quest_instance_id, OLD.objective_id, OLD.event_type, OLD.spec, OLD.sort_order, OLD.desc_key, OLD.target)
       OR NEW.progress < OLD.progress THEN
        RAISE EXCEPTION 'quest objective %/% frozen columns changed', OLD.quest_instance_id, OLD.objective_id
            USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER quest_objective_progress_guard BEFORE UPDATE OR DELETE ON quest_objective_progress
    FOR EACH ROW EXECUTE FUNCTION shj_quest_objective_progress_guard();

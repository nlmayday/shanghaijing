-- 界碑激活（P2-A15 他方请求；README §8.10.11、§8.14；02_requirements/24§6.1：第一次徒步到达营地激活界碑）。
-- 一个角色一个界碑一行，主键 (character_id, landmark_id) 即“只激活一次”；
-- (character_id, request_id) 唯一，同一请求只对应一个界碑。
-- 界碑激活不由别的事件引起，root_event_id 写本次激活的 request_id。只追加。
CREATE TABLE landmark_discoveries (
    character_id  bigint      NOT NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    landmark_id   text        NOT NULL CHECK (landmark_id <> ''),
    map_id        text        NOT NULL CHECK (map_id <> ''),
    discovered_at timestamptz NOT NULL,
    request_id    text        NOT NULL CHECK (request_id <> '' AND length(request_id) <= 128),
    root_event_id text        NOT NULL CHECK (root_event_id <> ''),
    PRIMARY KEY (character_id, landmark_id),
    CONSTRAINT landmark_discoveries_request_uq UNIQUE (character_id, request_id)
);

CREATE TRIGGER landmark_discoveries_append_only BEFORE UPDATE OR DELETE ON landmark_discoveries
    FOR EACH ROW EXECUTE FUNCTION shj_reject_change();

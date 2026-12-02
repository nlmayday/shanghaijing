-- 装备生成输入（P2-B01；README §8.10.1；02_requirements/07 §15.1；docs/architecture/combat-and-items.md 规则 I1）。
-- 一行对应 items 中一行 kind = 'EQUIPMENT'：组合外键 (item_id, kind) 让堆叠批次挂不上装备行。
-- 只存生成输入，不存算好的属性；强化、重铸、税权引用列本阶段不用也全量建。整数一律 bigint/smallint，
-- 资质倍率为百万分比，词条值为整数。位置与所有者只在 items（current_owner 不重复存）。
ALTER TABLE items ADD CONSTRAINT items_id_kind_uq UNIQUE (item_id, kind);

CREATE TABLE equipment_instances (
    item_id                 bigint   PRIMARY KEY,
    kind                    text     NOT NULL DEFAULT 'EQUIPMENT' CHECK (kind = 'EQUIPMENT'),
    item_level              smallint NOT NULL CHECK (item_level >= 0),
    node                    smallint NOT NULL CHECK (node >= 0),
    slot_id                 text     NOT NULL CHECK (slot_id <> ''),
    quality_id              text     NOT NULL CHECK (quality_id <> ''),
    aptitude_band_id        text     NOT NULL CHECK (aptitude_band_id <> ''),
    aptitude_micro          bigint   NOT NULL CHECK (aptitude_micro > 0),
    affixes                 jsonb    NOT NULL CHECK (jsonb_typeof(affixes) = 'array'),
    base_share              bigint   NOT NULL,
    set_id                  text     NULL,
    unique_id               text     NULL,
    enhance_level           smallint NOT NULL DEFAULT 0 CHECK (enhance_level >= 0),
    enhance_batches         jsonb    NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(enhance_batches) = 'array'),
    enhance_surplus         bigint   NOT NULL DEFAULT 0 CHECK (enhance_surplus >= 0),
    reforge_slot            smallint NULL CHECK (reforge_slot >= 0),
    reforge_count           smallint NOT NULL DEFAULT 0 CHECK (reforge_count >= 0),
    reforge_pending         jsonb    NULL,
    progression_entitlement boolean  NOT NULL DEFAULT false,
    original_owner_id       bigint   NULL CHECK (original_owner_id > 0),
    lineage                 jsonb    NULL CHECK (lineage IS NULL OR jsonb_typeof(lineage) = 'array'),
    vein_tax_right_ref      bigint   NULL CHECK (vein_tax_right_ref > 0),
    rule_version            text     NOT NULL CHECK (rule_version <> ''),
    seed_branch             text     NOT NULL CHECK (seed_branch <> ''),
    FOREIGN KEY (item_id, kind) REFERENCES items (item_id, kind) ON DELETE RESTRICT
);

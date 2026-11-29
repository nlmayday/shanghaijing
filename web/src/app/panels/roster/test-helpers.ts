import { create } from "@bufbuild/protobuf";
import { t } from "../../../i18n";
import { CharacterSummarySchema, type CharacterSummary } from "../../../gen/shj/v1/account_pb";

interface CharacterOver {
  readonly id: string;
  readonly name: string;
  readonly classId: string;
  readonly node: number;
  readonly map: string;
  readonly login: number;
  readonly online: boolean;
}

export function character(over: Partial<CharacterOver> = {}): CharacterSummary {
  return create(CharacterSummarySchema, {
    characterId: over.id ?? "c1",
    name: over.name ?? t("loc.ui.gallery.sample.role_a"),
    classId: over.classId ?? "qmj",
    realmNode: over.node ?? 1,
    lastMapId: over.map ?? "w01",
    lastLoginUnixMs: BigInt(over.login ?? 0),
    online: over.online ?? false,
  });
}

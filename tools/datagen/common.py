"""YAML emit helpers for the formal data/config (P0-D08 to D10).

Output goes to <repo>/data/config; set SHJ_CONFIG_DIR to write elsewhere.
Generators read design numbers from the spec files under SHJ_DESIGN_DIR
(default <repo>/design) only when they need to cross-check; values live in the
generator tables with their source section next to them.
"""
import os
import yaml

REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
ROOT = os.environ.get("SHJ_CONFIG_DIR", os.path.join(REPO, "data", "config"))
DESIGN = os.environ.get("SHJ_DESIGN_DIR", os.path.join(REPO, "design"))

META = {
    "schema_version": 1,
    "content_version": 1,
    "status": "active",
    "owner_role": "system_design",
    "effective_at": "2026-11-28T00:00:00Z",
    "expires_at": None,
    "environment_scope": ["dev", "test", "staging", "production"],
    "server_scope": ["all"],
    "tags": [],
    "change_id": "CHG-P0-D10",
}


class Dumper(yaml.SafeDumper):
    def ignore_aliases(self, data):
        return True


def _str(dumper, data):
    return dumper.represent_scalar("tag:yaml.org,2002:str", data)


Dumper.add_representer(str, _str)


def dump(doc):
    return yaml.dump(doc, Dumper=Dumper, sort_keys=False, allow_unicode=True, width=200,
                     default_flow_style=None)


def write(path, doc, comment=None):
    full = os.path.join(ROOT, path)
    os.makedirs(os.path.dirname(full), exist_ok=True)
    text = dump(doc)
    if comment:
        text = "".join("# " + line + "\n" for line in comment.splitlines()) + text
    with open(full, "w", encoding="utf-8") as f:
        f.write(text)


def table(path, name, sources, rows, change, comment=None, meta=None):
    """path is the file path relative to data/config without .yaml."""
    defaults = dict(META)
    defaults["change_id"] = change
    if meta:
        defaults.update(meta)
    doc = {"table": name, "sources": sources, "defaults": defaults, "rows": rows}
    write(f"{path}.yaml", doc, comment)


def params(domain, set_id, sources, items, change, comment=None):
    meta = dict(META)
    meta["id"] = set_id.lower()
    meta["change_id"] = change
    meta["display_name_key"] = "loc.param." + set_id.lower().replace("-", "_") + ".name"
    p = {}
    for k, (typ, val) in items.items():
        p[k] = {"type": typ, "value": val}
    doc = {"param_set": set_id, "sources": sources, "meta": meta, "params": p}
    write(f"{domain}/params/{set_id}.yaml", doc, comment)

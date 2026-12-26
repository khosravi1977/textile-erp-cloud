"""Validate the generated operational knowledge graph and its source manifest."""

from __future__ import annotations

import csv
import hashlib
import json
from collections import Counter
from pathlib import Path

REPO = Path(__file__).resolve().parents[3]
DOCS = REPO / "docs/operational-supervisor"
GRAPH_PATH = DOCS / "OPERATIONAL-KNOWLEDGE-GRAPH.json"
MANIFEST_PATH = DOCS / "SOURCE-REVIEW-MANIFEST.csv"
SCHEMA_PATH = DOCS / "OPERATIONAL-KNOWLEDGE-GRAPH.schema.json"


def fail(message: str) -> None:
    raise SystemExit("VALIDATION FAILED: " + message)


graph = json.loads(GRAPH_PATH.read_text(encoding="utf-8"))
if graph.get("graph_version") != "0.19.0":
    fail("unexpected graph_version")
if graph.get("language") != "fa":
    fail("language must be fa")
if not graph.get("baseline", {}).get("commit"):
    fail("baseline commit missing")
if "no automatic write" not in graph.get("authority", {}).get("write_policy", ""):
    fail("write boundary is missing")

nodes = graph["nodes"]
edges = graph["edges"]
ids = [n["id"] for n in nodes]
if len(ids) != len(set(ids)):
    fail("duplicate node ids")
node_ids = set(ids)
if len(edges) == 0:
    fail("no edges")
edge_keys = set()
node_type = {n["id"]: n["type"] for n in nodes}
node_attrs = {n["id"]: n.get("attrs", {}) for n in nodes}
edge_type_defs = set(graph["edge_types"])
for edge in edges:
    if edge.get("from") not in node_ids or edge.get("to") not in node_ids:
        fail("dangling edge")
    if edge.get("type") not in edge_type_defs:
        fail("edge type missing from legend: " + str(edge.get("type")))
    key = (edge["from"], edge["type"], edge["to"])
    if key in edge_keys:
        fail("duplicate edge key")
    edge_keys.add(key)


def by_type(kind: str) -> list[dict]:
    return [n for n in nodes if n["type"] == kind]


expected_types = {
    "Module": 1, "Domain": 9, "Page": 24, "Workflow": 27, "Step": 67, "State": 25,
    "Route": 68, "Permission": 26, "Table": 64, "Rule": 71,
    "Evaluator": 17, "ReasonCode": 80, "Gap": 5, "Risk": 8,
}
actual_types = Counter(node_type.values())
for kind, expected in expected_types.items():
    if actual_types.get(kind, 0) != expected:
        fail(f"{kind}: got {actual_types.get(kind, 0)}, expected {expected}")
if actual_types.get("Function", 0) < 200:
    fail("function layer unexpectedly small")
if graph["counts"]["nodes"] != len(nodes) or graph["counts"]["edges"] != len(edges):
    fail("counts do not match arrays")
if graph["counts"]["workflows_core"] != 18 or graph["counts"]["workflows_total"] != 27:
    fail("workflow core count wrong")
if graph["counts"]["tables_server"] != 50 or graph["counts"]["tables_browser_sqlite"] != 14:
    fail("table count wrong")
if graph["counts"]["rule_catalog"] != 70 or graph["counts"]["implemented_rule_ids"] != 36:
    fail("rule count wrong")
if graph["counts"]["gaps"] != 5 or graph["counts"]["risks"] != 8:
    fail("gap/risk count wrong")

# The page/menu set must be exact and all menu pages must be explained.
menu_pages = {n["attrs"]["tab"] for n in by_type("Page") if n["attrs"].get("menu_tab")}
expected_menu = {
    "dashboard", "advisor", "initial", "nakh-vor", "chelle", "gere", "nakh-salon",
    "formulas", "offline-salon", "salon", "consumption", "yarn-out",
    "empty-beam-out", "out-invoice", "expenses", "reports", "v-kh-moto",
    "database", "machinery-services", "spare-parts", "users",
}
if menu_pages != expected_menu:
    fail("menu page set differs")
for tab in expected_menu:
    pid = "page:" + tab
    if not any(e["from"] == "evaluator:page-guide" and e["type"] == "explains_page" and e["to"] == pid for e in edges):
        fail("page guide does not explain " + tab)
    if not any(e["from"] == pid and e["type"] == "uses_route" for e in edges):
        fail("page has no API route: " + tab)

# Every route has a permission and every rule candidate has a domain mapping.
for route in by_type("Route"):
    rid = route["id"]
    if not any(e["from"] == rid and e["type"] == "requires_permission" for e in edges):
        fail("route without permission: " + rid)
for rule in by_type("Rule"):
    rid = rule["id"]
    if not any(e["from"] == rid and e["type"] == "applies_to_domain" for e in edges):
        fail("rule without domain: " + rid)
if not any(e["to"] == "evaluator:salon-state" and e["type"] == "active_in_pilot" for e in edges):
    fail("no implemented rule linked to salon evaluator")
if len([e for e in edges if e["type"] == "active_in_pilot"]) != 70:
    fail("implemented rule layer incomplete")
for surface, page, evaluator_id in (
    ("chelle", "chelle", "evaluator:coach-chel"),
    ("gere", "gere", "evaluator:coach-gere"),
    ("nakh-salon", "nakh-salon", "evaluator:coach-weft"),
    ("salon", "salon", "evaluator:salon-state"),
    ("waste", "consumption", "evaluator:coach-waste"),
    ("formulas", "formulas", "evaluator:coach-formula"),
    ("out-invoice", "out-invoice", "evaluator:coach-outbound"),
    ("nakh-vor", "nakh-vor", "evaluator:coach-yarn-in"),
    ("yarn-out", "yarn-out", "evaluator:coach-yarn-out"),
    ("empty-beam-out", "empty-beam-out", "evaluator:coach-empty-beam"),
    ("expenses", "expenses", "evaluator:coach-expense"),
    ("spare-parts", "spare-parts", "evaluator:coach-spare-part"),
    ("machinery-services", "machinery-services", "evaluator:coach-machinery-service"),
    ("v-kh-moto", "v-kh-moto", "evaluator:coach-misc-movement"),
    ("users", "users", "evaluator:coach-user"),
    ("initial", "initial", "evaluator:coach-initial"),
):
    if not any(e["from"] == "page:" + page and e["type"] == "offered_by" and e["to"] == evaluator_id for e in edges):
        fail("live evaluator is not offered on " + surface)
    if not any(e["from"] == evaluator_id and e["type"] == "evaluates_workflow" for e in edges):
        fail("live evaluator has no workflow: " + evaluator_id)

# Every graph workflow has at least one implementation/read/write/next edge,
# and every next edge points at a known workflow.
for workflow in by_type("Workflow"):
    wid = workflow["id"]
    if not any(e["from"] == wid and e["type"] in {"implemented_in", "reads_table", "writes_table", "next"} for e in edges):
        fail("workflow has no evidence edge: " + wid)
for edge in edges:
    if edge["type"] == "next" and node_type.get(edge["to"]) != "Workflow":
        fail("next target is not a workflow")

# JSON Schema is loaded and checked for basic draft metadata.
schema = json.loads(SCHEMA_PATH.read_text(encoding="utf-8"))
if "json-schema.org/draft/2020-12/schema" not in schema.get("$schema", ""):
    fail("schema draft missing")
for key in ("nodes", "edges", "baseline", "authority"):
    if key not in schema.get("properties", {}):
        fail("schema missing " + key)

# Coverage manifest: every recorded file is present, hashed, and line-counted.
with MANIFEST_PATH.open(encoding="utf-8", newline="") as stream:
    rows = list(csv.DictReader(stream))
if len(rows) != 129:
    fail(f"manifest rows={len(rows)}, expected 129")
source_groups = Counter(row["group"] for row in rows)
if source_groups["server_production_go"] != 50:
    fail("server production file count wrong")
if source_groups["web_react_source"] != 18:
    fail("web source file count wrong")
if sum(int(row["lines"]) for row in rows) != 42514:
    fail("manifest line total wrong")
for row in rows:
    path = REPO / row["path"]
    if not path.is_file():
        fail("manifest path missing: " + row["path"])
    # Compare normalized LF bytes so CRLF checkouts match Linux CI artifacts.
    data = path.read_bytes().replace(b"\r\n", b"\n").replace(b"\r", b"\n")
    if hashlib.sha256(data).hexdigest() != row["sha256"]:
        fail("manifest hash mismatch: " + row["path"])
    if len(data.decode("utf-8-sig", errors="replace").splitlines()) != int(row["lines"]):
        fail("manifest line mismatch: " + row["path"])

print(json.dumps({
    "ok": True,
    "nodes": len(nodes),
    "edges": len(edges),
    "types": dict(sorted(actual_types.items())),
    "manifest_rows": len(rows),
    "manifest_lines": sum(int(row["lines"]) for row in rows),
}, ensure_ascii=False, indent=2))

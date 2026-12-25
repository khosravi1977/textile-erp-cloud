"""Validate the finance 360 knowledge graph and its source manifest."""

from __future__ import annotations

import csv
import hashlib
import json
from collections import Counter
from pathlib import Path

REPO = Path(__file__).resolve().parents[3]
DOCS = REPO / "docs/finance-supervisor"


def fail(message: str) -> None:
    raise SystemExit("VALIDATION FAILED: " + message)


graph = json.loads((DOCS / "FINANCE-KNOWLEDGE-GRAPH.json").read_text(encoding="utf-8"))
nodes, edges = graph["nodes"], graph["edges"]
ids = {n["id"] for n in nodes}
if len(ids) != len(nodes):
    fail("duplicate node id")
by_type = Counter(n["type"] for n in nodes)
for kind, count in {"Module": 1, "Domain": 11, "Page": 21, "Route": 81, "Table": 56,
                    "Workflow": 28, "Rule": 45, "State": 10, "Gap": 10, "Risk": 23}.items():
    if by_type[kind] != count:
        fail(f"{kind}: {by_type[kind]} != {count}")
if len(edges) != 672 or graph["counts"]["nodes"] != len(nodes) or graph["counts"]["edges"] != len(edges):
    fail("counts mismatch")
if graph["baseline"]["commit"] != "824ec8af6cfb5251d71e51f73a002777ff1d65e2":
    fail("unexpected baseline")
if "no automatic write" not in graph["authority"]["write_policy"]:
    fail("write boundary missing")
edge_types = set(graph["edge_types"])
seen = set()
for e in edges:
    if e["from"] not in ids or e["to"] not in ids:
        fail("dangling edge: " + repr(e))
    if e["type"] not in edge_types:
        fail("unknown edge type: " + e["type"])
    key = (e["from"], e["type"], e["to"])
    if key in seen:
        fail("duplicate edge: " + repr(key))
    seen.add(key)
if graph["counts"]["routes"] != 81 or graph["counts"]["pages"] != 21:
    fail("graph count fields wrong")
if graph["counts"]["workflows"] != 28 or graph["counts"]["rules"] != 45:
    fail("workflow/rule counts wrong")
if graph["counts"]["tables_migration"] != 52 or graph["counts"]["tables_boundary"] != 4:
    fail("table counts wrong")
page_ids = {n["attrs"].get("page_id") for n in nodes if n["type"] == "Page"}
if len(page_ids) != 21 or None in page_ids:
    fail("page ids incomplete")
for pid in page_ids:
    if not any(e["from"] == "page:" + pid and e["type"] == "supports_workflow" for e in edges):
        fail("page without workflow: " + pid)
for wf in [n for n in nodes if n["type"] == "Workflow"]:
    if not any(e["from"] == wf["id"] and e["type"] in {"uses_route", "touches_table", "guarded_by", "next"} for e in edges):
        fail("workflow without evidence: " + wf["id"])
if not any(e["from"] == "workflow:workspace-autosave" and e["to"] == "route:/api/workspace" for e in edges):
    fail("workspace autosave route missing")
if not any(e["from"] == "risk:R-FIN-GET-WRITES" and e["type"] == "affects_workflow" for e in edges):
    fail("side-effect risk link missing")

manifest = list(csv.DictReader((DOCS / "SOURCE-REVIEW-MANIFEST.csv").open(encoding="utf-8", newline="")))
if len(manifest) != 172:
    fail("manifest count: " + str(len(manifest)))
if sum(int(r["lines"]) for r in manifest) != 30252:
    fail("manifest line total")
for row in manifest:
    body = (REPO / row["path"]).read_bytes()
    if hashlib.sha256(body).hexdigest() != row["sha256"]:
        fail("hash mismatch: " + row["path"])
    if len(body.decode("utf-8-sig", errors="replace").splitlines()) != int(row["lines"]):
        fail("line mismatch: " + row["path"])
print(json.dumps({"ok": True, "nodes": len(nodes), "edges": len(edges),
                  "types": dict(sorted(by_type.items())), "manifest": len(manifest)}, ensure_ascii=False, indent=2))

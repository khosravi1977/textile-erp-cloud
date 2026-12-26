"""Build the operational 360 knowledge graph from the audited source baseline.

The graph is deliberately evidence-oriented: routes, tables, pages, workflows,
permissions, rules, gaps and risks are nodes; their relationships are typed
edges.  Run from any directory:

    python docs/operational-supervisor/graph/build_knowledge_graph.py

The generated JSON is reviewed like source and is not loaded by the running
application.  It is a design artifact, not an authorization to write data.
"""

from __future__ import annotations

import hashlib
import json
import re
from pathlib import Path

REPO = Path(__file__).resolve().parents[3]
SERVER = REPO / "operational_cycle_go/cmd/server"
WEB = REPO / "operational_cycle_go/web/src"
OFFLINE = REPO / "operational_cycle_go/offline_salon_web/src"
DOCS = REPO / "docs/operational-supervisor"
GRAPH = DOCS / "OPERATIONAL-KNOWLEDGE-GRAPH.json"
BASELINE = "bfbce3cc343a0b45a2c0fe036733d7d0de592679"
GRAPH_VERSION = "0.21.0"
GENERATED_AT = "2026-12-26T22:48:37Z"


def rel(path: Path) -> str:
    return path.relative_to(REPO).as_posix()


def line_of(text: str, offset: int) -> int:
    return text.count("\n", 0, offset) + 1


def read(path: Path) -> str:
    return path.read_text(encoding="utf-8-sig")


# ---------------------------------------------------------------------------
# Knowledge graph helpers
# ---------------------------------------------------------------------------

nodes: dict[str, dict] = {}
edges: list[dict] = []
edge_keys: set[tuple[str, str, str]] = set()


def node(node_id: str, ntype: str, label: str, **attrs) -> None:
    if node_id in nodes:
        raise ValueError(f"duplicate node id: {node_id}")
    nodes[node_id] = {"id": node_id, "type": ntype, "label_fa": label, "attrs": attrs}


def edge(source: str, kind: str, target: str, evidence: str = "", certainty: str = "HIGH") -> None:
    key = (source, kind, target)
    if key in edge_keys:
        return
    edge_keys.add(key)
    row = {"from": source, "type": kind, "to": target, "certainty": certainty}
    if evidence:
        row["evidence"] = evidence
    edges.append(row)


def func_locations() -> dict[str, str]:
    """Top-level production functions, used as source references in edges."""
    locations: dict[str, str] = {}
    for path in sorted(SERVER.glob("*.go")):
        if path.name.endswith("_test.go"):
            continue
        for line_no, line in enumerate(read(path).splitlines(), 1):
            match = re.match(r"func \(a \*app\) ([A-Za-z0-9_]+)\(", line)
            if match:
                locations[match.group(1)] = f"{rel(path)}:{line_no}"
    return locations


FUNC_LOC = func_locations()


# ---------------------------------------------------------------------------
# Permission, role and route layer
# ---------------------------------------------------------------------------

DOMAINS = {
    "yarn": "انبار نخ",
    "warp": "چله، نورد و گره",
    "weft": "تخصیص و مرجوعی پود",
    "production": "تولید، ضایعات و فرمول",
    "offline": "سالن آفلاین و همگام‌سازی",
    "outbound": "بارگیری و خروج محصول",
    "finance-boundary": "مرز مالی",
    "reporting": "گزارش و مشاهده",
    "support": "اطلاعات پایه، کاربران و پشتیبان",
}

for domain_id, label in DOMAINS.items():
    node(f"domain:{domain_id}", "Domain", label)

MENU_LABELS = {
    "dashboard": "داشبورد", "advisor": "تحلیل و مشاور هوشمند",
    "initial": "اطلاعات اولیه", "nakh-vor": "ورود نخ", "chelle": "ورود چله",
    "gere": "گره", "nakh-salon": "ورود نخ سالن", "formulas": "فرمول تولید ماشین‌ها",
    "salon": "سالن تولید", "consumption": "مصرف تار و پود و ضایعات",
    "yarn-out": "خروج نخ", "empty-beam-out": "خروج نورد خالی",
    "out-invoice": "فاکتور خروج", "reports": "گزارشات",
    "v-kh-moto": "ورودی/خروجی متفرقه", "database": "مدیریت دیتابیس",
    "machinery-services": "خدمات ماشین‌آلات", "spare-parts": "موجودی انبار قطعات",
    "users": "مدیریت کاربران",
}
PERMISSION_LABELS = {
    "session": "نشست معتبر کاربر", "admin": "نقش admin",
    "public": "ورودی عمومی", "entry": "ورودی ورود/خروج",
    "service-entry": "کنترل در handler سرویس/پورتال",
    "token-employee-menu": "توکن بارگیری + نشست کارمند با منوی out-invoice",
    "static": "فایل ایستای برنامه", "handler-controlled": "کنترل‌شده در خود handler",
}


def parse_routes() -> list[dict]:
    routes: list[dict] = []
    for file_name in ("main.go", "offline_salon_static.go"):
        path = SERVER / file_name
        for line_no, line in enumerate(read(path).splitlines(), 1):
            match = re.search(r'mux\.Handle(?:Func)?\("([^"]+)",\s*(.+)\)\s*$', line)
            if not match:
                continue
            route_path, rhs = match.groups()
            menu = re.search(r'requireMenu\("([^"]+)",\s*a\.(\w+)\)', rhs)
            auth = re.search(r"requireAuth\(a\.(\w+)\)", rhs)
            admin = re.search(r"requireAdmin\(a\.(\w+)\)", rhs)
            handler_match = re.search(r"a\.(\w+)", rhs)
            handler = handler_match.group(1) if handler_match else rhs.strip()
            if menu:
                access, menu_key = "menu", menu.group(1)
                handler = menu.group(2)
            elif auth:
                access, menu_key = "session", None
                handler = auth.group(1)
            elif admin:
                access, menu_key = "admin", None
                handler = admin.group(1)
            elif route_path == "/":
                access, menu_key, handler = "static", None, "staticHandler"
            elif route_path == "/offline-salon/":
                access, menu_key, handler = "static", None, "offlineSalonStaticHandler"
            elif route_path == "/api/health":
                access, menu_key = "public", None
            elif route_path in ("/api/login", "/api/logout"):
                access, menu_key = "entry", None
            elif route_path.startswith("/api/portal/"):
                access, menu_key = "service-entry", None
            elif route_path == "/api/loading/":
                access, menu_key = "token-employee-menu", None
            else:
                access, menu_key = "handler-controlled", None
            routes.append({
                "path": route_path, "handler": handler, "access": access,
                "menu_key": menu_key, "file": rel(path), "line": line_no, "rhs": rhs,
            })
    if len(routes) != 68:
        raise ValueError(f"expected 68 routes, got {len(routes)}")
    return routes


ROUTES = parse_routes()
ROUTE_PATHS = {route["path"] for route in ROUTES}

node("module:operational", "Module", "ماژول عملیاتی سیکل تولید نساجی",
     baseline=BASELINE, graph_version=GRAPH_VERSION,
     read_only_design="این گراف فقط دانش طراحی است؛ هیچ mutation جدیدی ایجاد نمی‌کند.")

for route in ROUTES:
    route_id = "route:" + route["path"]
    node(route_id, "Route", route["path"],
         path=route["path"], handler=route["handler"], access=route["access"],
         menu_key=route["menu_key"], evidence=f"{route['file']}:{route['line']}")
    edge("module:operational", "exposes_route", route_id,
         evidence=f"{route['file']}:{route['line']}")
    permission = f"permission:menu:{route['menu_key']}" if route["access"] == "menu" else f"permission:{route['access']}"
    if permission.startswith("permission:menu:"):
        label = MENU_LABELS.get(route["menu_key"], route["menu_key"])
        if permission not in nodes:
            node(permission, "Permission", f"منوی «{label}»", menu_key=route["menu_key"])
    else:
        if permission not in nodes:
            node(permission, "Permission", PERMISSION_LABELS.get(route["access"], route["access"]))
    edge(route_id, "requires_permission", permission,
         evidence=f"{route['file']}:{route['line']}")
    if route["handler"] in FUNC_LOC:
        edge(route_id, "handled_by", "function:" + route["handler"],
             evidence=FUNC_LOC[route["handler"]])


# A compact Function layer is included for traceable code references.
for name, location in FUNC_LOC.items():
    if name.startswith("Test"):
        continue
    node("function:" + name, "Function", name, evidence=location)


# ---------------------------------------------------------------------------
# Data-store layer: every DDL table in the audited production sources.
# ---------------------------------------------------------------------------


def extract_tables(path: Path, store: str) -> list[dict]:
    text = read(path)
    pattern = re.compile(r"CREATE TABLE IF NOT EXISTS\s+(?:public\.)?([a-z_][a-z0-9_]*)", re.I)
    found = []
    for match in pattern.finditer(text):
        found.append({
            "name": match.group(1), "line": line_of(text, match.start()),
            "file": rel(path), "store": store,
        })
    return found


SERVER_TABLES = extract_tables(SERVER / "main.go", "operational_server")
SERVER_TABLES += extract_tables(SERVER / "offline_salon_schema.go", "operational_server_offline")
LOCAL_TABLES = extract_tables(OFFLINE / "db/schema.js", "browser_sqlite")
if len(SERVER_TABLES) != 50:
    raise ValueError(f"expected 50 server tables, got {len(SERVER_TABLES)}")
if len(LOCAL_TABLES) != 14:
    raise ValueError(f"expected 14 browser tables, got {len(LOCAL_TABLES)}")

TABLE_DOMAIN = {
    "nakh_vor": "yarn", "nakh_khor": "yarn",
    "empty_beam_out": "warp", "chelle": "warp", "gere": "warp",
    "nakh_salon": "weft",
    "salon": "production", "production_waste": "production",
    "machine_consumption": "production", "machine_formul": "production",
    "chelle_formul": "production", "machine_formul_archive": "production",
    "machine_number_normalization_audit": "production",
    "f_khor": "outbound", "loading_sessions": "outbound",
    "loading_session_items": "outbound", "loading_reservations": "outbound",
    "h_rozmare": "finance-boundary", "financial_mismatch_reports": "finance-boundary",
    "salon_code_history": "offline", "salon_code_gap_approvals": "offline",
    "offline_salon_sessions": "offline", "offline_salon_device_queue_reports": "offline",
    "offline_salon_queue_exceptions": "offline", "offline_devices": "offline",
    "offline_code_leases": "offline", "offline_sync_receipts": "offline",
    "offline_weft_reservations": "offline",
}
TENANT_TABLES = {
    "mosh_name", "nakh_name", "kala_name", "chellepich", "kod_navard", "gerezan",
    "nakh_vor", "nakh_khor", "empty_beam_out", "chelle", "gere", "nakh_salon",
    "salon", "machine_consumption", "machine_formul", "chelle_formul",
    "machine_formul_archive", "machine_number_normalization_audit", "f_khor",
    "hazine", "operator_name", "driver_name", "weaver_name", "h_rozmare",
    "service_type", "spare_part", "spare_parts_inventory", "machinery_service",
    "users", "menu_items", "user_menu_access", "loading_sessions",
    "loading_session_items", "loading_reservations", "v_kh_moto", "production_waste",
    "app_settings", "label_header_name",
}
REFERENCE_TABLES = {
    "mosh_name", "nakh_name", "kala_name", "chellepich", "kod_navard", "gerezan",
    "hazine", "operator_name", "driver_name", "weaver_name", "service_type",
    "spare_part", "menu_items", "users", "user_menu_access",
}
for table in SERVER_TABLES:
    name = table["name"]
    node_id = "table:server:" + name
    node(node_id, "Table", name, name=name, store=table["store"],
         evidence=f"{table['file']}:{table['line']}",
         snapshot=(name == "machine_consumption"),
         tenant_scoped=(name in TENANT_TABLES))
    edge("module:operational", "stores_in", node_id)
    domain = TABLE_DOMAIN.get(name, "support")
    if name in {
        "salon_code_history", "salon_code_gap_approvals", "offline_salon_sessions",
        "offline_salon_device_queue_reports", "offline_salon_queue_exceptions",
        "offline_devices", "offline_code_leases", "offline_sync_receipts",
        "offline_weft_reservations",
    }:
        domain = "offline"
    elif name in REFERENCE_TABLES or name in {"app_settings", "label_header_name", "spare_parts_inventory", "machinery_service"}:
        domain = "support"
    edge(node_id, "belongs_to_domain", "domain:" + domain)
for table in LOCAL_TABLES:
    name = table["name"]
    node_id = "table:local:" + name
    node(node_id, "Table", name, name=name, store="browser_sqlite",
         evidence=f"{table['file']}:{table['line']}", snapshot=(name == "rolls"))
    edge("module:operational", "stores_in", node_id)
    edge(node_id, "belongs_to_domain", "domain:offline")


# ---------------------------------------------------------------------------
# Workflow layer: 18 core + 9 supporting workflows.
# ---------------------------------------------------------------------------

WORKFLOWS = [
    dict(id="W-A01", title="ورود نخ به انبار", domain="yarn", pages=["nakh-vor"],
         kind="write", next=["W-A02", "W-D01"], writes=["nakh_vor"],
         reads=["nakh_name", "mosh_name", "nakh_khor", "nakh_salon"],
         handlers=["nakhVor", "nakhVorByID"], summary="ثبت/ویرایش/حذف ورود نخ با کنترل عدم منفی‌شدن موازنه."),
    dict(id="W-A02", title="خروج نخ از انبار", domain="yarn", pages=["yarn-out"],
         kind="write", next=["W-B02"], writes=["nakh_khor"],
         reads=["nakh_vor", "nakh_salon", "nakh_khor", "chelle"],
         handlers=["nakhKhor", "nakhKhorByID"], summary="خروج به چله‌پیچ یا مقصد دیگر؛ کاهش موازنه انبار و کنترل مانده چله‌پیچ."),
    dict(id="W-A03", title="خواندن موازنه نخ انبار", domain="yarn", pages=["yarn-out"],
         kind="read", next=["W-A02", "W-D01"], writes=[],
         reads=["nakh_vor", "nakh_khor", "nakh_salon", "chelle"],
         handlers=["warperYarnBalance"], summary="موجودی و مانده نزد چله‌پیچ از اسناد محاسبه می‌شود؛ سند مستقل موجودی نیست."),
    dict(id="W-B01", title="خروج نورد خالی", domain="warp", pages=["empty-beam-out"],
         kind="write", next=["W-B02"], writes=["empty_beam_out"],
         reads=["empty_beam_out", "chelle", "kod_navard", "chellepich"],
         handlers=["emptyBeamOut", "emptyBeamOutByID"], summary="خروج نورد آماری/فیزیکی است؛ برگشت از وجود چله مشتق می‌شود."),
    dict(id="W-B02", title="ورود چله و برگشت نخ چله‌پیچ", domain="warp", pages=["chelle"],
         kind="write", next=["W-C01"], writes=["chelle"],
         reads=["empty_beam_out", "nakh_khor", "nakh_vor", "kod_navard", "chellepich", "mosh_name", "nakh_name", "salon", "gere", "production_waste", "nakh_salon"],
         handlers=["chelle", "chelleByID", "chelleReturnableBeams"],
         summary="ثبت شناسنامه چله با یک شماره یکتا، خروج باز نورد و نخ ارسالی کافی؛ machin_chelle خالی تا گره."),
    dict(id="W-B03", title="انتخاب چله قابل گره (خواندنی)", domain="warp", pages=["gere"],
         kind="read", next=["W-C01"], writes=[],
         reads=["chelle", "gere"], handlers=["gere"],
         summary="قابل گره = machin_chelle خالی و نبود رکورد gere تاریخی؛ تأیید کیفیت نیست."),
    dict(id="W-C01", title="ثبت/جابه‌جایی/حذف گره", domain="warp", pages=["gere"],
         kind="write", next=["W-D01", "W-E01"], writes=["gere", "chelle", "chelle_formul"],
         reads=["chelle", "gere", "gerezan", "salon", "production_waste", "nakh_salon"],
         handlers=["gere", "gereByID"], summary="اتصال چله به ماشین و فعال‌سازی چله؛ تاریخچه و حالت مشتق."),
    dict(id="W-D01", title="تخصیص پود از انبار به ماشین/چله", domain="weft", pages=["nakh-salon"],
         kind="write", next=["W-E01"], writes=["nakh_salon"],
         reads=["nakh_salon", "chelle", "mosh_name", "nakh_name", "nakh_vor", "nakh_khor", "offline_weft_reservations"],
         handlers=["nakhSalon"], summary="ورود نخ پود مثبت؛ چله باید روی ماشین فعال باشد؛ مالک متفاوت تأیید صریح می‌خواهد."),
    dict(id="W-D02", title="مرجوعی پود از ماشین به انبار", domain="weft", pages=["nakh-salon"],
         kind="write", next=["W-D01"], writes=["nakh_salon"],
         reads=["nakh_salon", "chelle", "offline_weft_reservations"],
         handlers=["nakhSalonByID"], summary="ردیف منفی nakh_salon؛ نمی‌تواند از مانده/قفل آفلاین بیشتر باشد."),
    dict(id="W-D03", title="انتقال پود باقی‌مانده بین چله‌ها", domain="weft", pages=["salon"],
         kind="write", next=["W-E01"], writes=["nakh_salon"],
         reads=["nakh_salon", "offline_weft_reservations", "production_waste", "salon", "chelle"],
         handlers=["podCarryover", "podCarryoverInfo"], summary="انتقال یا مرجوعی پود باقی‌مانده با کنترل رزروها؛ در ابهام 409."),
    dict(id="W-E01", title="ثبت طاقه تولید", domain="production", pages=["salon"],
         kind="write", next=["W-I01", "W-E02"], writes=["salon", "salon_code_history", "chelle_formul", "machine_consumption"],
         reads=["chelle", "chelle_formul", "machine_formul", "nakh_salon", "production_waste", "offline_weft_reservations", "f_khor", "loading_reservations"],
         handlers=["salon", "salonByPath"], summary="کد یکتا، چله واجد شرایط، فرمول معتبر/تأییدشده، موجودی کافی؛ مصرف و snapshot بازسازی می‌شود."),
    dict(id="W-E02", title="ثبت ضایعات واقعی تولید", domain="production", pages=["consumption"],
         kind="write", next=["W-S07"], writes=["production_waste", "machine_consumption"],
         reads=["salon", "nakh_salon", "chelle", "offline_weft_reservations", "production_waste"],
         handlers=["productionWaste", "productionWasteByID"], summary="ضایعات تار/پود/پارچه/کناره/سایر؛ نوع و وزن و علت و مانع رزرو آفلاین."),
    dict(id="W-E03", title="نگهداری فرمول پیش‌فرض و اعمال صریح", domain="production", pages=["formulas"],
         kind="write", next=["W-E01"], writes=["machine_formul", "chelle_formul", "machine_formul_archive", "salon", "machine_consumption"],
         reads=["machine_formul", "chelle", "chelle_formul", "salon", "nakh_salon", "production_waste", "offline_weft_reservations"],
         handlers=["formulas", "formulaByID", "salonFormula"], summary="جمع 100٪؛ snapshot هر ترکیب؛ اعمال دسته‌ای فقط با scope صریح و بررسی قفل آفلاین."),
    dict(id="W-O01", title="دریافت بازه کد و snapshot/رزرو پود آفلاین", domain="offline", pages=["offline-pwa"],
         kind="write", next=["W-O02"], writes=["offline_code_leases", "offline_devices", "offline_weft_reservations"],
         reads=["salon", "chelle", "nakh_salon", "machine_formul", "chelle_formul", "offline_code_leases"],
         handlers=["offlineSalonCodeLease", "offlineSalonBootstrap", "offlineReserveWeftSnapshot"],
         summary="lease کد ماندگار و bootstrap/رزرو پود؛ رزرو مصرف نیست و شمارنده کد پذیرش سند نیست."),
    dict(id="W-O02", title="ثبت آفلاین طاقه و همگام‌سازی Outbox", domain="offline", pages=["offline-pwa"],
         kind="write", next=["W-I01"], writes=["salon", "offline_sync_receipts", "machine_consumption", "offline_code_leases", "offline_weft_reservations", "salon_code_history", "outbox", "rolls"],
         reads=["offline_code_leases", "offline_sync_receipts", "offline_weft_reservations", "chelle", "nakh_salon", "machine_formul", "salon_code_history"],
         handlers=["offlineSalonSync", "applyOfflineProductionRoll"], summary="Outbox محلی pending/sending/synced/rejected؛ پذیرش سرور با receipt اتمیک و idempotent."),
    dict(id="W-O03", title="نشست دستگاه/صف آفلاین و پایان کار", domain="offline", pages=["offline-salon", "salon", "offline-pwa"],
         kind="write", next=[], writes=["offline_salon_sessions", "offline_salon_device_queue_reports", "offline_salon_queue_exceptions"],
         reads=["offline_salon_sessions", "offline_salon_device_queue_reports", "offline_devices"],
         handlers=["offlineSalonPresence", "offlineSalonSessions"], summary="open/paused/closed؛ پایان نشست رزرو پود/کد را آزاد نمی‌کند؛ شیفت رسمی نیست."),
    dict(id="W-I01", title="بارگیری و فاکتور خروج", domain="outbound", pages=["out-invoice", "loading-mobile"],
         kind="write", next=["W-S07"], writes=["loading_sessions", "loading_session_items", "loading_reservations", "f_khor"],
         reads=["salon", "f_khor", "loading_sessions", "loading_session_items", "loading_reservations"],
         handlers=["outInvoice", "outInvoiceByPath", "createLoadingSession", "loadingMobile", "scanLoadingTaghe", "confirmLoadingTaghe", "removeLoadingTaghe"],
         summary="جلسه active→completed/cancelled/expired؛ طاقه هم‌کالا و آزاد؛ خروج محصول موجودی تار/پود/نخ را کم نمی‌کند."),
    dict(id="W-J01", title="همگام‌سازی هزینه عملیاتی با فضای مالی", domain="finance-boundary", pages=["expenses"],
         kind="write", next=["W-S07"], writes=[], reads=["h_rozmare", "financial_mismatch_reports"],
         handlers=["expenses", "expenseByID", "financialAccounts"],
         summary="مرز مالی: h_rozmare در GET فضای مالی به projection/core مالی همگام می‌شود؛ در ماژول عملیاتی خودش نوشتن مالی ندارد."),
    dict(id="W-S01", title="مدیریت اطلاعات اولیه", domain="support", pages=["initial"],
         kind="write", next=["W-S07"], writes=["mosh_name", "nakh_name", "kala_name", "chellepich", "kod_navard", "gerezan", "operator_name", "driver_name", "hazine", "weaver_name", "service_type", "spare_part", "label_header_name", "app_settings"],
         reads=["menu_items"], handlers=["basic", "lookups"],
         summary="افزودن/ویرایش نام/غیرفعال‌سازی؛ rename با مراجع متنی cascade می‌شود؛ حذف نرم است."),
    dict(id="W-S02", title="ثبت گردش متفرقه کالا", domain="support", pages=["v-kh-moto"],
         kind="write", next=["W-S07"], writes=["v_kh_moto"], reads=["v_kh_moto"],
         handlers=["vKhMoto", "vKhMotoByID"], summary="ورود/خروج/انتقال/تعمیرگاه؛ سند مستقل و بدون اثر بر موازنه وزنی نخ/پارچه."),
    dict(id="W-S03", title="ثبت خدمات ماشین‌آلات", domain="support", pages=["machinery-services"],
         kind="write", next=["W-S04"], writes=["machinery_service"],
         reads=["service_type", "spare_parts_inventory", "operator_name", "spare_part"],
         handlers=["machineryServices", "machineryServiceByID"], summary="شرح سرویس، قطعه و تعداد؛ پس از ذخیره فهرست قطعات تازه می‌شود."),
    dict(id="W-S04", title="نگهداری موجودی انبار قطعات", domain="support", pages=["spare-parts"],
         kind="write", next=["W-S03"], writes=["spare_parts_inventory", "spare_part"],
         reads=["spare_parts_inventory", "machinery_service"],
         handlers=["spareParts", "sparePartByID"], summary="مقدار/وضعیت/تأمین‌کننده؛ مصرف از سوابق خدمات خوانده می‌شود."),
    dict(id="W-S05", title="مدیریت کاربران و دسترسی منو", domain="support", pages=["users"],
         kind="write", next=[], writes=["users", "user_menu_access"],
         reads=["users", "menu_items", "user_menu_access"],
         handlers=["users", "userByID", "menus", "saveUserMenuAccess", "userMenus"], summary="نقش/فعال‌بودن/دسترسی منو؛ تغییر دسترسی فوری است و admin محافظت می‌شود."),
    dict(id="W-S06", title="پشتیبان/بازیابی و ورود-خروج اکسل", domain="support", pages=["database"],
         kind="write", next=[], writes=[], reads=[],
         handlers=["databaseTools", "writeJSONBackup", "restoreJSONBackup", "exportXLSX", "importXLSX"],
         summary="ابزار پرخطر مدیریت پایگاه‌داده؛ دامنه فایل/جدول می‌تواند پویا باشد و در گراف به‌صورت صریح باز است."),
    dict(id="W-S07", title="مشاهده گزارش‌ها و تحلیل", domain="reporting", pages=["dashboard", "advisor", "reports", "consumption"],
         kind="read", next=[], writes=[], reads=[],
         handlers=["dashboard", "managementReport", "managementLineage", "consumptionMachines"],
         summary="تولید/موجودی/کیفیت/هشدار؛ گزارش خواندنی است و منبع حقیقت را تغییر نمی‌دهد."),
    dict(id="W-S08", title="ثبت و رسیدگی به مغایرت مالی", domain="finance-boundary", pages=[],
         kind="write", next=[], writes=["financial_mismatch_reports"], reads=["financial_mismatch_reports"],
         handlers=["mismatchReports", "mismatchReportByID", "resolveMismatchReports"],
         summary="اعلان مغایرت مالی/عملیاتی؛ banner سراسری App؛ رفع به معنی اصلاح منبع نیست."),
    dict(id="W-S09", title="بازنشانی چرخه تولید (admin)", domain="support", pages=["initial"],
         kind="admin-write", next=[], writes=[], reads=[],
         handlers=["resetCycle"], summary="عملیات پرخطر admin با تأیید متنی؛ بخشی از جداول را پاک می‌کند و نه همه؛ از مسیر روزمره جداست."),
]

if len(WORKFLOWS) != 27:
    raise ValueError(f"expected 27 workflows, got {len(WORKFLOWS)}")

for workflow in WORKFLOWS:
    wid = workflow["id"]
    workflow_id = "workflow:" + wid
    node(workflow_id, "Workflow", workflow["title"], workflow_id=wid,
         domain=workflow["domain"], kind=workflow["kind"],
         summary_fa=workflow["summary"], business_approval="REVIEW_REQUIRED",
         evidence=f"MASTER-WORKFLOW-MAP.fa.md + current source; {', '.join(FUNC_LOC.get(h, h) for h in workflow['handlers'][:3])}")
    edge("module:operational", "contains_workflow", workflow_id)
    edge(workflow_id, "belongs_to_domain", "domain:" + workflow["domain"])
    for page in workflow["pages"]:
        edge("page:" + page, "supports_workflow", workflow_id)
    for nxt in workflow["next"]:
        edge(workflow_id, "next", "workflow:" + nxt)
    for table in workflow["writes"]:
        table_id = "table:server:" + table
        if table_id not in nodes:
            table_id = "table:local:" + table
        if table_id not in nodes:
            raise ValueError(f"unknown table in {wid}: {table}")
        edge(workflow_id, "writes_table", table_id)
    for table in workflow["reads"]:
        table_id = "table:server:" + table
        if table_id not in nodes:
            table_id = "table:local:" + table
        if table_id not in nodes:
            raise ValueError(f"unknown read table in {wid}: {table}")
        edge(workflow_id, "reads_table", table_id)
    for handler in workflow["handlers"]:
        if "function:" + handler in nodes:
            edge(workflow_id, "implemented_in", "function:" + handler)


# ---------------------------------------------------------------------------
# Pages and their API routing. The 21 sidebar tabs are exact; 3 extra surfaces
# are included because they belong to the same operational journey.
# ---------------------------------------------------------------------------

PAGES = [
    dict(tab="dashboard", title="داشبورد", component="DashboardMother", line=840, kind="read",
         routes=["/api/dashboard"], workflows=["W-S07"],
         purpose="خلاصه تولید، موجودی، وضعیت مصرف و هزینه."),
    dict(tab="advisor", title="تحلیل و مشاور هوشمند", component="OperationalAdvisor", line=3406, kind="read",
         routes=["/api/advisor"], workflows=["W-S07"], purpose="تحلیل و پیشنهاد مبتنی بر داده؛ پیشنهاد نهایی نیست."),
    dict(tab="initial", title="اطلاعات اولیه", component="InitialData", line=966, kind="master-data",
         routes=["/api/basic/", "/api/reset-cycle"], workflows=["W-S01", "W-S09"],
         purpose="نام‌های پایه، مشتری/نخ/کالا/چله‌پیچ/نورد/گره‌زن/اپراتور/هزینه/سرویس/قطعات/لیبل."),
    dict(tab="nakh-vor", title="ورود نخ", component="NakhVor", line=998, kind="write",
         routes=["/api/nakh-vor", "/api/nakh-vor/"], workflows=["W-A01"], purpose="ثبت ورود نخ به انبار."),
    dict(tab="chelle", title="ورود چله", component="Chelle", line=1036, kind="write",
         routes=["/api/chelle", "/api/chelle/", "/api/chelle/returnable-beams"], workflows=["W-B02"],
         purpose="ثبت چله آماده و برگشت نورد/نخ چله‌پیچ."),
    dict(tab="gere", title="گره", component="Gere", line=1077, kind="write",
         routes=["/api/gere", "/api/gere/"], workflows=["W-B03", "W-C01"], purpose="اتصال چله به ماشین."),
    dict(tab="nakh-salon", title="ورود نخ سالن", component="NakhSalon", line=1119, kind="write",
         routes=["/api/nakh-salon", "/api/nakh-salon/"], workflows=["W-D01", "W-D02"],
         purpose="تخصیص/مرجوعی نخ پود به چله فعال."),
    dict(tab="formulas", title="فرمول تولید ماشین‌ها", component="MachineFormulas", line=2654, kind="write",
         routes=["/api/formulas", "/api/formulas/"], workflows=["W-E03"],
         purpose="درصد پیش‌فرض تار/پود و اعمال صریح روی سوابق."),
    dict(tab="offline-salon", title="نصب اپ آفلاین سالن", component="SalonSessions", line=None, kind="coordination",
         routes=["/api/offline-salon/sessions", "/offline-salon/"], workflows=["W-O03"],
         purpose="نصب/بازکردن PWA مستقل و مدیریت نشست‌های دستگاه."),
    dict(tab="salon", title="سالن تولید", component="Salon", line=1260, kind="write",
         routes=["/api/salon", "/api/salon/", "/api/next-salon-id", "/api/label-settings",
                 "/api/offline-salon/coordination", "/api/offline-salon/sessions",
                 "/api/offline-salon/discrepancies", "/api/offline-salon/reconciliation"],
         workflows=["W-D03", "W-E01", "W-O03"], purpose="ثبت/ویرایش طاقه، مصرف و هماهنگ‌کننده آفلاین."),
    dict(tab="consumption", title="مصرف تار و پود و ضایعات", component="ConsumptionPro", line=2526, kind="write",
         routes=["/api/consumption/machines", "/api/production-waste", "/api/production-waste/"],
         workflows=["W-E02", "W-S07"], purpose="مشاهده مصرف و ثبت ضایعات واقعی."),
    dict(tab="yarn-out", title="خروج نخ", component="YarnOut", line=2099, kind="write",
         routes=["/api/nakh-khor", "/api/nakh-khor/", "/api/warper-yarn-balance"], workflows=["W-A02", "W-A03"],
         purpose="خروج نخ به چله‌پیچ/مقصد دیگر و نمایش مانده."),
    dict(tab="empty-beam-out", title="خروج نورد خالی", component="EmptyBeamOut", line=2218, kind="write",
         routes=["/api/empty-beam-out", "/api/empty-beam-out/"], workflows=["W-B01"], purpose="ثبت خروج نورد خالی."),
    dict(tab="out-invoice", title="فاکتور خروج", component="OutInvoicePro", line=2937, kind="write",
         routes=["/api/out-invoice", "/api/out-invoice/", "/api/loading/"], workflows=["W-I01"],
         purpose="جلسه بارگیری، تأیید اسکن و فاکتور خروج."),
    dict(tab="expenses", title="هزینه‌ها", component="Expenses", line=2289, kind="write",
         routes=["/api/expenses", "/api/expenses/", "/api/financial-accounts"], workflows=["W-J01"],
         purpose="ثبت هزینه عملیاتی و حساب پرداخت؛ مرز مالی."),
    dict(tab="reports", title="گزارشات", component="ReportsPro2", line=3346, kind="read",
         routes=["/api/management-report", "/api/management-lineage"], workflows=["W-S07"],
         purpose="گزارش‌های تولید، موجودی، مصرف، ضایعات، خروج و هزینه."),
    dict(tab="v-kh-moto", title="ورودی/خروجی متفرقه", component="MiscMovement", line=2005, kind="write",
         routes=["/api/v-kh-moto", "/api/v-kh-moto/"], workflows=["W-S02"], purpose="گردش متفرقه کالا بدون اثر موازنه وزنی."),
    dict(tab="database", title="مدیریت دیتابیس", component="DatabaseManager", line=3690, kind="admin",
         routes=["/api/database/"], workflows=["W-S06"], purpose="پشتیبان/بازیابی/اکسل؛ پرخطر."),
    dict(tab="machinery-services", title="خدمات ماشین‌آلات", component="MachineryServices", line=3935, kind="write",
         routes=["/api/machinery-services", "/api/machinery-services/", "/api/spare-parts"], workflows=["W-S03"],
         purpose="ثبت سرویس ماشین و قطعه مصرفی."),
    dict(tab="spare-parts", title="موجودی انبار قطعات", component="SparePartsInventory", line=3852, kind="write",
         routes=["/api/spare-parts", "/api/spare-parts/"], workflows=["W-S04"], purpose="موجودی/وضعیت قطعات یدکی."),
    dict(tab="users", title="مدیریت کاربران", component="UsersManager", line=4011, kind="admin",
         routes=["/api/users", "/api/users/", "/api/menus"], workflows=["W-S05"], purpose="کاربر، نقش و دسترسی منو."),
]

if len(PAGES) != 21:
    raise ValueError(f"expected 21 tabs, got {len(PAGES)}")

for page in PAGES:
    pid = "page:" + page["tab"]
    evidence = f"operational_cycle_go/web/src/App.jsx:{page['line']}" if page["line"] else "operational_cycle_go/web/src/SalonSessions.jsx:1"
    node(pid, "Page", page["title"], tab=page["tab"], component=page["component"],
         kind=page["kind"], purpose_fa=page["purpose"], menu_tab=True, evidence=evidence)
    edge("module:operational", "presents", pid, evidence=evidence)
    for route in page["routes"]:
        if route not in ROUTE_PATHS:
            raise ValueError(f"{pid} references unknown route {route}")
        edge(pid, "uses_route", "route:" + route, evidence=evidence)

EXTRA_PAGES = [
    dict(id="login", title="ورود و نشست", component="LoginPage", kind="surface",
         routes=["/api/login", "/api/session"], workflows=[], purpose="ورود محلی/Portal و وضعیت نشست."),
    dict(id="loading-mobile", title="بارگیری موبایل", component="LoadingMobilePage", kind="surface",
         routes=["/api/loading/"], workflows=["W-I01"], purpose="صفحه وب/موبایل تأیید اسکن طاقه برای جلسه بارگیری."),
    dict(id="offline-pwa", title="اپ مستقل آفلاین سالن", component="offline_salon_web", kind="pwa",
         routes=["/api/offline-salon/bootstrap", "/api/offline-salon/code-lease", "/api/offline-salon/sync", "/api/offline-salon/presence"],
         workflows=["W-O01", "W-O02", "W-O03"], purpose="ثبت production_roll آفلاین با SQLite در مرورگر و Outbox."),
]
for page in EXTRA_PAGES:
    pid = "page:" + page["id"]
    node(pid, "Page", page["title"], component=page["component"], kind=page["kind"],
         menu_tab=False, purpose_fa=page["purpose"],
         evidence="operational_cycle_go/web/src/App.jsx; offline_salon_web/src")
    edge("module:operational", "presents", pid)
    for route in page["routes"]:
        if route not in ROUTE_PATHS:
            raise ValueError(f"{pid} references unknown route {route}")
        edge(pid, "uses_route", "route:" + route)
    for workflow in page["workflows"]:
        edge(pid, "supports_workflow", "workflow:" + workflow)


# ---------------------------------------------------------------------------
# Rule catalog + the supervisor pilot that is actually implemented.
# ---------------------------------------------------------------------------

catalog_text = read(DOCS / "JOJO-RULE-CATALOG.fa.md")
catalog_rules: list[dict] = []
for line in catalog_text.splitlines():
    if not re.match(r"\| [A-Z]{1,3}-\d{3} \|", line):
        continue
    cells = [cell.strip() for cell in line.strip().strip("|").split("|")]
    if len(cells) != 6:
        raise ValueError("unexpected catalog rule shape: " + line)
    rid, status, condition, decision, message, evidence = cells
    catalog_rules.append({"id": rid, "status": status, "condition": condition,
                           "decision": decision, "message": message, "evidence": evidence})
if len(catalog_rules) != 70:
    raise ValueError(f"expected 70 catalog rules, got {len(catalog_rules)}")

supervisor_text = read(SERVER / "supervisor.go")
for extra_source in ("supervisor_salon_edit.go", "supervisor_salon_delete.go"):
    extra_path = SERVER / extra_source
    if extra_path.exists():
        supervisor_text += "\n" + read(extra_path)
salon_pairs = re.findall(r'RuleID:\s*"([^"]+)".*?ReasonCode:\s*"([^"]+)"', supervisor_text, re.S)
salon_reasons: dict[str, list[str]] = {}
for rid, reason in salon_pairs:
    salon_reasons.setdefault(rid, [])
    if reason not in salon_reasons[rid]:
        salon_reasons[rid].append(reason)
salon_rule_ids = sorted(salon_reasons)
if len(salon_rule_ids) != 8:
    raise ValueError("unexpected salon pilot rule ids: " + repr(salon_rule_ids))

coach_path = SERVER / "supervisor_coach.go"
coach_text = ""
for source in sorted(SERVER.glob("supervisor*.go")):
    if source.name.endswith("_test.go") or source.name == "supervisor_pages.go":
        continue
    coach_text += read(source) + "\n"
all_pairs = re.findall(r'RuleID:\s*"([^"]+)".*?ReasonCode:\s*"([^"]+)"', supervisor_text + "\n" + coach_text, re.S)
all_reasons: dict[str, list[str]] = {}
for rid, reason in all_pairs:
    all_reasons.setdefault(rid, [])
    if reason not in all_reasons[rid]:
        all_reasons[rid].append(reason)

ACTIVE_BY_EVALUATOR = {
    "evaluator:salon-state": salon_rule_ids,
    "evaluator:coach-chel": ["B-001", "B-002", "B-003", "B-004", "E-002", "G-002"],
    "evaluator:coach-gere": ["B-008", "C-001", "C-002", "E-002", "G-002"],
    "evaluator:coach-weft": ["D-001", "D-002", "D-003", "D-004", "D-008", "E-002", "G-002"],
    "evaluator:coach-waste": ["D-004", "E-002", "E-011", "G-002"],
    "evaluator:coach-formula": ["E-002", "E-003", "E-008", "G-002"],
    "evaluator:coach-outbound": ["E-002", "G-002", "I-001", "I-002", "I-003", "I-004"],
    "evaluator:coach-yarn-in": ["A-001", "A-003", "A-005", "E-002", "G-002"],
    "evaluator:coach-yarn-out": ["A-002", "A-004", "A-005", "E-002", "G-002"],
    "evaluator:coach-empty-beam": ["B-001", "B-006", "B-007", "E-002", "G-002"],
    "evaluator:coach-expense": ["E-002", "F-002", "F-003", "G-002"],
    "evaluator:coach-spare-part": ["E-002", "G-002"],
    "evaluator:coach-machinery-service": ["E-002", "G-002"],
    "evaluator:coach-misc-movement": ["E-002", "G-002"],
    "evaluator:coach-user": ["E-002", "G-002", "PILOT-EDIT-001"],
    "evaluator:coach-initial": ["E-002", "G-002"],
}
active_rule_ids = sorted({rid for ids in ACTIVE_BY_EVALUATOR.values() for rid in ids})

RULE_PREFIX_DOMAIN = {
    "G": "reporting", "A": "yarn", "B": "warp", "C": "warp", "D": "weft",
    "E": "production", "I": "outbound", "O": "offline", "F": "finance-boundary",
}
for rule in catalog_rules:
    rid = rule["id"]
    nid = "rule:" + rid
    node(nid, "Rule", rid, rule_id=rid, status=rule["status"],
         condition_fa=rule["condition"], decision_design=rule["decision"],
         guidance_fa=rule["message"], evidence=rule["evidence"],
         implemented_in_pilot=(rid in active_rule_ids))
    edge("module:operational", "has_rule_candidate", nid)
    prefix = rid.split("-")[0]
    domain = RULE_PREFIX_DOMAIN.get(prefix)
    if domain:
        edge(nid, "applies_to_domain", "domain:" + domain)
# The explicit pilot-only edit guard is not in the Phase 0 catalog.
if "PILOT-EDIT-001" not in {r["id"] for r in catalog_rules}:
    node("rule:PILOT-EDIT-001", "Rule", "PILOT-EDIT-001",
         rule_id="PILOT-EDIT-001", status="IMPLEMENTED_GUIDE_ONLY",
         condition_fa="کاربر در حالت ویرایش طاقه موجود است؛ ارزیابی زنده ویرایش پشتیبانی نمی‌شود.",
         decision_design="UNKNOWN", guidance_fa="برای این حالت ارزیابی زنده ندارم.",
         implemented_in_pilot=True, evidence="operational_cycle_go/cmd/server/supervisor.go")
    edge("module:operational", "has_rule_candidate", "rule:PILOT-EDIT-001")
    edge("rule:PILOT-EDIT-001", "applies_to_domain", "domain:production")

EVALUATOR_SPECS = {
    "evaluator:salon-state": {
        "label": "ارزیاب زنده پایلوت سالن",
        "surface": "salon", "workflow": "W-E01",
        "endpoint": "/api/operational-supervisor/salon-state",
        "mode": "guide", "rule_set_version": "jojo-guide-pilot-0.1.0",
    },
    "evaluator:coach-chel": {
        "label": "مربی زنده چله",
        "surface": "chelle", "workflow": "W-B02",
        "endpoint": "/api/operational-supervisor/evaluate",
        "mode": "coach-readonly", "rule_set_version": "jojo-coach-0.1.0",
    },
    "evaluator:coach-gere": {
        "label": "مربی زنده گره",
        "surface": "gere", "workflow": "W-C01",
        "endpoint": "/api/operational-supervisor/evaluate",
        "mode": "coach-readonly", "rule_set_version": "jojo-coach-0.1.0",
    },
    "evaluator:coach-weft": {
        "label": "مربی زنده نخ سالن",
        "surface": "nakh-salon", "workflow": "W-D01",
        "endpoint": "/api/operational-supervisor/evaluate",
        "mode": "coach-readonly", "rule_set_version": "jojo-coach-0.1.0",
    },
    "evaluator:coach-waste": {
        "label": "مربی زنده ضایعات",
        "surface": "waste", "page": "consumption", "workflow": "W-E02",
        "endpoint": "/api/operational-supervisor/evaluate",
        "mode": "coach-readonly", "rule_set_version": "jojo-coach-0.1.0",
    },
    "evaluator:coach-formula": {
        "label": "مربی زنده فرمول",
        "surface": "formulas", "workflow": "W-E03",
        "endpoint": "/api/operational-supervisor/evaluate",
        "mode": "coach-readonly", "rule_set_version": "jojo-coach-0.1.0",
    },
    "evaluator:coach-outbound": {
        "label": "مربی زنده فاکتور خروج",
        "surface": "out-invoice", "workflow": "W-I01",
        "endpoint": "/api/operational-supervisor/evaluate",
        "mode": "coach-readonly", "rule_set_version": "jojo-coach-0.1.0",
    },
    "evaluator:coach-yarn-in": {
        "label": "مربی زنده ورود نخ",
        "surface": "nakh-vor", "workflow": "W-A01",
        "endpoint": "/api/operational-supervisor/evaluate",
        "mode": "coach-readonly", "rule_set_version": "jojo-coach-0.1.0",
    },
    "evaluator:coach-yarn-out": {
        "label": "مربی زنده خروج نخ",
        "surface": "yarn-out", "workflow": "W-A02",
        "endpoint": "/api/operational-supervisor/evaluate",
        "mode": "coach-readonly", "rule_set_version": "jojo-coach-0.1.0",
    },
    "evaluator:coach-empty-beam": {
        "label": "مربی زنده خروج نورد خالی",
        "surface": "empty-beam-out", "workflow": "W-B01",
        "endpoint": "/api/operational-supervisor/evaluate",
        "mode": "coach-readonly", "rule_set_version": "jojo-coach-0.1.0",
    },
    "evaluator:coach-expense": {
        "label": "مربی زنده هزینه عملیاتی",
        "surface": "expenses", "workflow": "W-J01",
        "endpoint": "/api/operational-supervisor/evaluate",
        "mode": "coach-readonly", "rule_set_version": "jojo-coach-0.1.0",
    },
    "evaluator:coach-spare-part": {
        "label": "مربی زنده انبار قطعات",
        "surface": "spare-parts", "workflow": "W-S04",
        "endpoint": "/api/operational-supervisor/evaluate",
        "mode": "coach-readonly", "rule_set_version": "jojo-coach-0.1.0",
    },
    "evaluator:coach-machinery-service": {
        "label": "مربی زنده خدمات ماشین‌آلات",
        "surface": "machinery-services", "workflow": "W-S03",
        "endpoint": "/api/operational-supervisor/evaluate",
        "mode": "coach-readonly", "rule_set_version": "jojo-coach-0.1.0",
    },
    "evaluator:coach-misc-movement": {
        "label": "مربی زنده گردش متفرقه",
        "surface": "v-kh-moto", "workflow": "W-S02",
        "endpoint": "/api/operational-supervisor/evaluate",
        "mode": "coach-readonly", "rule_set_version": "jojo-coach-0.1.0",
    },
    "evaluator:coach-user": {
        "label": "مربی زنده ایجاد کاربر",
        "surface": "users", "workflow": "W-S05",
        "endpoint": "/api/operational-supervisor/evaluate",
        "mode": "coach-readonly", "rule_set_version": "jojo-coach-0.1.0",
    },
    "evaluator:coach-initial": {
        "label": "مربی زنده اطلاعات اولیه",
        "surface": "initial", "workflow": "W-S01",
        "endpoint": "/api/operational-supervisor/evaluate",
        "mode": "coach-readonly", "rule_set_version": "jojo-coach-0.1.0",
    },
}
for evaluator_id, spec in EVALUATOR_SPECS.items():
    page_id = "page:" + spec.get("page", spec["surface"])
    node(evaluator_id, "Evaluator", spec["label"],
         surface=spec["surface"], page_id=page_id, workflow_id=spec["workflow"], endpoint=spec["endpoint"],
         mode=spec["mode"], rule_set_version=spec["rule_set_version"], read_only=True)
    edge(evaluator_id, "uses_route", "route:" + spec["endpoint"])
    edge(evaluator_id, "evaluates_workflow", "workflow:" + spec["workflow"])
    if page_id in nodes:
        edge(page_id, "offered_by", evaluator_id)
    for rid in ACTIVE_BY_EVALUATOR[evaluator_id]:
        edge("rule:" + rid, "active_in_pilot", evaluator_id,
             evidence=FUNC_LOC.get("supervisorSalonState", ""))

node("evaluator:page-guide", "Evaluator", "راهنمای ثابت صفحه‌ها",
     endpoint="/api/operational-supervisor/page-guide", mode="guide",
     rule_set_version="jojo-page-guide-0.1.0", read_only=True)
edge("evaluator:page-guide", "uses_route", "route:/api/operational-supervisor/page-guide")
for pid in ["page:" + p["tab"] for p in PAGES]:
    edge("evaluator:page-guide", "explains_page", pid)

for rid in active_rule_ids:
    if "rule:" + rid in nodes:
        for reason in all_reasons.get(rid, []):
            reason_id = "reason:" + reason
            if reason_id not in nodes:
                node(reason_id, "ReasonCode", reason)
            edge("rule:" + rid, "emits_reason", reason_id)

STEP_DEFS = {
    "W-E01": ("salon", [
        ("chelle_eligible", 1, "چلهٔ فعال یا دو چلهٔ اخیر"),
        ("formula", 2, "فرمول تار و پود"),
        ("warp_stock", 3, "موجودی تار"),
        ("weft_stock", 4, "موجودی پود"),
        ("ready", 5, "آماده برای ثبت نهایی"),
    ]),
    "W-B02": ("chelle", [
        ("draft_fields", 1, "اطلاعات چله کامل"),
        ("open_beam", 2, "خروج باز نورد همان نورد/چله‌پیچ"),
        ("yarn_balance", 3, "نخ ارسالی کافی نزد چله‌پیچ"),
        ("ready", 4, "آماده برای ثبت نهایی"),
    ]),
    "W-C01": ("gere", [
        ("draft_fields", 1, "گره‌زن، چله و شماره ماشین"),
        ("assignment_valid", 2, "چله آزاد و سازگار با ماشین"),
        ("duplicate_warning", 3, "سابقهٔ گره همین چله روی همین ماشین"),
        ("ready", 4, "آماده برای ثبت نهایی"),
    ]),
    "W-D01": ("nakh-salon", [
        ("draft_fields", 1, "اطلاعات نخ سالن کامل"),
        ("chelle_active", 2, "چله فعال روی ماشین"),
        ("owner_acceptance", 3, "تأیید مالک در صورت مغایرت"),
        ("stock", 4, "موجودی یا مانده قابل برگشت کافی"),
        ("ready", 5, "آماده برای ثبت نهایی"),
    ]),
    "W-E02": ("waste", [
        ("draft_fields", 1, "اطلاعات ضایعات کامل"),
        ("machine_chelle", 2, "ماشین و چله با سابقه"),
        ("stock", 3, "مانده کافی و بدون تعارض رزرو"),
        ("ready", 4, "آماده برای ثبت نهایی"),
    ]),
    "W-E03": ("formulas", [
        ("draft_fields", 1, "ماشین و درصدهای تار و پود"),
        ("percent_total", 2, "جمع درصدها ۱۰۰ است"),
        ("scope", 3, "دامنهٔ اعمال روی سوابق"),
        ("ready", 4, "آماده برای ثبت نهایی"),
    ]),
    "W-I01": ("out-invoice", [
        ("draft_fields", 1, "شماره فاکتور، مشتری، کالا و طاقه‌ها"),
        ("taghe_available", 2, "طاقه‌ها موجود و هم‌کالا"),
        ("taghe_free", 3, "طاقه‌ها در فاکتور/رزرو دیگر نیستند"),
        ("loading_session", 4, "جلسهٔ بارگیری فعال"),
        ("ready", 5, "آماده برای ثبت نهایی"),
    ]),
    "W-A01": ("nakh-vor", [
        ("draft_fields", 1, "اطلاعات ورود نخ کامل"),
        ("owner_yarn", 2, "مالک، نوع و هم‌بافت معتبر"),
        ("stock_effect", 3, "اثر روی موازنه"),
        ("ready", 4, "آماده برای ثبت نهایی"),
    ]),
    "W-A02": ("yarn-out", [
        ("draft_fields", 1, "اطلاعات خروج نخ کامل"),
        ("owner_yarn", 2, "مالک، نوع و هم‌بافت معتبر"),
        ("stock", 3, "مانده کافی و بدون تعارض"),
        ("ready", 4, "آماده برای ثبت نهایی"),
    ]),
    "W-B01": ("empty-beam-out", [
        ("draft_fields", 1, "اطلاعات نورد خالی کامل"),
        ("beam_available", 2, "نورد و چله‌پیچ معتبر"),
        ("duplicate_open", 3, "خروج باز تکراری نباشد"),
        ("ready", 4, "آماده برای ثبت نهایی"),
    ]),
    "W-J01": ("expenses", [
        ("draft_fields", 1, "عنوان، ثبت‌کننده و تاریخ هزینه"),
        ("amount_account", 2, "مبلغ و حساب پرداخت معتبر"),
        ("sync_effect", 3, "هشدار همگام‌سازی مالی"),
        ("ready", 4, "آماده برای ثبت نهایی"),
    ]),
    "W-S04": ("spare-parts", [
        ("draft_fields", 1, "نام، شماره و وضعیت قطعه"),
        ("quantity", 2, "موجودی و مقدار معتبر"),
        ("part", 3, "قطعهٔ معتبر"),
        ("ready", 4, "آماده برای ثبت نهایی"),
    ]),
    "W-S03": ("machinery-services", [
        ("draft_fields", 1, "ماشین، تاریخ و نوع سرویس"),
        ("service", 2, "شرح و اپراتور معتبر"),
        ("spare_parts", 3, "قطعه و مقدار مصرفی معتبر"),
        ("ready", 4, "آماده برای ثبت نهایی"),
    ]),
    "W-S02": ("v-kh-moto", [
        ("draft_fields", 1, "نام کالا، تاریخ و نوع گردش"),
        ("movement_type", 2, "نوع عملیات و مبدأ/مقصد"),
        ("status", 3, "وضعیت و اطلاعات بازگشت"),
        ("ready", 4, "آماده برای ثبت نهایی"),
    ]),
    "W-S05": ("users", [
        ("draft_fields", 1, "نام کاربری و نقش"),
        ("role", 2, "نقش کاربر معتبر"),
        ("access", 3, "دسترسی و ایمنی حساب"),
        ("ready", 4, "آماده برای ثبت نهایی"),
    ]),
    "W-S01": ("initial", [
        ("draft_fields", 1, "نوع و نام اطلاعات اولیه"),
        ("kind_valid", 2, "نوع اطلاعات اولیه معتبر"),
        ("name_unique", 3, "نام جدید تکراری نباشد"),
        ("ready", 4, "آماده برای ثبت نهایی"),
    ]),
}
for workflow_id, (step_namespace, defs) in STEP_DEFS.items():
    for key, order, label in defs:
        sid = "step:" + step_namespace + ":" + key
        node(sid, "Step", label, step_key=key, order=order, workflow=workflow_id)
        edge("workflow:" + workflow_id, "has_step", sid)


# ---------------------------------------------------------------------------
# Stored enums/transitions and derived states. A stored enum is not assumed to
# exist for every document: the derived states below are recomputed from facts.
# ---------------------------------------------------------------------------

STORED_STATES = {
    "loading_sessions": ("loading", "W-I01", [
        ("active", "eligible loading session for invoice/scan"),
        ("completed", "invoice finalized with a valid session token"),
        ("cancelled", "cancelled by owner/admin or replaced by a newer session"),
        ("expired", "expires_at passed; cleanup removes reservations"),
    ], [
        ("active", "completed", "finalize invoice with loading token"),
        ("active", "cancelled", "cancel session or create a newer session for the same user"),
        ("active", "expired", "TTL/cleanup"),
    ]),
    "offline_salon_sessions": ("offlineSession", "W-O03", [
        ("open", "heartbeat opened/kept the session"),
        ("paused", "manager pause; no reservation release"),
        ("closed", "close/close_all/close_stale; does not release codes or weft"),
    ], [
        ("open", "paused", "pause / pause_all"),
        ("open", "closed", "heartbeat close / close_all / close_stale"),
        ("paused", "closed", "close_all"),
    ]),
    "offline_code_leases": ("lease", "W-O01", [
        ("active", "lease range may still accept in-range codes"),
        ("exhausted", "range reached; historical codes remain non-reusable"),
        ("revoked", "present in checks and reports; transition path not found"),
    ], [
        ("active", "exhausted", "accepted code reaches/exceeds end_code"),
        ("active", "revoked", "NOT_VERIFIED: no revoke handler found"),
    ]),
    "outbox": ("outbox", "W-O02", [
        ("pending", "local record waiting for upload"),
        ("sending", "claimed by a sync batch"),
        ("synced", "server receipt accepted (only then valid)"),
        ("rejected", "definitive business rejection; stays for review"),
    ], [
        ("pending", "sending", "claimBatch"),
        ("sending", "synced", "receipt synced"),
        ("sending", "rejected", "receipt rejected"),
        ("sending", "pending", "network/5xx/restart; same UUID retried"),
        ("rejected", "pending", "resubmit with a new UUID; code/lease retained"),
    ]),
    "offline_sync_receipts": ("receipt", "W-O02", [
        ("synced", "accepted, server_id written atomically with the document"),
        ("rejected", "definitive rejection with error code/message and payload hash"),
    ], []),
}
TABLE_BY_STATE_GROUP = {
    "loading": "loading_sessions", "offlineSession": "offline_salon_sessions",
    "lease": "offline_code_leases", "outbox": "outbox", "receipt": "offline_sync_receipts",
}
for table, (group, workflow, states, transitions) in STORED_STATES.items():
    table_id = "table:server:" + table if "table:server:" + table in nodes else "table:local:" + table
    for name, meaning in states:
        sid = f"state:stored:{group}:{name}"
        node(sid, "State", name, state_group=group, state_kind="stored",
             meaning_fa=meaning, workflow=workflow, evidence="OPERATIONAL-STATES.fa.md")
        edge(table_id, "has_state", sid)
        edge("workflow:" + workflow, "belongs_to_workflow", sid)
    for src, dst, event in transitions:
        edge(f"state:stored:{group}:{src}", "transitions_to",
             f"state:stored:{group}:{dst}", evidence=event)

DERIVED_STATES = [
    ("warehouse-yarn-balance", "موازنه نخ انبار (محاسباتی)", ["W-A01", "W-A02", "W-A03"],
     ["nakh_vor", "nakh_khor", "nakh_salon"]),
    ("warper-yarn-balance", "مانده نخ نزد چله‌پیچ (محاسباتی)", ["W-A02", "W-B02"],
     ["nakh_khor", "chelle"]),
    ("empty-beam-returned", "نورد برگشته (محاسباتی)", ["W-B01", "W-B02"],
     ["empty_beam_out", "chelle"]),
    ("chelle-eligible-for-gere", "چله قابل گره (محاسباتی)", ["W-B03", "W-C01"],
     ["chelle", "gere"]),
    ("chelle-active-on-machine", "چله فعال روی ماشین (محاسباتی)", ["W-C01", "W-D01", "W-E01"],
     ["chelle", "gere"]),
    ("last-two-chelles-window", "پنجره دو چله اخیر ماشین (محاسباتی)", ["W-E01"],
     ["chelle", "gere", "salon"]),
    ("roll-invoiced-or-reserved", "طاقه در فاکتور یا رزرو بارگیری (محاسباتی)", ["W-E01", "W-I01"],
     ["f_khor", "loading_reservations", "loading_sessions"]),
    ("machine-consumption-snapshot", "snapshot مصرف ماشین (مشتق و قابل بازسازی)", ["W-E01", "W-E02", "W-E03"],
     ["machine_consumption"]),
    ("weft-available-and-locked", "پود آزاد/قفل‌شده آفلاین (محاسباتی)", ["W-D01", "W-D03", "W-E01"],
     ["nakh_salon", "offline_weft_reservations", "salon", "production_waste"]),
]
for key, label, wfs, tables in DERIVED_STATES:
    sid = "state:derived:" + key
    node(sid, "State", label, state_kind="derived", workflow=",".join(wfs),
         evidence="OPERATIONAL-STATES.fa.md / source-derived")
    for wf in wfs:
        edge("workflow:" + wf, "belongs_to_workflow", sid)
    for table in tables:
        table_id = "table:server:" + table if "table:server:" + table in nodes else "table:local:" + table
        if table_id in nodes:
            edge(sid, "derived_from_table", table_id)


# ---------------------------------------------------------------------------
# Known gaps and risks. These are design constraints, not new business rules.
# ---------------------------------------------------------------------------

GAPS = [
    ("N-01", "انتقال نخ بین انبارها سند مستقل ندارد", "yarn"),
    ("N-02", "مرجوعی نخ خام از چله‌پیچ سند مستقل ندارد", "warp"),
    ("N-03", "سند برگشت/reversal رسمی برای اسناد وجود ندارد", "production"),
    ("N-04", "شیفت رسمی و تسویه پایان شیفت وجود ندارد", "offline"),
    ("N-05", "تخصیص پایدار اپراتور/دستگاه و سهم چند هم‌باف مدل ندارد", "production"),
]
for gid, title, domain in GAPS:
    node("gap:" + gid, "Gap", gid, gap_id=gid, summary_fa=title,
         status="NOT_VERIFIED", evidence="PHASE-0-AUDIT-REPORT.fa.md / MASTER-WORKFLOW-MAP.fa.md")
    edge("module:operational", "has_gap", "gap:" + gid)
    edge("gap:" + gid, "affects_domain", "domain:" + domain)

RISKS = [
    ("R-01", "snapshot مصرف ممکن است پس از تغییر نخ سالن/انتقال پود کهنه باشد", "production",
     "machine_consumption در nakhSalon/create/edit/delete و podCarryover بازسازی نمی‌شود؛ تصمیم مانده باید live باشد."),
    ("R-02", "ویرایش/حذف مستقیم سند، reversal و audit تغییرناپذیر ایجاد نمی‌کند", "production",
     "بسیاری از اسناد state ندارند و اصلاح = update/delete فیزیکی است."),
    ("R-03", "خطاهای شبکه در برخی catchها به داده خالی تبدیل می‌شوند", "reporting",
     "نمایش «هیچ داده‌ای نیست» می‌تواند با «نتوانستم بخوانم» اشتباه شود؛ G-002 باید UNKNOWN بدهد."),
    ("R-04", "پایان/توقف نشست آفلاین رزرو پود و کد را آزاد نمی‌کند", "offline",
     "close/pause/close_stale رزرو را دست‌نخورده می‌گذارد؛ رزرو consumption نیست."),
    ("R-05", "اطلاعات اولیه با نام متنی به سوابق وصل است و rename مراجع را تغییر می‌دهد", "support",
     "basic rename cascade روی چند ستون متنی؛ نگاشت ناقص/تاریخی نیازمند تأیید است."),
    ("R-06", "دلایل آزاد، نام ماشین و نقش‌ها/مدل شیفت محدودیت کامل ندارند", "support",
     "ماشین در برخی جدول‌ها متن است و جدول شیفت/تخصیص اپراتور دیده نشد."),
    ("R-07", "ارزیابی زنده شانزده سطح چله/گره/نخ سالن/سالن/ضایعات/فرمول/فاکتور خروج/ورود نخ/خروج نخ/نورد خالی/هزینه/قطعات/خدمات ماشین‌آلات/گردش متفرقه/کاربران/اطلاعات اولیه را پوشش می‌دهد", "reporting",
     "۵ تب خواندنی/مدیریتی دیگر و ویرایش همان سطوح (به‌جز فرمول) زنده نیستند؛ پوشش زنده را کامل‌شده جا نزن."),
    ("R-08", "پرچم/کنترل مالی از عملیات جدا است و حذف هزینه می‌تواند projection مالی را ناهمگام کند", "finance-boundary",
     "W-J01 از GET فضای مالی فعال می‌شود؛ همگام‌سازی core/workspace نیازمند تأیید مالی است."),
]
for rid, title, domain, note in RISKS:
    nid = "risk:" + rid
    node(nid, "Risk", rid, risk_id=rid, summary_fa=title, note_fa=note,
         review="REVIEW_REQUIRED")
    edge("module:operational", "has_risk", nid)
    edge(nid, "affects_domain", "domain:" + domain)

# Link the two most operational risks to the tables/workflows they constrain.
edge("risk:R-01", "affects_workflow", "workflow:W-E01")
edge("risk:R-01", "affects_table", "table:server:machine_consumption")
edge("risk:R-04", "affects_workflow", "workflow:W-O03")
edge("risk:R-04", "affects_table", "table:server:offline_weft_reservations")
edge("risk:R-07", "affects_evaluator", "evaluator:page-guide")


# ---------------------------------------------------------------------------
# Graph-level metadata and validation.
# ---------------------------------------------------------------------------

node_types = {
    "Module": "یک ماژول عملیاتی",
    "Domain": "خانواده کاری/دامنه دانش",
    "Page": "تب منو یا سطح کاربری مرتبط",
    "Workflow": "گردش کاری با آغاز/پایان و اثر داده‌ای",
    "Step": "گام مشاهده‌پذیر گردش‌های چهارگانهٔ چله، گره، نخ سالن و سالن",
    "State": "وضعیت ذخیره‌شده یا مشتق؛ state مشتق با enum ذخیره‌شده اشتباه نمی‌شود",
    "Route": "الگوی route نام‌گذاری‌شده در mux",
    "Function": "تابع سرور دارای ردگیری منبع",
    "Permission": "شرط دسترسی منو/نشست/نقش",
    "Table": "جدول سرور یا SQLite مرورگر",
    "Rule": "قاعده کاتالوگ یا پایلوت؛ بدون تصویب جدید",
    "Evaluator": "ارزیاب فعلی فقط‌خواندنی",
    "ReasonCode": "کد دلیل پایدار یافته",
    "Gap": "قابلیت پشتیبانی‌نشده/نامعلوم",
    "Risk": "ریسک مستند برای طراحی و بازبینی",
}
edge_types = {
    "exposes_route": "ماژول این route را معرفی می‌کند",
    "requires_permission": "route به این مجوز نیاز دارد",
    "handled_by": "route به این تابع می‌رسد",
    "uses_route": "صفحه این route را صدا می‌زند",
    "presents": "ماژول این صفحه/سطح کاربری را ارائه می‌دهد",
    "supports_workflow": "صفحه/سطح این گردش را پشتیبانی می‌کند",
    "contains_workflow": "ماژول این گردش را دارد",
    "belongs_to_domain": "موجودیت به این دامنه تعلق دارد",
    "next": "اثبات/پیشنهاد مسیر بعدی در نقشه فاز صفر؛ تعهد خودکار نیست",
    "writes_table": "این گردش این جدول را تغییر می‌دهد (اثبات کد؛ ممکن است در شرایط خاص باشد)",
    "reads_table": "این گردش این جدول را می‌خواند/برای کنترل استفاده می‌کند",
    "implemented_in": "تابع پیاده‌ساز گردش",
    "has_step": "گردش این گام را دارد",
    "has_state": "جدول این وضعیت را نگه می‌دارد",
    "belongs_to_workflow": "وضعیت/گام مربوط به این گردش است",
    "transitions_to": "انتقال وضعیت با رخداد/شرط ذکرشده",
    "derived_from_table": "وضعیت محاسباتی از این جدول‌ها مشتق می‌شود",
    "has_rule_candidate": "کاتالوگ قاعده نامزد برای ماژول",
    "applies_to_domain": "قاعده/ریسک به این دامنه مربوط است",
    "active_in_pilot": "قاعده در پایلوت سالن فعال/پیاده‌شده است",
    "emits_reason": "کد دلیلی که پیاده‌سازی پایلوت می‌تواند بسازد",
    "evaluates_workflow": "ارزیاب روی این گردش اجرا می‌شود",
    "explains_page": "راهنمای ثابت صفحه را پوشش می‌دهد",
    "offered_by": "صفحه این ارزیاب/مربی را به کاربر ارائه می‌دهد",
    "has_gap": "شکاف تأییدنشده",
    "has_risk": "ریسک مستند",
    "affects_domain": "دامنه اثر",
    "affects_workflow": "گردش اثرپذیر",
    "affects_table": "جدول اثرپذیر",
    "affects_evaluator": "ارزیاب اثرپذیر",
    "stores_in": "ماژول در این محل داده ذخیره می‌کند",
}

# Validate all edges and compute compact rollups.
dangling = [e for e in edges if e["from"] not in nodes or e["to"] not in nodes]
if dangling:
    raise ValueError("dangling edges: " + repr(dangling[:5]))
if len({e["from"] for e in edges} - set(nodes)) or len({e["to"] for e in edges} - set(nodes)):
    raise ValueError("edge endpoints are not nodes")
all_routes = {n["attrs"].get("path") for n in nodes.values() if n["type"] == "Route"}
if all_routes != ROUTE_PATHS:
    raise ValueError("route node mismatch")
if len([n for n in nodes.values() if n["type"] == "Table"]) != 64:
    raise ValueError("table node count mismatch")
if len([n for n in nodes.values() if n["type"] == "Page"]) != 24:
    raise ValueError("page node count mismatch")
if len([n for n in nodes.values() if n["type"] == "Rule"]) != 71:
    raise ValueError("rule node count mismatch")
rule_prefixes = {r["id"][0] for r in catalog_rules}
if rule_prefixes - set(RULE_PREFIX_DOMAIN):
    raise ValueError("uncategorized rule prefix")

counts = {
    "nodes": len(nodes),
    "edges": len(edges),
    "by_type": {},
    "routes": len(ROUTES),
    "operational_menu_tabs": len([p for p in PAGES if p["tab"]]),
    "extra_operational_surfaces": len(EXTRA_PAGES),
    "tables_total": sum(1 for n in nodes.values() if n["type"] == "Table"),
    "tables_server": len(SERVER_TABLES),
    "tables_browser_sqlite": len(LOCAL_TABLES),
    "workflows_total": len(WORKFLOWS),
    "workflows_core": sum(1 for w in WORKFLOWS if w["id"].split("-")[1].startswith(("A", "B", "C", "D", "E", "I", "J", "O")) and w["id"] not in ("W-S01", "W-S02", "W-S03", "W-S04", "W-S05", "W-S06", "W-S07", "W-S08", "W-S09")),
    "rule_catalog": len(catalog_rules),
    "implemented_rule_ids": len(active_rule_ids),
    "gaps": len(GAPS),
    "risks": len(RISKS),
}
for n in nodes.values():
    counts["by_type"][n["type"]] = counts["by_type"].get(n["type"], 0) + 1

graph = {
    "graph_version": GRAPH_VERSION,
    "generated_at": GENERATED_AT,
    "language": "fa",
    "title": "گراف دانش بخش عملیاتی سیکل تولید نساجی — نمای ۳۶۰",
    "baseline": {
        "repository": "khosravi1977/textile-erp-cloud",
        "commit": BASELINE,
        "branch_at_generation": "fix/jojo-draft-navigation-guard",
    },
    "scope": [
        "operational_cycle_go (Go server, React web, offline salon PWA)",
        "portal operational route/auth/PWA boundaries",
        "financial operational-expense/mismatch boundary as recorded in Phase 0",
    ],
    "authority": {
        "truth_source": "source-backed graph + read-only live facts",
        "write_policy": "design_only; no automatic write or new BLOCK",
        "business_approval": "REVIEW_REQUIRED; catalog rules are not approvals",
    },
    "node_types": node_types,
    "edge_types": edge_types,
    "counts": counts,
    "nodes": list(nodes.values()),
    "edges": edges,
    "validation": {
        "dangling_edges": 0,
        "all_routes_indexed": True,
        "all_server_and_local_tables_indexed": True,
        "rule_catalog_parsed": len(catalog_rules),
        "implemented_rule_ids": active_rule_ids,
        "implemented_reason_codes": all_reasons,
    },
    "known_unknowns": ["gap:" + g[0] for g in GAPS],
    "review_required_risks": ["risk:" + r[0] for r in RISKS],
}

GRAPH.write_text(json.dumps(graph, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

# ---------------------------------------------------------------------------
# Reproducible source coverage manifest (hash/lines per reviewed file).
# ---------------------------------------------------------------------------

rows: list[dict] = []
for path in sorted(SERVER.glob("*.go")):
    if path.name.endswith("_test.go"):
        continue
    rows.append({"path": rel(path), "group": "server_production_go", "role": "route/handler/schema"})
for path in sorted((REPO / "operational_cycle_go").glob("cmd/*/*.go")):
    if path.parent.name in ("legacysync", "importdb") and not path.name.endswith("_test.go"):
        rows.append({"path": rel(path), "group": "legacy_import_production_go", "role": "legacy import/sync"})
for path in sorted((REPO / "operational_cycle_go/internal/factorylease").glob("*.go")):
    if not path.name.endswith("_test.go"):
        rows.append({"path": rel(path), "group": "factorylease_production_go", "role": "offline sync lease domain"})
for path in sorted((REPO / "operational_cycle_go/internal/supervisorgraph").glob("*.go")):
    if not path.name.endswith("_test.go"):
        rows.append({"path": rel(path), "group": "supervisor_graph_production_go", "role": "embedded graph loader/index"})
for path in sorted(WEB.glob("*")):
    if path.suffix in (".jsx", ".js", ".css") and path.is_file():
        rows.append({"path": rel(path), "group": "web_react_source", "role": "UI/route caller/client validation"})
for path in sorted(OFFLINE.rglob("*")):
    if path.is_file() and path.suffix in (".js", ".css"):
        rows.append({"path": rel(path), "group": "offline_salon_pwa_source", "role": "local SQLite/sync/UI"})
for path in [WEB.parent / "index.html", REPO / "operational_cycle_go/offline_salon_web/index.html"]:
    if path.exists():
        rows.append({"path": rel(path), "group": "web_entry_html", "role": "PWA/module entry"})
for row in rows:
    # Hash normalized LF bytes so Windows CRLF checkouts and Linux CI agree.
    body = (REPO / row["path"]).read_bytes().replace(b"\r\n", b"\n").replace(b"\r", b"\n")
    row["lines"] = len(body.decode("utf-8-sig", errors="replace").splitlines())
    row["bytes"] = len(body)
    row["sha256"] = hashlib.sha256(body).hexdigest()

manifest = DOCS / "SOURCE-REVIEW-MANIFEST.csv"
manifest.write_text(
    "path,group,role,lines,bytes,sha256\n" +
    "\n".join(
        ",".join([
            row["path"], row["group"], row["role"], str(row["lines"]),
            str(row["bytes"]), row["sha256"],
        ]) for row in rows
    ) + "\n",
    encoding="utf-8",
)

print(json.dumps({
    "graph": rel(GRAPH), "nodes": len(nodes), "edges": len(edges),
    "by_type": counts["by_type"], "source_files": len(rows),
    "source_lines": sum(r["lines"] for r in rows),
}, ensure_ascii=False, indent=2))

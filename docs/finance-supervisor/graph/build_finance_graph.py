"""Build the finance 360 knowledge graph from the audited 824ec8a baseline.

Run: python docs/finance-supervisor/graph/build_finance_graph.py
This is a design artifact. It is not loaded by the finance application and
creates no authority to read/write financial records.
"""

from __future__ import annotations

import csv
import hashlib
import json
import re
from pathlib import Path

REPO = Path(__file__).resolve().parents[3]
FIN = REPO / "financial"
WEB = FIN / "web/src"
ROUTER = FIN / "internal/presentation/router/router.go"
MIGRATIONS = FIN / "internal/infrastructure/persistence/postgres/migrations"
DOCS = REPO / "docs/finance-supervisor"
GRAPH = DOCS / "FINANCE-KNOWLEDGE-GRAPH.json"
BASELINE = "824ec8af6cfb5251d71e51f73a002777ff1d65e2"
GRAPH_VERSION = "0.1.0"
GENERATED_AT = "2026-12-25T22:45:00Z"

nodes: dict[str, dict] = {}
edges: list[dict] = []
edge_keys: set[tuple[str, str, str]] = set()


def node(nid: str, ntype: str, label: str, **attrs) -> None:
    if nid in nodes:
        raise ValueError("duplicate node: " + nid)
    nodes[nid] = {"id": nid, "type": ntype, "label_fa": label, "attrs": attrs}


def edge(src: str, etype: str, dst: str, evidence: str = "", certainty: str = "HIGH") -> None:
    key = (src, etype, dst)
    if key in edge_keys:
        return
    edge_keys.add(key)
    row = {"from": src, "type": etype, "to": dst, "certainty": certainty}
    if evidence:
        row["evidence"] = evidence
    edges.append(row)


DOMAINS = {
    "workspace": "فضای مالی، نسخه‌ها و ذخیره‌سازی",
    "incoming": "ورودی‌ها و خریدها",
    "outgoing": "خروجی‌ها، فروش و خروج نخ",
    "inventory": "موجودی مالی و انبار",
    "costs": "هزینه‌ها",
    "cash": "بانک و صندوق",
    "cheques": "چک‌های دریافتی/پرداختی و دسته‌چک",
    "accounting": "دفتر کل، تراز و دوره‌های مالی",
    "reporting": "گزارش، تحلیل، مالیات و اعتبار",
    "supervisor": "ناظر مالی و گزارش‌های تشخیصی",
    "integration": "مرز عملیات، تلگرام و موبایل",
}
for key, label in DOMAINS.items():
    node("domain:" + key, "Domain", label)

node(
    "module:financial", "Module", "ماژول مالی ERP نساجی",
    baseline=BASELINE, graph_version=GRAPH_VERSION,
    graph_authority="design memory only; no write or policy authority",
)


# ---------------------------------------------------------------------------
# 21 visible finance tabs from App.jsx `pages` (the transformed build is the
# effective behavior; the transform source is part of the evidence manifest).
# ---------------------------------------------------------------------------

app_text = (WEB / "App.jsx").read_text(encoding="utf-8")
pages_block = re.search(r"const pages = \[(.*?)\n\];", app_text, re.S)
if not pages_block:
    raise ValueError("pages array not found")
pages = re.findall(r"\{\s*id:\s*'([^']+)',\s*label:\s*'([^']+)'\s*\}", pages_block.group(1))
if len(pages) != 21:
    raise ValueError("expected 21 finance tabs, got " + str(len(pages)))

PAGE_DOMAIN = {
    "dashboard": "reporting", "financialHealth": "reporting",
    "financialSupervisor": "supervisor", "initialData": "workspace",
    "operational": "integration", "incomingInvoices": "incoming",
    "chelleIncomingInvoices": "incoming", "yarnOutInvoices": "outgoing",
    "invoices": "outgoing", "inventory": "inventory", "costs": "costs",
    "receivableDocs": "cheques", "payableDocs": "cheques",
    "bankCash": "cash", "accounting": "accounting", "reports": "reporting",
    "taxReports": "reporting", "credit": "reporting", "advisor": "reporting",
    "telegramReports": "integration", "mobileApp": "integration",
}
for order, (page_id, label) in enumerate(pages, 1):
    node("page:" + page_id, "Page", label, page_id=page_id, menu_order=order,
         evidence="financial/web/src/App.jsx pages + render blocks 1742-1762 (raw)")
    edge("module:financial", "presents", "page:" + page_id)
    edge("page:" + page_id, "belongs_to_domain", "domain:" + PAGE_DOMAIN[page_id])

PAGE_ROUTES = {
    "dashboard": ["/api/workspace", "/api/workspace/alerts"],
    "financialHealth": ["/api/workspace"],
    "financialSupervisor": ["/api/supervisor/report"],
    "initialData": ["/api/workspace"],
    "operational": ["/api/operational/out-invoices", "/api/operational/expenses", "/api/operational/customers"],
    "incomingInvoices": ["/api/supervisor/preview", "/api/supervisor/commit", "/api/operational/mismatch", "/api/operational/mismatch-reports"],
    "chelleIncomingInvoices": ["/api/supervisor/preview", "/api/supervisor/commit", "/api/operational/mismatch", "/api/operational/mismatch-reports"],
    "yarnOutInvoices": ["/api/workspace", "/api/operational/yarn-outgoing", "/api/operational/mismatch-reports"],
    "invoices": ["/api/workspace", "/api/operational/out-invoices", "/api/operational/mismatch-reports"],
    "inventory": ["/api/workspace", "/api/operational/out-invoices", "/api/operational/yarn-outgoing"],
    "costs": ["/api/workspace", "/api/operational/expenses"],
    "receivableDocs": ["/api/workspace"],
    "payableDocs": ["/api/workspace"],
    "bankCash": ["/api/workspace", "/api/v1/financial/transactions"],
    "accounting": ["/api/accounting/reports", "/api/accounting/periods", "/api/workspace"],
    "reports": ["/api/workspace"],
    "taxReports": ["/api/workspace"],
    "credit": ["/api/workspace"],
    "advisor": ["/api/workspace", "/api/intelligence/ai-advisor"],
    "telegramReports": ["/api/telegram-reports/config", "/api/telegram-reports/recipients", "/api/telegram-reports/pairing", "/api/telegram-reports/test", "/api/telegram-reports/history"],
    "mobileApp": ["/api/mobile/pairing"],
}


# ---------------------------------------------------------------------------
# 81 routes from router.go (including the three constant-backed Hesabyar paths).
# ---------------------------------------------------------------------------

route_text = ROUTER.read_text(encoding="utf-8")
middleware_text = (FIN / "internal/presentation/middleware/hesabyar_lookup.go").read_text(encoding="utf-8")
route_constants = dict(re.findall(r'(Hesabyar\w+Path)\s*=\s*"([^"]+)"', middleware_text))
routes: list[dict] = []
for line_no, line in enumerate(route_text.splitlines(), 1):
    match = re.search(r"mux\.HandleFunc\(([^,]+),\s*h\.(\w+)\)", line)
    if not match:
        continue
    arg = match.group(1).strip()
    path = route_constants.get(arg.split(".")[-1], arg.strip('"'))
    routes.append({"path": path, "handler": match.group(2), "line": line_no})
if not any(route["path"] == "/metrics" for route in routes):
    routes.append({"path": "/metrics", "handler": "MetricsHandler", "line": 19})
if len(routes) != 81:
    raise ValueError("expected 81 finance routes, got " + str(len(routes)))

route_paths = {r["path"] for r in routes}
node("route:public:health", "Route", "/health",
     path="/health", handler="HealthCheck", auth="public", evidence="financial/internal/presentation/router/router.go:18")
for route in routes:
    rid = "route:" + route["path"]
    if route["path"] == "/health":
        continue  # already described above; do not duplicate.
    auth = "AdminAuth"
    if route["path"] in ("/api/auth/login", "/api/mobile/pair", "/metrics", "/"):
        auth = "public-or-middleware-exempt"
    node(rid, "Route", route["path"], path=route["path"], handler=route["handler"],
         auth=auth, evidence=f"financial/internal/presentation/router/router.go:{route['line']}")
    edge("module:financial", "exposes_route", rid)

for tab, paths in PAGE_ROUTES.items():
    for path in paths:
        if "route:" + path not in nodes:
            raise ValueError(f"page {tab} references unknown route {path}")
        edge("page:" + tab, "uses_route", "route:" + path)


# ---------------------------------------------------------------------------
# 52 PostgreSQL migration tables + 4 boundary tables observed across modules.
# ---------------------------------------------------------------------------

tables: dict[str, str] = {}
for migration in sorted(MIGRATIONS.glob("*.up.sql")):
    body = migration.read_text(encoding="utf-8-sig")
    for match in re.finditer(r"CREATE TABLE(?: IF NOT EXISTS)?\s+(?:public\.)?([a-zA-Z_][\w]*)", body, re.I):
        tables.setdefault(match.group(1).lower(), f"{migration.relative_to(REPO).as_posix()}:{body.count(chr(10), 0, match.start()) + 1}")
if len(tables) != 52:
    raise ValueError("expected 52 migration tables, got " + str(len(tables)))
for name, evidence in sorted(tables.items()):
    node("table:" + name, "Table", name, name=name, store="finance_postgres",
         evidence=evidence)
    edge("module:financial", "stores_in", "table:" + name)

BOUNDARY_TABLES = {
    "operational.h_rozmare": "عملیاتی: هزینه‌های h_rozmare",
    "operational.financial_mismatch_reports": "عملیاتی: گزارش‌های مغایرت مالی",
    "platform.operational_tenants": "پلتفرم: نگاشت شرکت به schema عملیاتی",
    "platform.operational_platform_users": "پلتفرم: کاربران پلتفرم/portal",
}
for name, label in BOUNDARY_TABLES.items():
    key = "table:external:" + name.replace(".", ":")
    node(key, "Table", label, name=name, store="boundary_operational_db", evidence="operational bridge / portal mapping")


def table_id(name: str) -> str:
    if name.startswith("operational.") or name.startswith("platform."):
        return "table:external:" + name.replace(".", ":")
    return "table:" + name


# ---------------------------------------------------------------------------
# Workflows distilled from the six-agent audit. Each is a reviewed orientation
# model, not a new automated action.
# ---------------------------------------------------------------------------

WORKFLOWS = [
    dict(id="financial-health-analysis", title="شاخص‌های سلامت مالی محاسباتی", domain="reporting",
         kind="read", pages=["financialHealth"], routes=["/api/workspace", "/api/workspace/summary", "/api/workspace/alerts"],
         tables=["financial_workspace_states"], rules=["financial-health-advisory", "data-coverage-required"],
         next=["financial-supervisor-report"], summary="نقدینگی/سود/چرخه نقد/عمر مطالبات/هزینه از workspace؛ تصمیم‌یار محاسباتی است و داده ناقص ممکن است سالم‌نما باشد."),
    dict(id="operational-data-view", title="نمای خواندنی داده‌های عملیاتی", domain="integration",
         kind="read", pages=["operational"], routes=["/api/operational/customers", "/api/operational/out-invoices", "/api/operational/expenses", "/api/operational/yarn-outgoing", "/api/operational/chelle-incoming", "/api/operational/spare-parts-inventory"],
         tables=["operational.h_rozmare"], rules=["operational-view-readonly"],
         next=["incoming-invoice-review"], summary="۹ زیرتب GET با polling؛ خطای دریافت ممکن است empty نمایش داده شود؛ این صفحه ثبت مالی انجام نمی‌دهد."),
    dict(id="workspace-autosave", title="بارگذاری/ذخیره فضای مالی و revision", domain="workspace",
         kind="write", pages=["dashboard", "initialData", "incomingInvoices", "yarnOutInvoices", "invoices", "costs", "receivableDocs", "payableDocs", "bankCash", "accounting", "reports"],
         routes=["/api/workspace"], tables=["financial_workspace_states", "financial_workspace_history", "journal_vouchers", "journal_voucher_lines"],
         rules=["workspace-writable", "revision-conflict", "workspace-save-permission", "double-entry", "closed-period-no-posting"],
         next=["workspace-ledger-sync", "operational-expense-sync"],
         summary="UI finance را با GET/PUT /workspace می‌خواند/ذخیره می‌کند؛ revision و 409 سه‌طرفه در UI؛ PUT بدون revision گارد ندارد؛ GET تابع sync همگام‌سازی است."),
    dict(id="workspace-ledger-sync", title="استخراج/همگام‌سازی دفتر از workspace", domain="accounting",
         kind="write", pages=["accounting", "bankCash"], routes=["/api/workspace"],
         tables=["financial_workspace_states", "journal_vouchers", "journal_voucher_lines", "ar_ap_balances"],
         rules=["double-entry", "server-derived-ledger", "closed-period-no-posting"],
         next=["accounting-report"], summary="دفتر و حرکت‌های مالی از state مالی مشتق/همگام می‌شوند؛ مسیرهای typed و workspace می‌توانند اثر تکراری یا ناهم‌خوان بسازند."),
    dict(id="opening-balances", title="مانده‌ها و موجودی افتتاحیه", domain="workspace",
         kind="write", pages=["initialData"], routes=["/api/workspace"],
         tables=["financial_workspace_states", "accounts", "fiscal_periods"],
         rules=["workspace-writable", "revision-conflict", "opening-data-reset"],
         next=["workspace-ledger-sync"], summary="ثبت حساب/مانده/موجودی آغازین و ابزار پاک‌سازی؛ undo/بازیابی UI وجود ندارد."),
    dict(id="incoming-invoice-review", title="فاکتور ورود/ورود چله: preview سپس commit", domain="incoming",
         kind="write", pages=["incomingInvoices", "chelleIncomingInvoices"],
         routes=["/api/supervisor/preview", "/api/supervisor/commit"],
         tables=["financial_workspace_states", "financial_supervisor_approvals", "journal_vouchers", "journal_voucher_lines"],
         rules=["preview-approval-binding", "supervisor-complete-fresh", "double-entry", "incoming-payment-sum"],
         next=["workspace-autosave", "financial-supervisor-report"],
         summary="فرم/تسویه → preview فقط‌خواندنی → commit با توکن HMACمتصل به شرکت/کاربر/revision/source؛ تغییر فرم/نسخه توکن را باطل می‌کند."),
    dict(id="yarn-out-invoice", title="تعیین تکلیف خروج نخ: مرجوع/تهاتر/فروش", domain="outgoing",
         kind="write", pages=["yarnOutInvoices"], routes=["/api/workspace", "/api/operational/yarn-outgoing"],
         tables=["financial_workspace_states", "inventory_txns", "inventory_txn_lines"],
         rules=["workspace-writable", "yarn-out-pricing"], next=["workspace-autosave"],
         summary="ثبت مستقیم workspace؛ مرجوعی امانی می‌تواند صفر باشد؛ فروش/تهاتر قیمت و کالای ملکی بهای تمام‌شده می‌خواهد."),
    dict(id="sales-invoice", title="فاکتور فروش/اجرت و تسویه", domain="outgoing",
         kind="write", pages=["invoices"], routes=["/api/workspace", "/api/operational/out-invoices"],
         tables=["financial_workspace_states", "inventory_txns", "inventory_txn_lines"],
         rules=["workspace-writable", "invoice-payment-sum", "invoice-linked-effects"],
         next=["workspace-autosave", "reports"], summary="ثبت مستقیم و پرخطر: فاکتور، مطالبات/چک/گردش نقد و موجودی مالکی وابسته؛ preview سرور ندارد."),
    dict(id="expense-capture", title="ثبت/ویرایش هزینه و گردش بانکی", domain="costs",
         kind="write", pages=["costs"], routes=["/api/workspace", "/api/operational/expenses"],
         tables=["financial_workspace_states", "accounts"], rules=["workspace-writable", "expense-account-required", "server-derived-ledger"],
         next=["workspace-autosave", "bank-cash-movement"], summary="هزینه، حرکت بانکی وابسته و ادغام هزینه‌های عملیاتی؛ حذف همراه حرکت وابسته."),
    dict(id="bank-cash-movement", title="گردش بانک/صندوق و تطبیق", domain="cash",
         kind="write", pages=["bankCash"], routes=["/api/workspace", "/api/v1/financial/transactions"],
         tables=["financial_workspace_states", "bank_transactions", "bank_accounts", "ar_ap_balances"],
         rules=["counterparty-required", "transfer-requires-account", "server-derived-ledger"],
         next=["workspace-autosave", "financial-supervisor-report"], summary="فرم دستی workspace؛ دفتر typed فقط خواندنی از /v1/financial/transactions؛ تطبیق/طرف‌حساب تغییر workspace است."),
    dict(id="receivable-cheque", title="چرخه چک دریافتنی و واگذاری", domain="cheques",
         kind="write", pages=["receivableDocs"], routes=["/api/workspace"],
         tables=["financial_workspace_states"], rules=["cheque-fields", "cheque-assignment-open", "server-derived-ledger"],
         next=["workspace-autosave", "reports"], summary="وصول/مرجوع/برگشت و واگذاری؛ وضعیت‌ها دفتری‌اند، نه تأیید بانکی؛ فقط چک open قابل واگذاری است."),
    dict(id="payable-cheque", title="چرخه چک پرداختی و شناسه صیادی", domain="cheques",
         kind="write", pages=["payableDocs"], routes=["/api/workspace"],
         tables=["financial_workspace_states"], rules=["checkbook-range", "sayad-format", "cheque-assignment-open"],
         next=["workspace-autosave"], summary="دسته‌چک و بازه/بانک، چک با صیاد ۱۶رقمی، وضعیت پرداخت/برگشت؛ اعتبارسنجی فقط داخلی/قالبی است."),
    dict(id="accounting-report", title="خواندن تراز/ژورنال/مانده اشخاص", domain="accounting",
         kind="read", pages=["accounting"], routes=["/api/accounting/reports"],
         tables=["journal_vouchers", "journal_voucher_lines", "ar_ap_balances", "fiscal_periods"],
         rules=["report-is-cumulative", "party-balance-limiting"], next=["fiscal-period"],
         summary="گزارش‌های سرور؛ سقف ژورنال 1000 بدون cursor؛ جمع‌ها ممکن است کل تاریخ/شامل حساب‌های نامناسب باشند."),
    dict(id="fiscal-period", title="باز/بستن دوره مالی", domain="accounting",
         kind="write", pages=["accounting"], routes=["/api/accounting/periods"],
         tables=["fiscal_periods"], rules=["closed-period-no-posting", "period-reopen"],
         next=["accounting-report"], summary="Open/Closed و منع گذار Closed→Open؛ گارد دوره در typed core کامل نیست."),
    dict(id="manual-journal", title="سند دستی دوبل", domain="accounting",
         kind="write", pages=["accounting"], routes=["/api/workspace"],
         tables=["financial_workspace_states", "journal_vouchers", "journal_voucher_lines"],
         rules=["double-entry", "closed-period-no-posting"], next=["workspace-autosave"],
         summary="دو حساب متفاوت، مبلغ>۰، شرح؛ مستقیماً در workspace ذخیره می‌شود؛ preview/approval UI ندارد."),
    dict(id="reports", title="گزارش‌ها، صورت‌حساب و قرار پرداخت", domain="reporting",
         kind="write", pages=["reports"], routes=["/api/workspace"],
         tables=["financial_workspace_states"], rules=["payment-plan-writes"],
         next=["workspace-autosave"], summary="بخش‌های خواندنی + نوشتن فوری paymentPlans با تغییر درصد؛ قسط واقعی/سند نیست."),
    dict(id="tax-report", title="گزارش کنترلی مالیاتی", domain="reporting",
         kind="read", pages=["taxReports"], routes=["/api/workspace"],
         tables=["financial_workspace_states"], rules=["tax-report-not-official"], next=[],
         summary="جمع فروش/خرید/هزینه و مالیات خروجی/ورودی؛ ارسال رسمی مؤدیان را انجام نمی‌دهد."),
    dict(id="credit-scoring", title="اعتبارسنجی داخلی مشتری", domain="reporting",
         kind="read", pages=["credit"], routes=["/api/workspace"],
         tables=["financial_workspace_states"], rules=["credit-score-heuristic"], next=["reports"],
         summary="امتیاز heuristic داخلی از مطالبات و چک/موجودی؛ نه رتبه بیرونی/تأیید اعتباری."),
    dict(id="advisor-analysis", title="تحلیل محلی و تحلیل هوشمند اختیاری", domain="reporting",
         kind="read", pages=["advisor"], routes=["/api/workspace", "/api/intelligence/ai-advisor"],
         tables=["financial_workspace_states", "ai_analysis_usage"], rules=["advisor-advisory-only", "ai-usage-audit"],
         next=["financial-supervisor-report"], summary="شاخص/پیش‌بینی محلی؛ ارسال خلاصه به AI اختیاری؛ chat/history/tool/write ندارد."),
    dict(id="financial-supervisor-report", title="گزارش ناظر مالی", domain="supervisor",
         kind="read", pages=["financialSupervisor"], routes=["/api/supervisor/report", "/api/workspace"],
         tables=["financial_workspace_states", "financial_supervisor_snapshots", "operational.h_rozmare", "bank_transactions"],
         rules=["supervisor-complete-fresh"], next=["accounting-report", "expense-capture"],
         summary="گزارش قاعده‌محور سمت سرور؛ complete/fresh/error و revision را نشان می‌دهد؛ «سلامت» فقط در کامل/تازه/بدون critical."),
    dict(id="supervisor-agent", title="عامل triage گزارش مالی", domain="supervisor",
         kind="write", pages=["financialSupervisor"], routes=["/api/supervisor/agent", "/api/supervisor/agent/report"],
         tables=["financial_agent_runs"], rules=["agent-llm-budget"],
         summary="رکورد agent run می‌نویسد؛ در صورت flag/key می‌تواند metadata یافته را به LLM بفرستد؛ دفتر را تغییر نمی‌دهد."),
    dict(id="typed-core-posting", title="تراکنش‌های هستهٔ مالی تایپ‌دار", domain="accounting",
         kind="write", pages=["bankCash"], routes=["/api/v1/financial/transactions"],
         tables=["bank_transactions", "journal_vouchers", "journal_voucher_lines", "ar_ap_balances", "transaction_allocations", "party_roles"],
         rules=["double-entry", "typed-idempotency", "closed-period-no-posting"],
         next=["accounting-report"], summary="پست/تخصیص/ووچر؛ بدون چک دوره؛ idempotency فقط external id + amount/currency؛ ریسک ووچر تکراری با backfill."),
    dict(id="typed-core-reversal", title="برگشت تراکنش هستهٔ مالی", domain="accounting",
         kind="write", pages=["bankCash"], routes=["/api/v1/financial/transactions/reverse"],
         tables=["bank_transactions", "journal_vouchers", "ar_ap_balances"],
         rules=["typed-idempotency", "double-entry"], summary="فقط ACTIVE؛ void+ووچر معکوس؛ اثر معکوس روی projection/interest/workspace کامل نیست."),
    dict(id="operational-expense-sync", title="همگام‌سازی هزینه عملیاتی/backfill", domain="integration",
         kind="write", pages=["dashboard", "costs", "financialSupervisor"], routes=["/api/workspace", "/api/operational/expenses", "/api/operational/mismatch"],
         tables=["operational.h_rozmare", "financial_workspace_states", "bank_transactions", "operational.financial_mismatch_reports"],
         rules=["workspace-get-side-effect", "company-tenant-scope"],
         summary="GET workspace می‌تواند h_rozmare و HesabYar را sync کند؛ حذف/ویرایش منبع به‌طور کامل منتقل نمی‌شود؛ سقف 10000 ردیف."),
    dict(id="telegram-reporting", title="زمان‌بندی و ارسال گزارش تلگرام", domain="integration",
         kind="write", pages=["telegramReports"], routes=["/api/telegram-reports/config", "/api/telegram-reports/recipients", "/api/telegram-reports/pairing", "/api/telegram-reports/test", "/api/telegram-reports/history"],
         tables=["telegram_report_configs", "telegram_report_recipients", "telegram_report_deliveries", "telegram_pairing_codes"],
         rules=["telegram-recipient-limit", "telegram-send-side-effect"], summary="پنج گیرنده، زمان‌بندی/کانال، ارسال آزمایشی واقعی؛ شکست زمان‌بندی retry خودکار همان دوره ندارد."),
    dict(id="mobile-pairing-sync", title="اتصال اپ حسابیار و همگام‌سازی موبایل", domain="integration",
         kind="write", pages=["mobileApp", "bankCash"], routes=["/api/mobile/pairing", "/api/mobile/pair", "/api/mobile/bootstrap", "/api/mobile/settings", "/api/mobile/transactions", "/api/mobile/financial-transactions"],
         tables=["mobile_pairing_codes", "mobile_devices", "bank_transactions", "financial_workspace_states"],
         rules=["mobile-device-active", "typed-idempotency", "mobile-write-nonatomic"], summary="QR/pairing نوشتن سرور است؛ موبایل دو commit غیراتمیک دارد؛ DELETE فقط workspace را می‌زند، core را VOID نمی‌کند."),
    dict(id="inventory-readonly", title="نمای خواندنی موجودی و نخ", domain="inventory",
         kind="read", pages=["inventory"], routes=["/api/workspace", "/api/operational/out-invoices", "/api/operational/yarn-outgoing"],
         tables=["inventory_lots", "inventory_txns", "inventory_txn_lines", "financial_workspace_states"],
         rules=["inventory-view-readonly"], summary="فیلتر نمای موجودی/نخ/پارچه/قطعات؛ محل اصلاح موجودی نیست؛ از منبع عملیاتی/فاکتور اصلاح شود."),
    dict(id="legacy-memory-api", title="APIهای legacy حافظه‌ای/نمونه‌ای", domain="integration",
         kind="write", pages=[], routes=["/api/invoices", "/api/costs", "/api/inventory", "/api/settlements", "/api/production/orders"],
         tables=[], rules=["legacy-memory-unpersisted"], summary="SPA فعلی آن‌ها را صدا نمی‌زند؛ حافظه فرایند/داده نمونه؛ نباید ثبت واقعی معرفی شوند."),
]

if len(WORKFLOWS) != 28:
    raise ValueError("expected 28 workflows, got " + str(len(WORKFLOWS)))

for wf in WORKFLOWS:
    wid = "workflow:" + wf["id"]
    node(wid, "Workflow", wf["title"], workflow_id=wf["id"], domain=wf["domain"],
         kind=wf["kind"], summary_fa=wf["summary"], approval="REVIEW_REQUIRED",
         evidence="six-agent finance audit + source refs in related nodes")
    edge("module:financial", "contains_workflow", wid)
    edge(wid, "belongs_to_domain", "domain:" + wf["domain"])
    for page in wf["pages"]:
        if "page:" + page not in nodes:
            raise ValueError("unknown page in workflow " + wid + ": " + page)
        edge("page:" + page, "supports_workflow", wid)
    for path in wf["routes"]:
        if "route:" + path not in nodes:
            raise ValueError("unknown route in workflow " + wid + ": " + path)
        edge(wid, "uses_route", "route:" + path)
    for table in wf["tables"]:
        tid = table_id(table)
        if tid not in nodes:
            raise ValueError("unknown table in workflow " + wid + ": " + table)
        edge(wid, "touches_table", tid)
    for target in wf.get("next", []):
        edge(wid, "next", "workflow:" + target)
    for rule in wf.get("rules", []):
        edge(wid, "guarded_by", "rule:" + rule)


# ---------------------------------------------------------------------------
# Rules, states, gaps and risks distilled from the six agents.
# ---------------------------------------------------------------------------

RULES = {
    "portal-permission-or": ("OR مجوزهای همان مسیر برای هویت Portal", "financial/internal/presentation/middleware/auth.go:184-239"),
    "viewer-get-only": ("نقش viewer فقط GET/HEAD؛ نوشتن مسیرهای دارای permission نوشتنی ممنوع", "financial/internal/presentation/middleware/auth.go:168-181"),
    "workspace-writable": ("autosave/بررسی ناظر فقط وقتی نقش viewer نباشد و حداقل یک permission نوشتنی باشد", "financial/web/src/App.jsx:1467-1471,997,1069-1071"),
    "revision-conflict": ("تعارض نسخه workspace با 409؛ در PUT نبود revision این گارد را غیرفعال می‌کند", "financial/internal/presentation/handler/workspace_handler.go:66-81,206-230"),
    "preview-approval-binding": ("توکن HMAC پیش‌نمایش به شرکت/کاربر/revision/checksum/sourceStamp و TTL کوتاه متصل است", "financial/internal/presentation/handler/supervisor_review.go:18-165"),
    "supervisor-complete-fresh": ("گزارش ناظر فقط وقتی کامل، بدون خطا و هم‌نسخه باشد برای تأیید سلامت قابل استناد است", "financial/web/src/App.jsx:6158-6204"),
    "company-tenant-scope": ("شرکت از claim تأییدشده JWT؛ فیلتر company و RLS باید همراه باشند", "financial/internal/presentation/middleware/auth.go:56-63,139-149"),
    "double-entry": ("دفتر دوبل باید بدهکار/بستانکار متوازن بسازد؛ چند مسیر ناهمگام فعلی این تضمین را ضعیف می‌کنند", "financial/internal/presentation/handler/accounting_engine.go"),
    "closed-period-no-posting": ("درج سند در دوره Closed در insertLedgerEntry مسیر workspace ممنوع است؛ typed core این گارد را کامل ندارد", "financial/internal/presentation/handler/accounting_period_guard.go:15-17,66-105"),
    "typed-idempotency": ("external_transaction_id مبنای dedupe است؛ فقط currency/amount مقایسه می‌شود", "financial/internal/application/financecore/service.go:413-435"),
    "money-rounding-tolerance": ("مقایسه مبلغ با تلورانس نسبی/حداقل یک ریال و گردکردن اعشاری؛ ورودی ریال اعشاری رد نمی‌شود", "financial/internal/presentation/handler/accounting_engine.go:325-375,797-800,1023-1028"),
    "checkbook-range": ("چک جدید باید در بازه دسته‌چک بانک باشد؛ دسته‌چک دارای چک صادرشده حذف‌شدنی نیست", "financial/web/src/checkbook.js:7-13,44-73"),
    "sayad-format": ("شناسه صیادی فقط اعتبارسنجی قالب ۱۶ رقمی می‌شود؛ ثبت رسمی بانکی نیست", "financial/web/src/checkbook.js:11-13"),
    "cheque-assignment-open": ("فقط چک باز قابل واگذاری است و docId دقیق لازم دارد", "financial/web/vite-financial-integrity-v2.js:52-102"),
    "incoming-payment-sum": ("جمع روش‌های تسویه باید دقیقاً برابر مبلغ فاکتور باشد؛ cash نیازمند حساب و check نیازمند شماره/سررسید", "financial/web/src/App.jsx:297-309,3969-3979"),
    "invoice-payment-sum": ("جمع روش‌های تسویه فاکتور مالی باید دقیقاً برابر total باشد؛ واگذاری نیازمند سند معین", "financial/web/src/App.jsx:1768-1779"),
    "expense-account-required": ("هزینه نیازمند تاریخ، گروه/زیرگروه، مبلغ مثبت و حساب پرداخت‌کننده است", "financial/web/src/App.jsx:5162-5178,5263-5292"),
    "cheque-fields": ("چک دریافتنی customer/amount/checkNo/dueDate/bank لازم دارد", "financial/web/src/App.jsx:5477-5483"),
    "workspace-get-side-effect": ("GET /api/workspace همگام‌سازی هزینه/بازپرش Hesabyar را ممکن است اجرا و رکورد بنویسد", "financial/internal/presentation/handler/operational_expense_auto_sync.go:23-42"),
    "workspace-save-permission": ("نقش/سطح مجوز در ذخیره workspace اثر دارد؛ non-portal معاف است و محدودیت‌های merge اعمال نمی‌شود", "financial/internal/presentation/middleware/auth.go:152-181,231-236"),
    "server-derived-ledger": ("دفتر/حرکت‌های مالی از داده workspace مشتق می‌شوند؛ snapshot و پست‌های مختلف باید همگام باشند", "financial/internal/presentation/handler/accounting_engine.go"),
    "payment-plan-writes": ("تغییر درصدهای قرار پرداخت فوراً workspace و localStorage را می‌نویسد", "financial/web/src/App.jsx:5944-5975,6009"),
    "opening-data-reset": ("دکمه‌های پاک‌کردن افتتاحیه/کل اطلاعات مالی با confirm اما بدون undo/reversal", "financial/web/src/App.jsx:3324-3354"),
    "company-role-admin-bypass": ("ورود داخلی legacy هویت non-portal admin می‌سازد و مسیر permission/viewer را دور می‌زند", "financial/internal/presentation/handler/api_handler.go:155-216; middleware/auth.go:162-164"),
    "legacy-memory-unpersisted": ("APIهای legacy invoices/costs/inventory در حافظه فرایند و بدون persistence پایدارند", "financial/internal/domain/service/invoice_service.go:13-29; cost_service.go:13-25; inventory_service.go:302-323"),
    "mobile-device-active": ("توکن mobile باید device_key غیر revoked و حساب فعال داشته باشد", "financial/internal/presentation/handler/mobile_handler.go:235-307,1137-1151"),
    "mobile-write-nonatomic": ("نوشتن موبایل ابتدا core و سپس workspace را commit می‌کند؛ تعارض میانی ممکن است؛ DELETE core را VOID نمی‌کند", "financial/internal/presentation/handler/mobile_handler.go:396-405,568-724,1070-1119"),
    "telegram-recipient-limit": ("حداکثر پنج گیرنده و زمان‌بندی/کانال؛ ذخیره/حذف/ارسال آزمایشی اثر واقعی دارند", "financial/web/src/App.jsx:1828-2092"),
    "telegram-send-side-effect": ("ارسال آزمایشی واقعی است و periodic retry پس از شکست برای همان دوره ندارد", "financial/internal/application/telegramreport/service.go:1002-1053"),
    "advisor-advisory-only": ("تحلیل محلی/AI فقط تصمیم‌یار است و chat/history/tool/write ندارد", "financial/web/src/App.jsx:6207-6448"),
    "ai-usage-audit": ("AI اختیاری است؛ metadata یافته/usage فرستاده/ثبت می‌شود؛ سقف بودجه در handler عملاً اعمال نمی‌شود", "financial/internal/presentation/handler/supervisor_agent_handler.go:61-123"),
    "agent-llm-budget": ("MonthlyLLMBudget ست می‌شود اما UsedThisMonth پر نمی‌شود؛ فقط flag/key LLM وضعیت را کنترل می‌کنند", "financial/internal/presentation/handler/supervisor_agent_handler.go:95-101"),
    "tax-report-not-official": ("گزارش کنترلی مالیاتی؛ ارسال رسمی مؤدیان با شناسه/الگو/امضا انجام نمی‌شود", "financial/web/src/App.jsx:6024-6074"),
    "credit-score-heuristic": ("اعتبارسنجی داخلی heuristic است، نه رتبه رسمی یا تأیید اعتباری", "financial/web/src/App.jsx:6078-6154"),
    "report-is-cumulative": ("گزارش‌های trialBalance/partyBalances/summary فیلتر تاریخ ندارند و کل Postedها را تجمع می‌دهند", "financial/internal/presentation/handler/accounting_handler.go:27-74"),
    "party-balance-limiting": ("گزارش partyBalances همه خطوط دارای party را از همه حساب‌ها جمع می‌زند؛ ممکن است AR/AP واقعی را ندهد", "financial/internal/presentation/handler/accounting_handler.go:43-55; accounting_engine.go:403-435"),
    "period-reopen": ("گذار Closed→Open از API ممنوع است؛ بازگشایی مستقیم UI دیده نشد", "financial/internal/presentation/handler/accounting_period_guard.go:66-105"),
    "inventory-view-readonly": ("InventoryPage فقط نمای خواندنی دارد و محل اصلاح موجودی نیست", "financial/web/src/App.jsx:4916-5050"),
    "yarn-out-pricing": ("مرجوعی امانی بدون قیمت؛ فروش/تهاتر قیمت و کالای ملکی بهای تمام‌شده لازم دارد", "financial/web/src/App.jsx:3572-3590,3624-3626,3654"),
    "invoice-linked-effects": ("ویرایش/حذف فاکتور مالی مستقیماً اسناد/گردش/موجودی وابسته را هم جایگزین/حذف می‌کند", "financial/web/src/App.jsx:4475-4553,4569-4585"),
    "counterparty-required": ("دریافت مشتری/پرداخت تأمین‌کننده نیازمند طرف حساب است؛ انتقال نیازمند حساب مقصد متفاوت", "financial/web/src/counterparty.js:1-8; App.jsx:5806-5808"),
    "transfer-requires-account": ("انتقال بانکی باید حساب مقصد متفاوت انتخاب کند", "financial/web/src/App.jsx:5806-5808"),
    "financial-health-advisory": ("سلامت مالی یک شاخص محاسباتی تصمیم‌یار است نه حسابرسی/تضمین", "financial/web/src/App.jsx:3073-3135; audit/financialIntegrity.js:69-247"),
    "data-coverage-required": ("داده ناقص/خطای دریافت باید نامعلوم بماند و سالم نمایش داده نشود", "financial/web/src/audit/financialIntegrity.js:196-246"),
    "operational-view-readonly": ("صفحه داده‌های عملیاتی فقط خواندنی است و خطای دریافت را نباید نبود داده گرفت", "financial/web/src/App.jsx:3428-3490; 1114-1126"),
}
for rid, (condition, evidence) in RULES.items():
    node("rule:" + rid, "Rule", rid, condition_fa=condition, evidence=evidence,
         status="AUDIT_FINDING_OR_INVARIANT", approval="REVIEW_REQUIRED")
    edge("module:financial", "has_rule_candidate", "rule:" + rid)

for wf in WORKFLOWS:
    for rid in wf["rules"]:
        if "rule:" + rid not in nodes:
            raise ValueError("workflow references undefined rule: " + rid)
        edge("workflow:" + wf["id"], "guarded_by", "rule:" + rid, evidence="finance audit")

STATES = {
    "fiscal-period-open": ("دوره مالی باز", "stored", "financial/internal/presentation/handler/accounting_period_guard.go"),
    "fiscal-period-closed": ("دوره مالی بسته", "stored", "financial/internal/presentation/handler/accounting_period_guard.go"),
    "supervisor-fresh": ("گزارش ناظر تازه/کامل/بدون خطا", "derived", "financial/web/src/App.jsx:6158-6204"),
    "supervisor-stale": ("گزارش ناظر کهنه یا revision ناهم‌خوان", "derived", "financial/web/src/App.jsx:6158-6204"),
    "supervisor-incomplete": ("گزارش ناظر ناقص/خطا", "derived", "financial/web/src/App.jsx:6158-6204"),
    "typed-active": ("تراکنش typed فعال", "stored", "financial/internal/application/financecore/service.go"),
    "typed-voided": ("تراکنش typed باطل‌شده", "stored", "financial/internal/application/financecore/service.go:553-616"),
    "workspace-ready": ("دفتر مالی آماده", "ui", "financial/web/src/App.jsx:1686-1696"),
    "workspace-saving": ("در حال ذخیره workspace", "ui", "financial/web/src/App.jsx:1724-1730"),
    "workspace-error": ("خطای همگام‌سازی/تعارض", "ui", "financial/web/src/App.jsx:1724-1730"),
}
for key, (label, kind, evidence) in STATES.items():
    node("state:" + key, "State", label, state_kind=kind, evidence=evidence)
edge("workflow:fiscal-period", "has_state", "state:fiscal-period-open")
edge("workflow:fiscal-period", "has_state", "state:fiscal-period-closed")
for k in ["supervisor-fresh", "supervisor-stale", "supervisor-incomplete"]:
    edge("workflow:financial-supervisor-report", "has_state", "state:" + k)
for k in ["typed-active", "typed-voided"]:
    edge("workflow:typed-core-posting", "has_state", "state:" + k)
    edge("workflow:typed-core-reversal", "has_state", "state:" + k)
for k in ["workspace-ready", "workspace-saving", "workspace-error"]:
    edge("workflow:workspace-autosave", "has_state", "state:" + k)

GAPS = [
    ("FIN-GAP-01", "تأیید واقعی وصول/وصول بانکی و صورت‌حساب بانک از این کدها قابل اثبات نیست", "cash"),
    ("FIN-GAP-02", "صدور/ثبت رسمی چک و صیاد در سیستم بانکی اثبات نشده؛ فقط قالب/بازه داخلی", "cheques"),
    ("FIN-GAP-03", "ارسال رسمی گزارش مالیاتی/مؤدیان انجام نمی‌شود", "reporting"),
    ("FIN-GAP-04", "موجودی فیزیکی/مالکیت کالا و امانی/کارمزدی از موجودی مالی مشتق قابل اثبات نیست", "inventory"),
    ("FIN-GAP-05", "پشتیبان خارج از DB/PITR و بازیابی state در این مخزن بررسی نشد", "workspace"),
    ("FIN-GAP-06", "سلامت داده زنده تا کامل‌بودن گزارش ناظر قابل اثبات نیست", "supervisor"),
    ("FIN-GAP-07", "مصرف‌کنندگان بیرونی APIهای legacy و پایداری آن‌ها نامعلوم است", "integration"),
    ("FIN-GAP-08", "سیاست سند دفتری ماشین موجودی افتتاحیه (ownedInventory) عمدی است یا نه، نامعلوم", "accounting"),
    ("FIN-GAP-09", "قیمت بازار/ارزیابی کارشناسی و کیفیت خروجی LLM بیرون از این کد است", "reporting"),
    ("FIN-GAP-10", "نقش DB runtime و اثر واقعی RLS/تنظیمات env تأیید نشده", "integration"),
]
for gid, summary, domain in GAPS:
    node("gap:" + gid, "Gap", gid, gap_id=gid, summary_fa=summary, status="NOT_VERIFIED")
    edge("module:financial", "has_gap", "gap:" + gid)
    edge("gap:" + gid, "affects_domain", "domain:" + domain)

RISKS = [
    ("R-FIN-AUTH-BYPASS", "ورود داخلی legacy/non-portal گیت ماژول، مجوزها و viewer را دور می‌زند", "integration", "R-FIN-AUTH-01/R-FIN-02"),
    ("R-FIN-GET-WRITES", "GET /api/workspace قبل از پاسخ sync/backfill و نوشتن بالقوه انجام می‌دهد", "workspace", "R-FIN-AUTH-03/R-FIN-GET-WORKSPACE-WRITES"),
    ("R-FIN-PERM-WRITE", "OR مجوزها/نام‌های خواندنی نوشتن را باز می‌کنند و چند handler متد را چک نمی‌کنند", "integration", "R-FIN-PERM-01/R-FIN-AUTH-04"),
    ("R-FIN-APPROVAL-BYPASS", "PUT مستقیم workspace و revision اختیاری، approval و revision conflict را دور می‌زند", "workspace", "R-FIN-APPROVAL-01/R-FIN-WORK-01"),
    ("R-FIN-UI-FAIL-OPEN", "allowlist خالی باز هم Dashboard را رندر می‌کند و deep-link غیرمجاز یک render دارد", "reporting", "R-FIN-UI-01"),
    ("R-FIN-RLS-GAPS", "چند جدول مالی/ناظر فقط ENABLE RLS هستند؛ SQLite bridge فیلتر tenant ندارد", "integration", "R-FIN-03/R-FIN-12"),
    ("R-FIN-DOUBLE-VOUCHER", "typed withGL و backfill/workspace می‌توانند یک رویداد را دو بار در تراز بی‌اورند", "accounting", "R-FIN-DOUBLE-VOUCHER"),
    ("R-FIN-TRANSFER-DEST", "انتقال بانکی در GL حساب مقصد را بستانکار نمی‌کند", "accounting", "R-FIN-TRANSFER-DEST"),
    ("R-FIN-REVERSAL-GAPS", "برگشت typed در projection/interest/دوره/workspace کامل نیست", "accounting", "R-FIN-REVERSE-*"),
    ("R-FIN-PARTY-BALANCE", "گزارش مانده تفصیلی اشخاص AR/AP واقعی را نمی‌دهد", "accounting", "R-FIN-PARTY-BALANCE-UNRELIABLE"),
    ("R-FIN-CHART-CONFLICT", "دو chart حساب ناسازگار و mutable است", "accounting", "R-FIN-CHART-CONFLICT-MUTABLE"),
    ("R-FIN-FRACTIONAL-RIAL", "ورود ریال اعشاری/گردکردن/تلورانس در مسیر workspace دقیق نیست", "accounting", "R-FIN-FRACTIONAL-RIAL"),
    ("R-FIN-IDEMPOTENCY", "idempotency فقط external id + amount/currency؛ فیلدها/نوع/تاریخ پنهان تفاوت می‌کنند", "accounting", "R-FIN-IDEMPOTENCY/R-FIN-IDEMPOTENCY-METADATA"),
    ("R-FIN-OPERATIONAL-DRIFT", "حذف/ویرایش هزینه عملیاتی به typed core/workspace یکسان منتقل نمی‌شود", "integration", "R-FIN-07/R-FIN-05"),
    ("R-FIN-LEGACY-MEMORY", "APIهای legacy در حافظه/نمونه‌اند و پایدار نیستند", "integration", "R-FIN-DATA-01/R-FIN-01"),
    ("R-FIN-CHEQUE-CLAIM", "وصول/پرداخت/صیاد/واگذاری فقط وضعیت/قالب داخلی است", "cheques", "R-FIN-02"),
    ("R-FIN-PAYMENT-PLAN", "تغییر قرار پرداخت در صفحه گزارش فوراً writer است و قسط واقعی نمی‌سازد", "reporting", "R-FIN-UI-10/R-FIN-07"),
    ("R-FIN-REPORT-SCOPE", "گزارش‌ها تجمعی/سنقف‌دار/متکی به محاسبات ناقص‌اند", "accounting", "R-FIN-REPORT-CUMULATIVE/R-FIN-LEDGER-CAP"),
    ("R-FIN-TEST-SKIP", "۱۵ سناریوی DB هستهٔ typed در CI به‌دلیل FINCORE_TEST_DB اجرا نمی‌شود", "accounting", "R-FIN-TEST-SKIP"),
    ("R-FIN-CACHE-STALE", "کش APIهای درون‌حافظه با کلید query-dependent هم‌خوان نیست", "integration", "R-FIN-CACHE-STALE"),
    ("R-FIN-INTEGRATION-SIDE-EFFECT", "تلگرام/موبایل/LLM/direct writer می‌توانند اثر واقعی یا رکورد تشخیصی بسازند", "integration", "R-FIN-TELEGRAM-RETRY/R-FIN-LLM-BUDGET/R-FIN-TX-01/R-FIN-TX-02"),
    ("R-FIN-RESET-DELETE", "حذف/بازنشانی مستقیم و بعضاً بدون confirm با undo/reversal محدود", "workspace", "R-FIN-UI-11/R-FIN-UI-05"),
    ("R-FIN-UI-TRANSFORM", "رفتار مؤثر build با App خام متفاوت است (افزونهٔ integrity)", "reporting", "R-FIN-UI-08"),
]
for rid, summary, domain, alias in RISKS:
    nid = "risk:" + rid
    node(nid, "Risk", rid, risk_id=rid, summary_fa=summary, source_alias=alias,
         review="REVIEW_REQUIRED")
    edge("module:financial", "has_risk", nid)
    edge(nid, "affects_domain", "domain:" + domain)

# Some high-value risk links for traversal.
for risk, wf in [
    ("R-FIN-GET-WRITES", "operational-expense-sync"),
    ("R-FIN-APPROVAL-BYPASS", "workspace-autosave"),
    ("R-FIN-UI-FAIL-OPEN", "workspace-autosave"),
    ("R-FIN-DOUBLE-VOUCHER", "typed-core-posting"),
    ("R-FIN-TRANSFER-DEST", "typed-core-posting"),
    ("R-FIN-REVERSAL-GAPS", "typed-core-reversal"),
    ("R-FIN-OPERATIONAL-DRIFT", "operational-expense-sync"),
    ("R-FIN-PAYMENT-PLAN", "reports"),
    ("R-FIN-TEST-SKIP", "typed-core-posting"),
]:
    edge("risk:" + risk, "affects_workflow", "workflow:" + wf)


# ---------------------------------------------------------------------------
# Metadata, validation, and source manifest.
# ---------------------------------------------------------------------------

node_types = {
    "Module": "ماژول مالی",
    "Domain": "خانواده کاری مالی",
    "Page": "یکی از ۲۱ تب مالی",
    "Workflow": "جریان کاربری/داده‌ای",
    "Route": "الگوی route ثبت‌شده در router",
    "Table": "جدول migration یا مرز عملیاتی/پلتفرم",
    "Rule": "قاعده/کنترل/شکاف طراحی",
    "State": "وضعیت ذخیره‌شده/مشتق/رابط",
    "Risk": "ریسک مستند برای بازبینی",
    "Gap": "قابلیت اثبات‌نشده",
}
edge_types = {
    "presents": "ماژول این صفحه را ارائه می‌دهد",
    "exposes_route": "router این route را expose می‌کند",
    "stores_in": "مدل داده/جدول در این محل است",
    "belongs_to_domain": "عضویت دامنه",
    "uses_route": "صفحه/گردش از این route استفاده می‌کند",
    "supports_workflow": "صفحه این گردش را پشتیبانی می‌کند",
    "contains_workflow": "ماژول این گردش را دارد",
    "touches_table": "گردش این جدول را می‌خواند/می‌نویسد",
    "guarded_by": "کنترل/قاعده مرتبط",
    "next": "مسیر بعدی مدل‌شده",
    "has_rule_candidate": "قاعده نامزد این دامنه",
    "has_state": "وضعیت مرتبط با گردش",
    "has_risk": "ریسک مستند ماژول",
    "has_gap": "شکاف اثبات‌نشده ماژول",
    "affects_domain": "دامنه اثر",
    "affects_workflow": "گردش اثرپذیر",
}

dangling = [e for e in edges if e["from"] not in nodes or e["to"] not in nodes]
if dangling:
    raise ValueError("dangling edges: " + repr(dangling[:5]))
for e in edges:
    if e["type"] not in edge_types:
        raise ValueError("unknown edge type " + e["type"])

for wf in WORKFLOWS:
    wid = "workflow:" + wf["id"]
    if not any(x["from"] == wid and x["type"] in {"uses_route", "touches_table", "guarded_by", "next"} for x in edges):
        raise ValueError("workflow without evidence edge: " + wid)
for page_id in [p[0] for p in pages]:
    pid = "page:" + page_id
    if not any(e["from"] == pid and e["type"] == "supports_workflow" for e in edges):
        raise ValueError("page without workflow: " + pid)
if len(routes) != 81 or len(tables) != 52 or len(WORKFLOWS) != 28 or len(RULES) < 30:
    raise ValueError("core count mismatch")

counts = {"nodes": len(nodes), "edges": len(edges), "routes": len(routes),
          "pages": len(pages), "tables_migration": len(tables),
          "tables_boundary": len(BOUNDARY_TABLES), "workflows": len(WORKFLOWS),
          "rules": len(RULES), "states": len(STATES), "risks": len(RISKS),
          "gaps": len(GAPS), "by_type": {}}
for n in nodes.values():
    counts["by_type"][n["type"]] = counts["by_type"].get(n["type"], 0) + 1

graph = {
    "graph_version": GRAPH_VERSION,
    "generated_at": GENERATED_AT,
    "language": "fa",
    "title": "گراف دانش بخش مالی ERP نساجی — نمای ۳۶۰",
    "baseline": {"repository": "khosravi1977/textile-erp-cloud", "commit": BASELINE,
                 "branch_at_generation": "docs/finance-360-knowledge-graph"},
    "authority": {"truth_source": "six-agent source audit + read-only finance facts",
                  "write_policy": "design_only; no automatic write or BLOCK",
                  "business_approval": "REVIEW_REQUIRED"},
    "node_types": node_types, "edge_types": edge_types,
    "counts": counts,
    "nodes": list(nodes.values()), "edges": edges,
    "validation": {"dangling_edges": 0, "all_routes_indexed": len(routes) == 81,
                   "all_migration_tables_indexed": len(tables) == 52,
                   "all_visible_pages_indexed": len(pages) == 21,
                   "workflows_minimum_evidence": True},
    "known_unknowns": ["gap:" + g[0] for g in GAPS],
    "review_required_risks": ["risk:" + r[0] for r in RISKS],
}
GRAPH.write_text(json.dumps(graph, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


# Source manifest (non-test production files, including effective build helper).
manifest_rows: list[dict] = []
for path in sorted((FIN / "internal").rglob("*.go")):
    if not path.name.endswith("_test.go"):
        manifest_rows.append({"path": path.relative_to(REPO).as_posix(), "group": "finance_go_production"})
for path in sorted((FIN / "cmd").rglob("*.go")):
    if not path.name.endswith("_test.go"):
        manifest_rows.append({"path": path.relative_to(REPO).as_posix(), "group": "finance_go_production"})
for path in sorted(WEB.rglob("*")):
    if path.is_file() and path.suffix in (".js", ".jsx", ".css") and "__tests__" not in path.as_posix():
        manifest_rows.append({"path": path.relative_to(REPO).as_posix(), "group": "finance_web_production"})
for path in sorted((FIN / "web").glob("vite-financial-*.js")):
    manifest_rows.append({"path": path.relative_to(REPO).as_posix(), "group": "finance_web_build_transform"})
for path in sorted((FIN / "web").glob("vite.config.*")):
    manifest_rows.append({"path": path.relative_to(REPO).as_posix(), "group": "finance_web_build_config"})
for path in sorted(MIGRATIONS.glob("*.sql")):
    manifest_rows.append({"path": path.relative_to(REPO).as_posix(), "group": "finance_migrations_sql"})

seen: set[str] = set()
unique_rows = []
for row in manifest_rows:
    if row["path"] in seen:
        continue
    seen.add(row["path"])
    body = (REPO / row["path"]).read_bytes()
    try:
        text = body.decode("utf-8-sig")
    except UnicodeDecodeError:
        text = ""
    row["lines"] = len(text.splitlines())
    row["bytes"] = len(body)
    row["sha256"] = hashlib.sha256(body).hexdigest()
    unique_rows.append(row)

manifest_path = DOCS / "SOURCE-REVIEW-MANIFEST.csv"
with manifest_path.open("w", encoding="utf-8", newline="") as handle:
    writer = csv.writer(handle)
    writer.writerow(["path", "group", "lines", "bytes", "sha256"])
    for row in unique_rows:
        writer.writerow([row["path"], row["group"], row["lines"], row["bytes"], row["sha256"]])

print(json.dumps({"graph": str(GRAPH.relative_to(REPO)), "nodes": len(nodes), "edges": len(edges),
                  "by_type": counts["by_type"], "source_files": len(unique_rows),
                  "source_lines": sum(r["lines"] for r in unique_rows)}, ensure_ascii=False, indent=2))

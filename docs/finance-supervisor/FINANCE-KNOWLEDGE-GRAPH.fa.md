# گراف دانش بخش مالی — راهنمای ساختار و پرس‌وجو

> **نسخه:** `0.1.0`؛ **baseline:** `824ec8af6cfb5251d71e51f73a002777ff1d65e2`
> **فایل ماشین‌خوان:** [FINANCE-KNOWLEDGE-GRAPH.json](FINANCE-KNOWLEDGE-GRAPH.json)
> **Schema:** [FINANCE-KNOWLEDGE-GRAPH.schema.json](FINANCE-KNOWLEDGE-GRAPH.schema.json)
> **بازتولید:** `python docs/finance-supervisor/graph/build_finance_graph.py`؛ **اعتبارسنجی:** `validate_finance_graph.py`

این گراف حافظهٔ ساختاری ممیزی مالی است، نه منبع حقیقت زنده و نه مجوز نوشتن. «مالی» در این گراف شامل workspace مالی، هستهٔ تایپ‌دار HesabYar، مرز عملیاتی `h_rozmare`/مغایرت و کانال‌های تلگرام/موبایل است؛ به همین دلیل روابط آن عمداً چندمنبعی‌اند.

## 1. ترکیب گراف

| نوع | تعداد | نمونه |
|---|---:|---|
| `Module` | ۱ | `module:financial` |
| `Domain` | ۱۱ | `domain:accounting`، `domain:cheques`، `domain:supervisor` |
| `Page` | ۲۱ | `page:invoices`، `page:telegramReports` |
| `Route` | ۸۱ | `route:/api/workspace`، `route:/api/supervisor/preview` |
| `Table` | ۵۶ | ۵۲ جدول migration + ۴ جدول مرزی عملیاتی/پلتفرم |
| `Workflow` | ۲۸ | `workflow:incoming-invoice-review`، `workflow:typed-core-posting` |
| `Rule` | ۴۵ | `rule:preview-approval-binding`، `rule:workspace-get-side-effect` |
| `State` | ۱۰ | `state:supervisor-fresh`، `state:fiscal-period-closed` |
| `Risk` | ۲۳ | `risk:R-FIN-GET-WRITES`، `risk:R-FIN-DOUBLE-VOUCHER` |
| `Gap` | ۱۰ | `gap:FIN-GAP-01` تا `gap:FIN-GAP-10` |
| **کل** | **۲۸۶ گره و ۶۷۲ یال** | |

## 2. خانوادهٔ دامنه‌ها

- `workspace`: ذخیره/versioning، افتتاحیه، `GET /workspace` با side-effect، ریسک fail-open UI.
- `incoming`: فاکتور ورود و ورود چله با preview/commit.
- `outgoing`: فاکتور فروش/اجرت و خروج نخ.
- `inventory`: نمای خواندنی موجودی و ارتباط با فاکتورها.
- `costs`: هزینه و حرکت بانکی وابسته.
- `cash`: بانک/صندوق و گردش دستی/تطبیق.
- `cheques`: چرخهٔ چک، دسته‌چک، صیاد و واگذاری.
- `accounting`: دفتر دوبل، دوره، تراز، سند دستی و typed core.
- `reporting`: گزارش‌ها، مالیات، اعتبار، مشاور و قرار پرداخت.
- `supervisor`: ناظر مالی، snapshotها و agent triage.
- `integration`: مرز عملیات/مالی، تلگرام، موبایل و APIهای legacy.

## 3. هفت پرس‌وجوی کلیدی

### ۳.۱ «در فاکتور مالی چه چیزی باید اتفاق بیفتد و کدام ریسک مهم است؟»

```text
page:invoices --supports_workflow--> workflow:sales-invoice
workflow:sales-invoice --guarded_by--> rule:invoice-payment-sum
workflow:sales-invoice --guarded_by--> rule:invoice-linked-effects
workflow:sales-invoice --next--> workflow:workspace-autosave
```

یعنی این صفحه فقط «گزارش فروش» نیست: تسویه/چک/نقد و موجودی مالکی وابسته را مستقیم در workspace می‌نویسد و preview سرور ندارد.

### ۳.۲ «آیا می‌توانم به `GET /api/workspace` به‌عنوان خواندن بی‌اثر برای جوجو تکیه کنم؟»

```text
workflow:workspace-autosave --uses_route--> route:/api/workspace
risk:R-FIN-GET-WRITES --affects_workflow--> workflow:operational-expense-sync
workflow:operational-expense-sync --guarded_by--> rule:workspace-get-side-effect
```

نه. این route در مسیر GET می‌تواند sync هزینه/بازپرش HesabYar و نوشتن workspace/typed core را اجرا کند. برای هر ناظر مالی، این route باید ممنوع باشد؛ از GETهای خالص‌تر و مستقل (مانند گزارش supervisor یا summary/alerts پس از بررسی) استفاده شود.

### ۳.۳ «تنها مسیر تأییدشدهٔ فاکتور ورود چیست؟»

```text
page:incomingInvoices --supports_workflow--> workflow:incoming-invoice-review
workflow:incoming-invoice-review --uses_route--> route:/api/supervisor/preview
workflow:incoming-invoice-review --guarded_by--> rule:preview-approval-binding
```

preview فقط محاسبه است؛ commit باید با توکن هم‌نسخه و revision/source مطابق باشد و تغییر form/revision آن را باطل می‌کند. این مسیر فقط فاکتور ورود/چله است؛ نه فروش، هزینه، چک، حقوق و نه حذف.

### ۳.۴ «ناظر مالی چه زمانی قابل استناد است؟»

```text
page:financialSupervisor --supports_workflow--> workflow:financial-supervisor-report
workflow:financial-supervisor-report --has_state--> state:supervisor-fresh
workflow:financial-supervisor-report --has_state--> state:supervisor-stale
workflow:financial-supervisor-report --has_state--> state:supervisor-incomplete
```

«complete=false»، خطا، revision متفاوت یا کهنگی بیش از بازهٔ مجاز باید `UNKNOWN/NOT_VERIFIED` باشد، نه «سلامت مالی». حتی حالت تازه فقط دامنهٔ قواعد همان گزارش را نشان می‌دهد و حسابرسی رسمی نیست.

### ۳.۵ «آیا `cleared/paid` چک یا شناسهٔ صیادی یک مجوز/تأیید بیرونی است؟»

```text
workflow:receivable-cheque --guarded_by--> rule:cheque-assignment-open
workflow:payable-cheque --guarded_by--> rule:sayad-format
gap:FIN-GAP-01 --affects_domain--> domain:cash
gap:FIN-GAP-02 --affects_domain--> domain:cheques
```

نه. وضعیت وصول/پرداخت، برچسب دفتری همین SPA و شناسه صیادی فقط قالب ۱۶ رقمی است. وصول واقعی بانک/ثبت رسمی صیاد `NOT_VERIFIED` است.

### ۳.۶ «کدام حساب‌ها/دفاتر ممکن است دوبار بشمارند یا AR/AP را غلط نشان دهند؟»

```text
workflow:typed-core-posting --guarded_by--> rule:typed-idempotency
risk:R-FIN-DOUBLE-VOUCHER --affects_workflow--> workflow:typed-core-posting
risk:R-FIN-TRANSFER-DEST --affects_workflow--> workflow:typed-core-posting
risk:R-FIN-PARTY-BALANCE --affects_domain--> domain:accounting
```

backfill/workspace می‌تواند رویداد typed را دوباره در ledger بیاورد؛ transfer فقط طرف مبدأ را می‌زند؛ گزارش `partyBalances` هم همهٔ حساب‌ها را جمع می‌زند. ناظر نباید «سود/بدهی» را از این گزارش‌ها به‌عنوان حقیقت قطعی نقل کند.

### ۳.۷ «آیا صفحهٔ گزارشات واقعاً فقط‌خواندنی و بی‌اثر است؟»

```text
page:reports --supports_workflow--> workflow:reports
workflow:reports --guarded_by--> rule:payment-plan-writes
risk:R-FIN-PAYMENT-PLAN --affects_workflow--> workflow:reports
```

نه. تغییر درصد نقد/چک/ماه در بخش قرار پرداخت فوراً state مالی و localStorage را می‌نویسد و پیش‌بینی همهٔ فاکتورها را عوض می‌کند؛ بدون دکمه ذخیره/تأیید.

## 4. چه چیزی گراف نیست

- داده مشتری/حساب/سند واقعی نیست و هیچ عدد مالی زنده ندارد.
- به‌جای handler، دفتر مالی، یا سند حسابداری نیست و تصمیم امنیتی/مالی نمی‌گیرد.
- تمام ۲۳ ریسک و ۱۰ شکاف را به‌عنوان هشدار طراحی نگه می‌دارد؛ این‌ها مجوز BLOCK نیستند.
- بینش ایجنت‌ها فقط شکلیافته در همین گراف است؛ متن کامل ممیزی‌های مستقل در شاخه/گزارش تحویل باقی می‌ماند.

## 5. کیفیت و اعتبارسنجی

`validate_finance_graph.py` این موارد را چک می‌کند: یکتایی node/edge، نبود یال آویزان، شناخته‌بودن نوع یال، پوشش هر ۲۱ صفحه با جریان و route، تعداد ۸۱ مسیر و ۵۲ جدول migration، وجود شاهد برای هر workflow، صحت SHA-256/تعداد خطوط ۱۷۲ فایل manifest. اجرای فعلی: **PASS** (۲۸۶ گره، ۶۷۲ یال، ۳۰٬۲۵۲ خط).

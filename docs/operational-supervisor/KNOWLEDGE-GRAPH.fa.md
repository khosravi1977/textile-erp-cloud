# گراف دانش بخش عملیاتی — راهنمای ساختار و پرس‌وجو

> **نسخه:** `0.1.0`؛ **baseline:** `2f3b980ba26d60ae5da7f5918153390a29bbde1c`
> **فایل ماشین‌خوان:** [OPERATIONAL-KNOWLEDGE-GRAPH.json](OPERATIONAL-KNOWLEDGE-GRAPH.json)
> **سازنده:** [graph/build_knowledge_graph.py](graph/build_knowledge_graph.py) — **اعتبارسنج:** [graph/validate_knowledge_graph.py](graph/validate_knowledge_graph.py)

این گراف، مدل اجرایی جدید نیست. یک **حافظهٔ ساختاری خواندنی** است که می‌گوید کدام صفحه/route/تابع/جدول/وضعیت/قاعده/شکاف به هم مربوط‌اند و شاهد هر رابطه کجاست. جوجوی ناظر در مرحلهٔ بعد باید تصمیم‌های خود را از همین شناسه‌ها بسازد، نه از حدس زبانی.

## 1. تعداد و ترکیب

| نوع گره | تعداد | مثال |
|---|---:|---|
| `Module` | ۱ | `module:operational` |
| `Domain` | ۹ | `domain:offline`، `domain:finance-boundary` |
| `Page` | ۲۴ | ۲۱ تب + `page:login`، `page:loading-mobile`، `page:offline-pwa` |
| `Workflow` | ۲۷ | `workflow:W-E01`، `workflow:W-O02` |
| `Step` | ۵ | `step:salon:chelle_eligible` تا `step:salon:ready` |
| `State` | ۲۵ | ۱۶ ذخیره‌شده/تغییرپذیر + ۹ وضعیت مشتق |
| `Route` | ۶۷ | `route:/api/salon`، `route:/api/offline-salon/sync` |
| `Function` | ۲۳۴ | `function:salon`، `function:supervisorSalonState` |
| `Permission` | ۲۶ | ۱۹ منوی واقعی + ۷ دسترسی غیرمنویی |
| `Table` | ۶۴ | ۵۰ جدول سرور + ۱۴ جدول SQLite مرورگر |
| `Rule` | ۷۱ | ۷۰ قاعدهٔ کاتالوگ + `PILOT-EDIT-001` |
| `Evaluator` | ۲ | `evaluator:salon-state`، `evaluator:page-guide` |
| `ReasonCode` | ۱۳ | `FACTS_UNAVAILABLE`، `WARP_SHORTAGE` |
| `Gap` | ۵ | `gap:N-01` تا `gap:N-05` |
| `Risk` | ۸ | `risk:R-01` تا `risk:R-08` |
| **کل** | **۵۸۱** | **۱٬۰۶۲ یال** |

ضبط روایت‌محور و توضیح هر دامنه/ریسک/شکاف در [OPERATIONAL-360-VIEW.fa.md](OPERATIONAL-360-VIEW.fa.md) است.

## 2. قرارداد گره و یال

هر گره:

```json
{
  "id": "workflow:W-E01",
  "type": "Workflow",
  "label_fa": "ثبت طاقه تولید",
  "attrs": {
    "domain": "production",
    "kind": "write",
    "summary_fa": "…",
    "business_approval": "REVIEW_REQUIRED"
  }
}
```

هر یال:

```json
{
  "from": "workflow:W-E01",
  "type": "writes_table",
  "to": "table:server:machine_consumption",
  "certainty": "HIGH",
  "evidence": "…"
}
```

- `id`ها پایدار و نام‌فضادارند: `page:*`، `workflow:*`، `route:*`، `table:server:*`، `table:local:*`، `rule:*`، `state:stored:*`، `state:derived:*`، `risk:*`، `gap:*`.
- `edge.type` باید در `edge_types` تعریف شده باشد؛ از `requires_permission` و `uses_route` تا `reads_table`، `writes_table`، `transitions_to`، `emits_reason` و `affects_table`.
- `certainty` فقط سطح شاهد این رابطه است، نه مجوز کسب‌وکار. رابطه‌های استخراج‌شده از نقشهٔ فاز صفر ممکن است `HIGH` باشند ولی هنوز تصویب مدیر نداشته باشند.
- شناسهٔ پایلوت: `evaluator:salon-state` با `rule_set_version = jojo-guide-pilot-0.1.0`؛ شناسهٔ راهنمای صفحات: `evaluator:page-guide` با `jojo-page-guide-0.1.0`.
- ۸ قاعدهٔ فعال پایلوت: `E-001` .. `E-006`، `G-002`، `PILOT-EDIT-001`. سایر ۶۳ قاعده **فقط کاتالوگ/پیشنهاد**اند و نباید به کاربر طوری اعلام شوند که گویی کنترل زنده‌اند.
- `gap:N-*`ها عمداً در گراف می‌مانند تا ناظر در جای نامعلوم «نمی‌دانم» بگوید.

## 3. هفت پرس‌وجوی نمونه

### ۳.۱ «در تب سالن تولید چه مسیرها و گردش‌هایی وجود دارد؟»

```text
page:salon --uses_route--> route:/api/salon
page:salon --supports_workflow--> workflow:W-D03 | workflow:W-E01 | workflow:W-O03
page:salon --uses_route--> route:/api/offline-salon/coordination
```

نتیجه: کاربر نباید فقط به‌خاطر بازبودن تب «سالن»، «ثبت طاقه» را انجام‌شده بداند. مسیرهای آفلاین هم‌خانواده هستند ولی تعهد گردش را نباید قاتی کرد.

### ۳.۲ «جوجو الان واقعاً چه چیزی را زنده ارزیابی می‌کند؟»

```text
rule:* --active_in_pilot--> evaluator:salon-state
evaluator:salon-state --evaluates_workflow--> workflow:W-E01
```

نتیجه: ۸ شناسهٔ قاعده؛ فقط `W-E01` در حالت **ثبت طاقه جدید**؛ `PILOT-EDIT-001` صریحاً حالت ویرایش را `UNKNOWN` می‌کند. بقیهٔ صفحات از `evaluator:page-guide` توضیح ثابت می‌گیرند.

### ۳.۳ «برای ثبت طاقه چه چیزهایی باید هم‌زمان درست باشند؟»

```text
workflow:W-E01 --reads_table--> nakh_salon | chelle | chelle_formul | machine_formul | …
workflow:W-E01 --has_step--> step:salon:chelle_eligible → formula → warp_stock → weft_stock → ready
rule:E-001..E-006 --applies_to_domain--> domain:production
```

پاسخ طراحی‌شده: توالی گام‌ها از پاسخ زندهٔ سرور می‌آید (`flow_steps`)، نه از ترتیب ثابت UI. اگر دادهٔ یک گام نرسید، کل وضعیت `UNKNOWN` می‌شود؛ این با «کافی است / کامل است» یکی نیست.

### ۳.۴ «کدام snapshot ممکن است گمراه‌کننده باشد؟»

```text
risk:R-01 --affects_table--> table:server:machine_consumption
workflow:W-E01 --writes_table--> table:server:machine_consumption
```

`machine_consumption` snapshot مشتق است؛ در مسیر نخ سالن/انتقال پود rebuild نمی‌شود. ناظر باید برای «مانده قابل استفاده» از وضعیت زنده (`activeMachineStatus`، `readSalonMaterialStock`، `salonWeftStock`) بخواند یا snapshot را کهنه/تخمینی برچسب بزند.

### ۳.۵ «اگر پایان نشست آفلاین صادر شود، رزرو آزاد می‌شود؟»

```text
state:stored:offlineSession:closed
  ←belongs_to_workflow— workflow:W-O03
risk:R-04 --affects_workflow--> workflow:W-O03
risk:R-04 --affects_table--> table:server:offline_weft_reservations
```

نه. `pause/close/close_stale/close_all` رزرو یا کد را تغییر نمی‌دهند. `close_all` ممکن است با صف حل‌نشده 409 شود. جوجو نباید پایان نشست را با پایان شیفت یا آزادسازی قفل معادل کند.

### ۳.۶ «وضعیت‌های واقعی کدام‌اند و کجا ذخیره می‌شوند؟»

```text
table:server:loading_sessions --has_state--> state:stored:loading:active → completed/cancelled/expired
table:local:outbox --has_state--> state:stored:outbox:pending → sending → synced/rejected
table:server:offline_sync_receipts --has_state--> state:stored:receipt:synced/rejected
```

وضعیت‌های مشتق با پیشوند `state:derived:` از enum ذخیره‌شده جدا هستند: «چله فعال»، «قابل گره»، «نورد برگشته»، «طاقه در فاکتور/رزرو»، «پنجره دو چله اخیر» و «موجودی/قفل پود».

### ۳.۷ «آیا برای انتقال بین انبارها یا برگشت رسمی می‌توانم راهنمایی بدهم؟»

```text
module:operational --has_gap--> gap:N-01 | gap:N-03 | gap:N-04
```

نه با دانش فعلی. این سه قابلیت `NOT_VERIFIED`اند. پاسخ درست: «در نسخهٔ فعلی سندی با این نام نمی‌شناسم؛ لطفاً ...» و ارجاع به مسیر اصلاح واقعی، نه ساختن نام سند یا مرحلهٔ خیالی.

## 4. قواعد کیفیت و اعتبارسنجی

`validate_knowledge_graph.py` این موارد را بررسی می‌کند:

- یکتا بودن `id` گره‌ها و `(from,type,to)` یال‌ها؛
- نبود یال آویزان و نبود نوع یال خارج از legend؛
- تطابق تعداد گره‌ها با `counts` و با ترکیب انتظاری (۲۱ تب، ۶۷ route، ۶۴ جدول، ۲۷ گردش، ۷۱ قاعده، ۲۵ وضعیت، ۵ شکاف، ۸ ریسک)؛
- پوشش راهنمای صفحه برای هر ۲۱ تب؛ وجود route برای هر صفحه؛ تعریف مجوز برای هر route؛ دامنه برای هر قاعده؛
- وجود حداقل یک edge شاهد برای هر گردش؛ اتصال ruleهای پیاده‌شده به `evaluator:salon-state`؛
- صحت ۱۰۷ ردیف manifest: وجود فایل، SHA-256 و تعداد خطوط.

اجرای فعلی: **PASS** روی ۵۸۱ گره، ۱٬۰۶۲ یال و ۳۳٬۴۵۴ خط متن در ۱۰۷ فایل.

## 5. آنچه گراف نیست

- دادهٔ واقعی مشتری یا Production نیست؛ هیچ ردیف/نام/مقدار واقعی در آن نیست.
- جایگزین handler یا منبع حقیقت نیست؛ خواندن زنده با نشست/tenant همان لحظه لازم است.
- مجوز تصویب قواعد، Controller یا BLOCK نیست.
- ثابت نیست: هر تغییر کد باید `baseline` را عوض کند، manifest را دوباره بسازد، تست‌های گراف را اجرا کند و نسخهٔ بعدی را تصویب کند.

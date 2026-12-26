# گراف دانش بخش عملیاتی — راهنمای ساختار و پرس‌وجو

> **نسخه:** `0.16.0`؛ **baseline ممیزی:** `2f3b980ba26d60ae5da7f5918153390a29bbde1c`؛ **شاخهٔ اجرا:** `feat/jojo-initial-coach` بر پایهٔ `27dddae6e2ad3925e7573493a9b4f13e70167d3f`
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
| `Step` | ۳۱ | گام‌های سالن، چله، گره، نخ سالن، ضایعات، فرمول و فاکتور خروج (۵+۴+۴+۵+۴+۴+۵) |
| `State` | ۲۵ | ۱۶ ذخیره‌شده/تغییرپذیر + ۹ وضعیت مشتق |
| `Route` | ۶۸ | `route:/api/salon`، `route:/api/operational-supervisor/evaluate` |
| `Function` | ۲۴۴ | `function:salon`، `function:supervisorEvaluate` |
| `Permission` | ۲۶ | ۱۹ منوی واقعی + ۷ دسترسی غیرمنویی |
| `Table` | ۶۴ | ۵۰ جدول سرور + ۱۴ جدول SQLite مرورگر |
| `Rule` | ۷۱ | ۷۰ قاعدهٔ کاتالوگ + `PILOT-EDIT-001` |
| `Evaluator` | ۱۱ | ۱۶ ارزیاب زنده + `evaluator:page-guide`؛ افزوده: `evaluator:coach-waste`، `evaluator:coach-formula`، `evaluator:coach-outbound`، `evaluator:coach-yarn-in`، `evaluator:coach-yarn-out`، `evaluator:coach-empty-beam`، `evaluator:coach-expense`، `evaluator:coach-spare-part`، `evaluator:coach-machinery-service`، `evaluator:coach-misc-movement`، `evaluator:coach-user`، `evaluator:coach-initial` |
| `ReasonCode` | ۳۹ | `FACTS_UNAVAILABLE`، `WARP_SHORTAGE`، `OPEN_BEAM_MISSING`، `INVALID_WASTE_TYPE` |
| `Gap` | ۵ | `gap:N-01` تا `gap:N-05` |
| `Risk` | ۸ | `risk:R-01` تا `risk:R-08` |
| **کل** | **۷۶۳** | **۱٬۳۰۴ یال** |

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
- ارزیاب زندهٔ سالن: `evaluator:salon-state` با `rule_set_version = jojo-guide-pilot-0.1.0` و `surface = salon`؛ راهنمای صفحات: `evaluator:page-guide` با `jojo-page-guide-0.1.0`.
- شش مربی زندهٔ `jojo-coach-0.1.0` با `mode = coach-readonly` (همه روی یک `POST /api/operational-supervisor/evaluate`):
  `coach-chel` (`chelle`, `W-B02`)، `coach-gere` (`gere`, `W-C01`)، `coach-weft` (`nakh-salon`, `W-D01`)، `coach-waste` (`waste`, `W-E02`, صفحهٔ `consumption`)، `coach-formula` (`formulas`, `W-E03`) و `coach-outbound` (`out-invoice`, `W-I01`). سالن (`salon`, `W-E01`) با `evaluator:salon-state` و نسخهٔ `jojo-guide-pilot-0.1.0` هم از همین endpoint ارزیابی می‌شود.
- ۳۶ شناسهٔ قاعدهٔ فعال در مجموع شانزده ارزیاب: ۸ قاعدهٔ پایلوت سالن (`E-001..E-006`, `G-002`, `PILOT-EDIT-001`) + `B-001..B-003`, `B-008`, `C-001`, `C-002`, `D-001..D-004`, `D-008`, `E-008`, `E-011`, `I-001..I-004`، `A-001..A-005`، `B-006`، `B-007`، `F-002`، `F-003` (با هم‌پوشانی‌ها). ۷۷ یال `active_in_pilot` وضعیت فعال‌بودن هر قاعده را به تفکیک ارزیاب ثبت می‌کند. سایر قواعد **فقط کاتالوگ/پیشنهاد**اند.
- `gap:N-*`ها عمداً در گراف می‌مانند تا ناظر در جای نامعلوم «نمی‌دانم» بگوید.

## 3. هفت پرس‌وجوی نمونه

### ۳.۱ «در تب سالن تولید چه مسیرها و گردش‌هایی وجود دارد؟»

```text
page:salon --uses_route--> route:/api/salon
page:salon --supports_workflow--> workflow:W-D03 | workflow:W-E01 | workflow:W-O03
page:salon --uses_route--> route:/api/offline-salon/coordination
```

نتیجه: کاربر نباید فقط به‌خاطر بازبودن تب «سالن»، «ثبت طاقه» را انجام‌شده بداند. مسیرهای آفلاین هم‌خانواده هستند ولی تعهد گردش را نباید قاتی کرد.

### ۳.۲ «جوجو الان واقعاً چه چیزی را زنشانزده ارزیابی می‌کند؟»

```text
page:chelle --offered_by--> evaluator:coach-chel --evaluates_workflow--> workflow:W-B02
page:gere --offered_by--> evaluator:coach-gere --evaluates_workflow--> workflow:W-C01
page:nakh-salon --offered_by--> evaluator:coach-weft --evaluates_workflow--> workflow:W-D01
page:salon --offered_by--> evaluator:salon-state --evaluates_workflow--> workflow:W-E01
page:consumption --offered_by--> evaluator:coach-waste --evaluates_workflow--> workflow:W-E02
page:formulas --offered_by--> evaluator:coach-formula --evaluates_workflow--> workflow:W-E03
page:out-invoice --offered_by--> evaluator:coach-outbound --evaluates_workflow--> workflow:W-I01
```

نتیجه: شانزده سطح/شانزده ارزیاب زنده (+۱ راهنمای صفحه)/۶۷ گام در گراف؛ هر ارزیاب فقط قاعده‌های `active_in_pilot` خودش را اجرا می‌کند. نه سطح (همه به‌جز فرمول) در حالت ویرایش با `PILOT-EDIT-001` صریحاً `UNKNOWN` می‌دهند؛ فرمول ویرایش را با همان قاعده‌های درصد/scope بررسی می‌کند. ۵ تب دیگر از `evaluator:page-guide` توضیح ثابت می‌گیرند.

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
- تطابق تعداد گره‌ها با `counts` و با ترکیب انتظاری (۲۱ تب، ۶۸ route، ۶۴ جدول، ۲۷ گردش، ۷۱ قاعده، ۲۵ وضعیت، ۶۷ گام، ۱۷ ارزیاب، ۵ شکاف، ۸ ریسک)؛
- پوشش راهنمای صفحه برای هر ۲۱ تب؛ وجود route برای هر صفحه؛ تعریف مجوز برای هر route؛ دامنه برای هر قاعده؛
- وجود حداقل یک edge شاهد برای هر گردش؛ اتصال ruleهای پیاده‌شده به ارزیاب‌های متناظر؛ ارائهٔ هر شانزده ارزیاب زنده از صفحهٔ مربوط؛
- صحت ۱۲۹ ردیف manifest: وجود فایل، SHA-256 و تعداد خطوط.

اجرای فعلی: **PASS** روی ۷۶۳ گره، ۱٬۳۰۴ یال و ۴۱٬۳۷۷ خط متن در ۱۲۹ فایل.

## 5. آنچه گراف نیست

- دادهٔ واقعی مشتری یا Production نیست؛ هیچ ردیف/نام/مقدار واقعی در آن نیست.
- جایگزین handler یا منبع حقیقت نیست؛ خواندن زنده با نشست/tenant همان لحظه لازم است.
- مجوز تصویب قواعد، Controller یا BLOCK نیست.
- ثابت نیست: هر تغییر کد باید `baseline` را عوض کند، manifest را دوباره بسازد، تست‌های گراف را اجرا کند و نسخهٔ بعدی را تصویب کند.

# فاز ۲ (B0/B1) — مربی گراف‌محور جوجو (فقط‌خواندنی)

> **یادداشت نسخه:** این سند snapshot چهار سطح اولیهٔ B0/B1 است (گراف `0.2.0`). گسترش بعدی به هفت سطح، گراف `0.3.0` و ۳۱ گام در [PHASE-3-COMPLETE-COACH.fa.md](PHASE-3-COMPLETE-COACH.fa.md) ثبت شده است.
> **به‌روزرسانی وضعیت:** این سند تاریخی است و بندهای «هنوز نیست» آن مربوط به زمان همین snapshot است. وضعیت امروز را از بخش ۱۲ [PROJECT-STATUS.fa.md](PROJECT-STATUS.fa.md) بخوانید: گراف `0.21.0`، ۱۶ سطح زنده، ویرایش/حذف‌آگاه، ۵ تب اطلاعاتی، مربی محلی بارگیری/اسکن، حافظه/outcome محلی، Q&A قطعی فارسی و مربی محلی Outbox پیاده شده‌اند؛ LLM اختیاری فعال نیست و Controller/BLOCK فقط با سیاست صریح کسب‌وکار ممکن است.
> **شاخه:** `feat/jojo-graph-coach` از `origin/main = cbfcbede9aae036e5829f851b05380bc6b726bbe`
> **گراف:** `0.2.0`؛ **وضعیت:** کد + UI + آزمون‌ها؛ **خط سرخ:** بدون نوشتن، BLOCK جدید، migration یا LLM.

## 1. چه چیزی اضافه شد؟

### ۱.۱ موتور گراف داخلی

- `operational_cycle_go/internal/supervisorgraph/graph.go` گراف `0.2.0` را با `go:embed` بارگذاری می‌کند و بین ارزیاب‌ها، صفحه‌ها، workflowها، گام‌ها و قاعده‌های فعال index می‌سازد.
- `operational_knowledge_graph.json` نسخهٔ embedشدهٔ `docs/operational-supervisor/OPERATIONAL-KNOWLEDGE-GRAPH.json` است؛ تست، یکسانی بایت‌به‌بایت و نسخه/تعداد گره‌ها را می‌سنجد.
- APIهای `page-guide` و `evaluate` حالا `graph_version` را برمی‌گردانند؛ `page-guide` همچنین `workflow_ids` گراف را دارد.
- گام‌ها و قاعده‌های فعال هر ارزیاب از گراف خوانده می‌شوند. گراف `0.2.0`: ۶۱۶ گره، ۱٬۱۲۲ یال، ۵ ارزیاب، ۱۸ گام، ۱۹ شناسهٔ قاعدهٔ فعال در چهار ارزیاب، ۲۷ کد دلیل.

### ۱.۲ API جدید ارزیابی زنده

```text
POST /api/operational-supervisor/evaluate
content-type: application/json

{"surface":"chelle|gere|nakh-salon|salon","draft":{...}}
```

- پشت `requireAuth` است؛ handler با `supervisorCanAccessTab` اجازهٔ همان منوی واقعی را می‌سنجد.
- سطح‌های مجاز از گراف می‌آیند (`Evaluator.surface`)؛ سطح ناشناخته ۴۰۴، بدون نشست ۴۰۱، بدون دسترسی ۴۰۳، method نامعتبر ۴۰۵.
- این endpoint **فقط محاسبه** است: سند/موجودی/رزرو/lease/وضعیت نمی‌نویسد. تست‌ها شمارش ردیف‌ها/قاعده‌ها را قبل و بعد بررسی می‌کنند.
- پاسخ شامل `graph_version`, `evaluator_id`, `workflow_id`, `rule_set_version`, `mode`, `as_of`, `flow_steps`, `findings` است. هر finding دارای `rule_id`, `reason_code`, `decision`, `message_fa`, در صورت وجود `numbers`/`next_action` و `explain_path` گرافی است.
- `/api/operational-supervisor/salon-state` برای سازگاری با پایلوت قبلی حفظ شده است.

### ۱.۳ چهار ارزیاب زنده

| سطح | ارزیاب | workflow | گام‌های گراف | نمونه‌یافته‌ها |
|---|---|---|---|---|
| `chelle` | `evaluator:coach-chel` | `W-B02` | ۴ | `E-002` اطلاعات ناقص/پایه نامعتبر، `B-003` شماره تکراری، `B-001` نبود خروج باز نورد، `B-002` نبود ارسال/کسری نخ، `G-002` UNKNOWN |
| `gere` | `evaluator:coach-gere` | `W-C01` | ۴ | `E-002` اطلاعات ناقص/چله یا گره‌زن نامعتبر، `C-001` چله فعال روی ماشین دیگر، `B-008` سابقهٔ گره روی ماشین دیگر، `C-002` تکرار همان ماشین (WARN) |
| `nakh-salon` | `evaluator:coach-weft` | `W-D01` | ۵ | `E-002` اطلاعات ناقص، `D-001` چله فعال نبودن، `D-002` اختلاف مالک (WARN/تأیید)، `D-008` مالک/نخ نامعتبر، `D-003` کمبود انبار/مانده، `D-004` تعارض رزرو آفلاین |
| `salon` | `evaluator:salon-state` | `W-E01` | ۵ | قواعد قبلی `E-001..E-006`, `G-002`, `PILOT-EDIT-001` از طریق endpoint جدید هم در دسترس‌اند |

در هر چهار سطح، حالت ویرایش با `PILOT-EDIT-001` و تصمیم `UNKNOWN` صریح است؛ هیچ ادعای اعتبارسنجی زنده برای edit/delete وجود ندارد. اعتبارسنجی نهایی و نوشتن همچنان فقط در handlerهای اصلی است.

### ۱.۴ اتصال UI

- `CrudPage` (برای چله/گره/نخ سالن) پیش‌نویس نرمال‌شده را از طریق `draftFromCrudForm` در `jojoBridge.js` تولید می‌کند؛ شناسه‌های خالی به `0`، رشته‌ها حفظ می‌شوند.
- `JoJoPilot` برای چهار سطح از `POST /evaluate` با surface و draft استفاده می‌کند؛ پاسخ live را با عنوان مخصوص همان سطح، گام‌های گراف، جزئیات یافته و `explain_path` نشان می‌دهد.
- draft سالن همان مسیر قبلی + `surface:"salon"` را دارد؛ گارد `context.surface === tab` جلوی اعمال draft یک تب روی تب دیگر را می‌گیرد.
- راهنمای ثابت ۲۱ صفحه همچنان با `page-guide` کار می‌کند؛ ۱۷ سطح دیگر ارزیاب زنده ندارند.

## 2. مرزها و چیزهایی که هنوز نیست

- هیچ endpoint نوشتنی، submit خودکار، auto-fix، `BLOCK`، migration یا تغییر schema اضافه نشد.
- `ALLOW` همچنان فقط توصیه‌ای است: «از دید این قواعد مانعی دیده نشد»؛ مجوز ثبت نیست.
- ارزیابی زنده فقط برای چهار سطح بالا در حالت **ثبت جدید** است؛ ویرایش/حذف، ضایعات واقعی، فرمول، فاکتور خروج، آفلاین/Outbox، اطلاعات پایه و کاربران هنوز راهنمای ثابت/UNKNOWN دارند.
- حافظهٔ پایدار، outcome log، یادگیری خودکار، LLM/گفت‌وگوی آزاد و eventهای after_save/مربی‌گری فعال در این فاز نیست.
- راهنمای صفحه برای ۱۷ سطح دیگر ادعای وضعیت زنده نمی‌کند.
- بعضی خوانش‌های ارزیاب از helperهای مشترک خواندنی استفاده می‌کنند؛ بررسی تعارض رزرو پود در `evaluate` در tx فقط‌خواندنی است. هیچ کد نوشتنی فراخوانی نمی‌شود و تست‌های افزایش ردیف‌ها سبزند؛ سخت‌گیری همهٔ fact queries در یک tx واحد برای فاز بعد باقی است.

## 3. فایل‌های محل تغییر

- `operational_cycle_go/internal/supervisorgraph/graph.go`
- `operational_cycle_go/internal/supervisorgraph/graph_test.go`
- `operational_cycle_go/internal/supervisorgraph/operational_knowledge_graph.json`
- `operational_cycle_go/cmd/server/supervisor_coach.go`
- `operational_cycle_go/cmd/server/supervisor_coach_test.go`
- `operational_cycle_go/cmd/server/supervisor.go` (فیلدهای گراف/مسیر توضیح در قرارداد پاسخ)
- `operational_cycle_go/cmd/server/supervisor_pages.go` (graph_version/workflow_ids و توضیح مربی زنده در راهنمای صفحه‌ها)
- `operational_cycle_go/cmd/server/supervisor_pages_test.go`
- `operational_cycle_go/cmd/server/main.go` (route جدید)
- `operational_cycle_go/web/src/App.jsx` (اتصال پیش‌نویس `CrudPage` و context به جوجو)
- `operational_cycle_go/web/src/jojoBridge.js`
- `operational_cycle_go/web/src/JoJoPilot.jsx`
- `docs/operational-supervisor/graph/build_knowledge_graph.py` (گراف 0.2.0/ارزیاب‌ها/گام‌ها)
- `docs/operational-supervisor/graph/validate_knowledge_graph.py`
- `docs/operational-supervisor/OPERATIONAL-KNOWLEDGE-GRAPH.json`، schema، manifest و اسناد مرتبط

## 4. اعتبارسنجی

- `go test ./internal/supervisorgraph -count=1`: PASS.
- `go test ./cmd/server -run TestSupervisor -count=1`: PASS (تست‌های سالن قبلی + ۸ تست جدید coach/graph/permission).
- `go test ./... -count=1` و `go vet ./...`: PASS.
- `npm run build` در `operational_cycle_go/web`: PASS (خروجی در پایان CI/build ثبت می‌شود).
- `python docs/operational-supervisor/graph/validate_knowledge_graph.py`: PASS (۶۱۶ گره، ۱٬۱۲۲ یال، ۱۰۹ فایل/۳۴٬۳۳۵ خط).
- JSON Schema و بررسی جدول‌های Markdown/link: PASS.
- `bash fw.sh verify`: PASS.

آزمون‌های جدید شامل: ALLOW خواندنی و بدون تغییر ردیف برای هر مسیر آماده؛ کمبود و پیام عددی؛ نبود خروج باز/کسری نخ/شماره تکراری؛ سابقهٔ گره ماشین دیگر و تکرار همان ماشین؛ اختلاف مالک؛ تعارض رزرو آفلاین؛ `UNKNOWN` حالت ویرایش؛ ۴۰۱/۴۰۳/۴۰۴/۴۰۵ و draft نامعتبر؛ و metadata گراف برای پاسخ `/evaluate` سالن هستند.

## 5. Rollback

- هیچ migration/DB dependency ندارد؛ `git revert` همین PR کافی است.
- می‌توان با feature flag/برگرداندن `JoJoPilot` به `salon-state` یا `page-guide` موقتاً UI را به رفتار قبل برگرداند؛ endpointهای خواندنی جدید هیچ side effect ندارند.
- گراف embedشده از docs بازتولید می‌شود و در صورت drift، تست گراف fail می‌شود.

# نقشهٔ راه پیاده‌سازی JOJO — از کشف به GUIDE و سپس CONTROLLER

> نسخهٔ طراحی ۰٫۱ — ۱۴۰۵/۱۰/۰۴؛ baseline `2358cc1fd0a047301fa12b32226f8b43306317d2`.
> **وضعیت اجرا (مرجع امروز):** این سند نقشهٔ راه اولیه است و اجرا بسیار جلوتر رفته است؛ وضعیت دقیق و محدودیت‌ها را از بخش ۱۲ سند [PROJECT-STATUS.fa.md](PROJECT-STATUS.fa.md) و بخش «وضعیت کنونی» همین سند بخوانید. طبق خط سرخ، هنوز هیچ Controller/BLOCK، نوشتن خودکار یا LLM فعالی وجود ندارد.
> **آواتار جوجو** پس از پایهٔ داده/قاعده ساخته شد؛ امروز ۱۶ سطح ارزیاب زنده و ۵ تب مدیریتی دارای ارزیابی اطلاعاتی‌اند.

## وضعیت کنونی — به‌روزرسانی مرجع

مرجع: بخش ۱۲ سند [PROJECT-STATUS.fa.md](PROJECT-STATUS.fa.md) (۲۶ دسامبر ۲۰۲۶). این بخش تصویر امروز است؛ بخش‌های بعدی ترتیب و دروازه‌های تصمیم طراحی اولیه را حفظ می‌کنند.

- **پیاده‌شده:** گراف `0.21.0` (۷۷۶ گره، ۱٬۳۰۹ یال، ۶۷ گام، ۱۷ ارزیاب)؛ ۱۶ سطح ارزیاب زندهٔ فقط‌خواندنی: `chelle`, `gere`, `nakh-salon`, `salon`, `consumption` (waste), `formulas`, `out-invoice`, `nakh-vor`, `yarn-out`, `empty-beam-out`, `expenses`, `spare-parts`, `machinery-services`, `v-kh-moto`, `users`, `initial`.
- **ویرایش/حذف:** همهٔ فرم‌های دارای ویرایش، ویرایش‌آگاه‌اند و هر ۱۶ سطح پیش‌بررسی حذف فقط‌خواندنی دارند؛ ویرایش `users` پشتیبانی نمی‌شود و `UNKNOWN` است. حذف واقعی فقط پس از تأیید صریح کاربر و اعتبارسنجی نهایی handler است.
- **۵ تب مدیریتی:** `dashboard`, `advisor`, `reports`, `database`, `offline-salon` فقط ارزیابی اطلاعاتی دارند (`mode=informational`, `live_state=UNKNOWN`, گام‌های `info`) و **هیچ عدد زنده‌ای نمی‌سازند**.
- **بارگیری/اسکن موبایل:** مربی محلی و فقط‌خواندنی از پاسخ واقعی `GET /loading/<token>`؛ scanned/remaining/pending، انقضا و خطا `UNKNOWN`؛ بدون confirm/submit خودکار؛ پوشش زندهٔ کامل اسکن ادعا نمی‌شود.
- **حافظه و Q&A:** حافظهٔ ارزیابی/outcome در localStorage namespace‌شده با نام کاربر (پاک‌شدن در logout؛ فقط status/workflow/graph/as-of/action/time)؛ Q&A قطعی فارسی روی گراف؛ مربی محلی Outbox در PWA مستقل. دامنهٔ آفلاین همچنان فقط `production_roll` است.
- **همچنان باز:** LLM اختیاری فعال نیست؛ Controller/BLOCK به‌دلیل نبود سیاست صریح کسب‌وکار پیاده نشده است. هر کنترل آینده فقط در Backend و با تصویب مستقل.

## 0. دروازه‌ها — چیزی که قبل از هر کد باید امضا شود

| دروازه | خروجی قابل تصمیم | شرط عبور | اگر عبور نکند |
|---|---|---|---|
| G0 — تأیید مدل | `MASTER-WORKFLOW-MAP`, `WORKFLOW-DEPENDENCIES`, `OPERATIONAL-STATES` | صاحب عملیات نام واقعی/اسم مصوب هر مرحله، وابستگی‌ها و تناقض‌ها را تأیید کند؛ UNCERTAINها یا حذف یا به pilot منتقل شوند | فقط کشف/مصاحبه ادامه دارد؛ پیاده‌سازی متوقف |
| G1 — تأیید قواعد پایلوت | ruleهای v1 با ID/نسخه/شرط/پیام/درجه تصمیم | هر rule: شاهد، تست، مسئول، مجوز تغییر | GUIDE خواندنی هم ساخته نمی‌شود |
| G2 — انتخاب پایلوت و طراحی فایل‌ها | یک/دو صفحهٔ پایلوت، فهرست دقیق فایل‌های مجاز، feature flag | امضای فنی/مالک؛ no new dep | توقف |
| G3 — کنترل در Backend | فقط ruleهای CONTROLER مصوب | UI و API جدا؛ تست منفی + تحلیل اثر + rollback | صرفاً GUIDE؛ هیچ BLOCK جدید |
| G4 — شروع حداقل Production rollout | release plan و پایش | CI + بازبینی diff + داده آزمایشی/نمونه‌سازی نه Production واقعی | توقف |

**نکته:** تست‌های فعلی code firewall و CI حاصل ممیزی نیستند؛ سبز بودن آن‌ها مجوز عبور از G0 نیست.

## 1. ترتیب کار (همان ترتیب مورد توافق)

| ترتیب | فاز | هدف | خروجی اصلی | چرا این ترتیب |
|---|---|---|---|---|
| ۱ | Phase 0 — شناخت | همین اسناد | نقشه‌ها، استثناها، شاهدها | بدون شناخت، جوجو از واقعیت کور است |
| ۲ | اعتبارسنجی دانشی | تطبیق با مدیر/اپراتور | تصویر مصوب گردش‌ها + سؤال‌های باز | تفکیک انتظار از واقعیت |
| ۳ | مغز جوجو | Facts + Rule Engine + Workflow Awareness | evaluator/read-model/قواعد نسخه‌دار | وضعیت باید از سند واقعی بیاید |
| ۴ | آواتار و UI | پنل کوچک، پیام، چک‌لیست، هدایت | React UI + context adapter + preserve draft | رابط پس از پایهٔ درست |
| ۵ | Controller | اجرای BLOCK قطعی در Backend | handler gates tested | آخرین مرحله، حساس‌ترین |

## 2. انتخاب پایلوت (پیشنهاد برای G2)

### ۲.۱ پایلوت اول: «ورود چله تا گره»

این مسیر عیناً مثال مدیر است و بیشترین ارزش آموزشی را دارد: خروج نخ، نورد خالی، ثبت چله، شرط ظاهر شدن در گره. جوجو در «خروج نخ»، «خروج نورد خالی»، «ورود چله» و «گره» وضعیت واقعی اسناد را توضیح می‌دهد؛ نه محاسبهٔ اختراعی.

**سناریوهای پذیرش:**

- موجودی نخ برای خروج کافی نیست → `GUIDE` با مانده/نیاز/کسری.
- نورد خالی و چله‌پیچ انتخاب شده‌اند ولی خروج باز وجود ندارد → `GUIDE` به خروج نورد.
- چلهٔ ثبت‌شده در فهرست گره نیست → علت از `gereAvailableQuery`: فعال/دارای سابقهٔ گره؛ مسیر درست.
- چلهٔ قابل گره → هدایت به «گره» با شماره‌ها؛ فرم قبلی حفظ شود.
- خطای fetch → UNKNOWN؛ برچسب «هیچ چله‌ای قابل گره نیست» ساخته نشود.

### ۲.۲ پایلوت دوم: «ثبت طاقهٔ سالن»

چون بیشترین قواعد و اثر موجودی را دارد و از نظر ایمنی باید بعد از پایهٔ شاهدها وارد شود. در v1 فقط GUIDE خواندنی؛ BACKEND فعلی همان اعتبارسنجی‌ها را انجام می‌دهد. gateهای جدید کنترلر در این پایلوت نه!!

- چلهٔ فعال یا دو چلهٔ اخیر؛ وزن/متراژ/کالا؛
- کمبود تار/پود، رزرو آفلاین، قفل دیگری؛
- فرمول configured/تأیید جدید؛
- error code‌های واقعی handler: «چله روی ماشین فعال نیست»، «مواد کافی نیست»، «جمع درصد باید ۱۰۰ باشد».

### ۲.۳ پایلوت سوم: «آفلاین» — مربی محلی Outbox پیاده شده است

**وضعیت:** مربی محلی و فقط‌خواندنی Outbox/sync در PWA مستقل پیاده شده است؛ از شمارش‌های محلی pending/sending/rejected/synced و کهنگی snapshot استفاده می‌کند و وضعیت زندهٔ سرور را ادعا نمی‌کند. دامنهٔ آفلاین همچنان فقط ثبت `production_roll` است و خروج/فاکتور/بارگیری آفلاین نیست.

جوجو باید در PWA محلی حداقل یک نشانگر «در صف» و `UNKNOWN` در نبود snapshot بدهد. مسیر کامل `offline` را بدون تغییر موتور sync فعلی انجام بده. هیچ نوشتن/حذف/آزادسازی رزرو اضافه نکن.

## 3. معماری پیشنهادی پیاده‌سازی

### ۳.۱ Backend (Go، همان سرویس عملیاتی)

ساختار پیشنهادی اولیه (این نام‌ها Proposed بودند؛ امروز پیاده‌سازی در `cmd/server/supervisor*.go`، `internal/supervisorgraph` و کامپوننت‌های `JoJoPilot.jsx`/`jojoBridge.js` قرار دارد):

```text
operational_cycle_go/cmd/server/
  supervisor_rules.go        # rule metadata/نسخه، pure evaluation، matrix deterministic
  supervisor_facts.go        # read-only queries با helperهای موجود
  supervisor_handlers.go     # endpoint read-only/feature flag
  supervisor_*_test.go       # unit/contract/regression
```

مزیت این است که helperهای حساس (`warehouseYarnBalance`, `readSalonMaterialStock`, `resolveChelleFormula`, `productionChelleInfo`, `gereAvailableQuery`) فعلاً در package main هستند و استفادهٔ مستقیم از همان helper از **دریف‌شدن دوبارهٔ فرمول‌ها** جلوگیری می‌کند. اگر بعداً package جدا شد، باید زیرساخت تست/دسترسی‌اش بازمهندسی شود؛ در v1 overengineering نکن.

اجزای منطقی:

1. **Context builder** — `tenant/session` از middleware، `tab/operation/doc id`، اختیاری draft؛ permission را از نشست می‌سنجد.
2. **Facts** — خروجی هر fact با شکل یکسان:

   ```json
   {"key":"weft_available_kg","value":2.5,"source":"salon_weft_balances","as_of":"...","stale":false,"error":null}
   ```

   خطا → `value=null` و `error`؛ نه 0. برای هر fact کلیدهای ابعاد (tenant، مالک، ماشین، چله، هم‌بافت، نخ) را نگه دار.
3. **Pure Rule evaluator** — ورودی facts + rule defs؛ خروجی `decision`, `rule_id/version`, `reason_code`, `numbers`, `evidence_keys`, `next_action`. هیچ SQL/HTTP در آن نباشد تا قابل تست باشد.
4. **Query adapter** — endpointی read-only برای UI. اگر GET استفاده می‌شود draft را در query نگذار (طول/لاگ)؛ اگر POST، هیچ side effect نداشته باشد و با همان session/CSRF/CORS موجود امن بماند. **پیاده‌شده:** `POST /api/operational-supervisor/evaluate` برای ۱۶ سطح زنده و `GET /api/operational-supervisor/page-guide` (از جمله `mode=informational`) وجود دارند و فقط‌خواندنی‌اند.
5. **Controller seam** — برای ruleهای آینده: Evaluator همان تابع pure داخل handler نوشتن هم صدا زده می‌شود؛ پس TOCTOU با خواندن UI از بین نمی‌رود. **فعلاً اضافه نشده است** تا سیاست صریح/rule مصوب و تست داشته باشیم.

### ۳.۲ Frontend (React عملیاتی) — ساختار پیشنهادی اولیه

```text
operational_cycle_go/web/src/
  JoJoAvatar.jsx / JoJoPanel.jsx       # proposed
  jojoContext.js                    # mapping tab/operation/draft → evaluate request
  jojoDraftStore.js                 # proposed in-memory draft preservation
  jojoApi.js                        # read-only evaluate GET/POST
```

مکانیزم دسترسی به tab: `App` باید یک callback پایدار `onNavigate({tab, context})` به JoJo بدهد؛ `setTab` فعلی را بشکند/URL routing جدید نساز مگر در طراحی G2 تصویب شود. حفظ draft در `useState` بالا (App) یا `sessionStorage` با کلید tenant/user/tab/doc، همراه با version/dirty. کاربر باید بداند پیش‌نویس محلی است.

**وضعیت امروز:** این مسئولیت‌ها در `web/src/JoJoPilot.jsx`، `web/src/jojoBridge.js`، `web/src/App.jsx` و برای مربی بارگیری/اسکن در `web/src/jojoScanCoach.js` پیاده شده‌اند.

### ۳.۳ Feature flag و no side effect

- `JOJO_MODE=off|guide|controller` (مقادیر نام پیشنهادی)؛ default `off` تا تصویب/آزمون. در v1 فقط `off|guide`.
- UI آواتار اگر off باشد، DOM/bundle قابل مشاهده نباشد یا حداقل هیچ درخواستی نمی‌فرستد؛ kill switch فوری.
- Evaluator هرگز handlerهای نوشتن را صدا نمی‌زند؛ هیچ `POST /api/salon`، هیچ `DELETE`، هیچ `UPDATE` توسط جوجو.
- هیچ migration/جدول جدید در v1 لازم نیست. اگر rule metadata در DB لازم شد، فقط بعد از G2 با migration افزایشی/بازگشت‌پذیر.
- هیچ secret/کلید/سرویس LLM جدید لازم نیست. LLM در v1 دخیل نیست؛ بعداً (اختیاری) فقط بازنویسی متن پس از verdict deterministic، با privacy contract Viora.

## 4. قرارداد دادهٔ پیشنهادی

**Read model endpoint (Proposed).** `EvaluateOperationalState` با context:

```json
{
  "tab": "salon",
  "operation": "production_roll.create",
  "editing_id": null,
  "draft": {},
  "client_snapshot_at": null
}
```

**Result (Proposed):**

```json
{
  "evaluation_id": "uuid",
  "as_of": "...",
  "rule_set_version": "0.1.0",
  "mode": "guide",
  "global_status": "GUIDE",
  "steps": [{"key":"chelle","state":"done","evidence_ref":"gere:42"}],
  "findings": [{"rule_id":"E-005","decision":"GUIDE","reason_code":"WARP_SHORTAGE","message":"...","numbers":{"required":4,"available":2.5,"unit":"kg"},"evidence_ref":"..."}],
  "next_action": {"tab":"salon","focus":"weight","label":"بازبینی وزن"},
  "unknown": []
}
```

- `evaluation_id` فقط trace است، نه اثبات انجام عملیات.
- UI نباید چند finding با یک علت را به کاربر متعدد نشان دهد؛ priority: `BLOCK` (فقط backend/approved) > `UNKNOWN`> `WARN` > `GUIDE` > `ALLOW`.
- `ALLOW` جوجو هیچ‌وقت جای handler را نمی‌گیرد؛ فقط «از دید قواعد فعلی موردی ندیدم» یعنی حداکثر مجوز دسترسی موجود.
- «تکمیل‌شده»ها باید در هر بار خواندن از اسناد بازمحاسبه شوند؛ cache فقط با `as_of` قابل نمایش به‌عنوان شاهد قبلی.

## 5. برنامهٔ گام‌به‌گام

### فاز ۱ — انجماد دانش و approval (پس از این گزارش)

**ورودی:** این ده سند. **فعالیت:** جلسهٔ ۹۰–۱۲۰ دقیقه‌ای با مدیر عملیات/نمونهٔ اپراتور برای تصویب/اصلاح:

- نام واقعی مراحل و مثال‌های واقعی هر کشف؛
- تأیید یا رد N-01..N-05؛
- تصمیم دربارهٔ G4–G6 (شیفت، ماشین/اپراتور، چند مالک/هم‌باف)؛
- قواعد پایلوت و سیاست‌های موارد «وارد کنترل نمی‌شود»؛
- امضای G0/G1/G2.

**خروجی:** صورت‌جلسه/PR review با rule IDهای تصویب‌شده و محدودهٔ فایل. **کد: صفر.**

### فاز ۲ — مغز پایه (Backend)

1. تست‌های قرارداد read-model برای Facts با fixture آزمایشگاهی، بدون داده Production.
2. reuse helperهای موجود؛ **هرگز فرمول دوم ننویس**:
   - موجودی نخ انبار از `warehouseYarnBalance`;
   - تار/پود از `readSalonMaterialStock`/`salonWeftBalances`;
   - چله eligible از `gereAvailableQuery`;
   - فرمول از `resolveChelleFormula`;
   - وضعیت خروج محصول از `salon`/`f_khor`/`loading_sessions`.
3. `supervisor_rules` با G01.. و پایلوت؛ هر finding `rule_id`، `evidence_ref`، `reason_code`.
4. Unknown semantics و priority؛ no outbound HTTP/LLM.
5. تست‌های منفی: stale query, empty data, 500, نبود relationship, مسیر آنلاین/آفلاین.

**Definition of Done:** unit tests همه PASS؛ پاسخ handler موجود برای هر request قبلی **دقیقاً همان** بماند؛ DB/موجودی تغییر نکند؛ documentation/story gate.

### فاز ۳ — آواتار و UI هدایت (Guide-only)

- `JoJoAvatar/Panel` در UI اصلی (fixed)؛ `aria`؛ responsive؛ dock؛ dismiss/dedupe.
- `jojoContext` map از هر فرم؛ draft حفظ‌شده؛ `onNavigate` callback.
- هر message فقط از view-model backend/q معتبر؛ هیچ قضاوت صفحه‌ای.
- pilot A «ورود چله→گره»؛ سپس B «سالن تولید».
- تست‌های Playwright/Vitest (اگر نیاز به نصب ابزار جدید بود، proposal/تأیید جدا؛ **در این فاز نصب نشد**) + screenshot/RTL/a11y.

**Definition of Done:** تمام تست‌های پذیرش UX بخش ۱۰؛ هیچ request نوشتن از جوجو؛ هیچ save خودکار؛ حالت خاموش کاملاً خاموش باشد.

### فاز ۴ — کنترلر محدود (پس از تمدید موافقت)

1. برای هر rule جداگانه: مستندسازی `precondition` به صورت کد، شاهد و تحلیل ریسک false-block.
2. shadow evaluation در handlerهای اصلی (فقط log/response proposal، بدون تغییر دسترسی) در محیط آزمایشی.
3. بازبینی انسانی نتایج؛ سپس enable rule (per-rule flag)؛ **بدون UI فلاگ دائمی** و با kill switch.
4. پیام باید از backend reason code بیاید، نه LLM.
5. حفظ مسیرهای فعلی 400/409؛ گارد جدید فقط هم‌راستا نه جایگزین.

**کاندید کنترلر:** همان‌هایی که الان در handler وجود دارند (کمبود موجودی، eligibility، فرمول، مالکیت lease). برای rule completely new، با تأیید G3. **امروز هم هیچ کدکنترلر/BLOCK جدیدی وجود ندارد.**

### فاز ۵ — گسترش و آفلاین

- افزودن W-D/W-E/W-I بیشتر با مدل یکسان، نه promptهای جدا. **وضعیت:** ۱۶ سطح زنده پیاده شده‌اند.
- PVO/PWA: avatar/panel آفلاین بر پایهٔ local DB (فقط خواندن)؛ `UNKNOWN` بر snapshot stale. **وضعیت:** مربی محلی Outbox در PWA مستقل پیاده شده است؛ دامنهٔ آفلاین همچنان فقط `production_roll` است.
- چند agent/LLM آزاد/auto-write: **خارج از دامنه**؛ فقط اگر ارزش اثبات‌شده و approval جدا.

## 6. تست، ارزیابی و امنیت (الزامی)

### ۶.۱ لایه‌های تست

| لایه | نمونه/هدف | نتیجهٔ لازم |
|---|---|---|
| Unit pure rules | هر rule با مثبت/منفی/لبهٔ عددی/UNKNOWN | هر ۴ حالت |
| Formula consistency | خروجی evaluator == helper موجود برای fixture | اختلاف ≤epsilon |
| Handler regression | handlerهای فعلی روی همهٔ inputهای مهم | status/message/DB effects same |
| Contract/API | envelope/view-model/permissions/tenant | no cross-tenant/leak |
| UI component | dock، dismiss، keyboard، RTL، حفظ draft | Playwright/Vitest (بعد از تأیید) |
| Security abuse | stale tenant، menu denial، session expired، injection via text | fail closed, no LLM decision |
| Offline sync | replay/crash/stale/rejected/queue | existing patterns preserved |
| Performance | evaluate response P95/حداکثر DB queries | هدف را در G2 تعیین و اندازه‌گیری کند |

### ۶.۲ معیارهای کسب‌وکار برای pilot

- **Adherence:** 100% of displayed "انجام‌شده" با شاهد سند در بازبینی تست؛ 0 concluded from page view.
- **Unknown honesty:** هر تست قطعی fetch/timeout/payload malformed → `UNKNOWN` نه صفر/ALLOW.
- **False-block:** در شبکهٔ GUIDE هیچ افزایش رد شدن عملیات معتبر نسبت به baseline (اندازه‌گیری در fixture).
- **Helpfulness (طراحی آزمایش):** کاربر بتواند بدون پرسیدن به CTA درست برسد؛ کاهش تعداد خطاهای تکراری handler در سناریوی کنترل‌شده؛ we need not invent percentages before baseline. For G2 threshold agree.
- **Preservation:** صفر از دست رفتن ورودی فرم در جابه‌جایی پیشنهادی؛ صفر submission خودکار.
- **Latency:** UI با درخواست کند blocker نشود (skeleton + cancel/abort)؛ threshold after measurement.
- **Privacy/security:** هیچ secret/متن شخصی در log/prompt; همان RBAC.

### ۶.۳ مشاهده‌پذیری (Proposed)

- event ساخت‌یافته: `evaluation_id`, `rule_set_version`, `rule_id`, `decision`, `reason_code`, `tab`, `duration_ms`, `fact_keys` (نه مقادیر حساس/PII).
- شمارش `UNKNOWN` به علت (timeout/auth/no-ref/error) برای کشف خرابی data.
- شاخص منفی: هر `decision=ALLOW` بدون `facts` → bug تست.
- داده‌ها per tenant/role، retention/حداقل‌سازی براساس سیاست موجود. JoJo نباید به سرویس بیرونی داده بفرستد؛ v1 اصلاً LLM ندارد.

## 7. ریسک‌ها و پیش‌گیری

| ریسک | اثر | کنترل |
|---|---|---|
| دوبرابر شدن فرمول موجودی | پیام جوجو با Handler مغایر | reuse helperها و تست consistency |
| Missing data → صفر | BLOCK/GUIDE نادرست | UNKNOWN اجباری؛ schema nullable |
| Queryهای سنگین روی هر keystroke | کندی | debounce، حداقل query، cache کوتاه با `as_of`, حذف stale |
| نمایش مرحلهٔ تکمیل بر اساس route | اعتماد نادرست | evidence-based step model؛ تست 0 false-complete |
| از دست رفتن draft با unmount | نارضایتی | draft store؛ تست T0–T2 |
| Rule بی‌صاحب یا قدیمی | تصمیم نادرست | version/owner/approved_at/expires؛ disable |
| Over-block UX | کاربر دور می‌زند | فقط G3 برای قطعی‌ها؛ GUIDE/WARN به‌جای block؛ feedback |
| داده tenant دیگر | نشت | schema و session scoping موجود؛ تست منفی |
| اضافه‌کردن LLM زودهنگام | عدم reproducibility/نشت | v1 pure deterministic؛ optional rewrite only later |
| تغییرِ ناخواستهٔ handler/DB | ریسک Production | no write endpoint؛ diff allowlist؛ rollback آزمایشی |

## 8. Rollback و Feature management

- **فاز ۰:** docs-only؛ rollback = حذف PR/برنچ docs؛ هیچ کد/DB/Production تغییر نکرده.
- **UI Guide:** flag `off` display و evaluator را قطع می‌کند؛ جدا از handlerهاست. سندهای ایجادشده توسط کاربر نگه داشته می‌شوند.
- **قاعدهٔ Controller:** per-rule flag و commit مجزا؛ عیب ⇒ همان flag off به رفتار قبلی Backend برگردد؛ بدون rollback داده (زیرا gate فقط جلوگیری می‌کند نه نوشتن). باید در تست نشان دهیم خاموش‌کردن flag دقیقاً validation قبلی را برمی‌گرداند.
- **مigration:** فاز ۰ هیچ migration ندارد. برای نسخهٔ اول خواندنی نیازی نیست. اگر metadata/audit DB اضافه شد، plan additive + backup + rollback در PR جدا.
- **ممنوع:** تغییر state DB، پاک‌کردن صف/کش/رزرو، resetCycle، اعمال کنترل روی Production قبل approval.

## 9. نیازها و وابستگی‌های تصمیم

1. تصویب نقشه توسط مدیر عملیات + نام‌گذاری نهایی نشانگرها؛
2. تصمیم دربارهٔ N-01..N-05 و اینکه کدام «قابلیت آینده» است؛
3. در دسترس بودن fixture/SQLite test و Go test محیط توسعه برای پیاده‌سازی؛
4. دسترسی/زمان تیم برای تست UI؛ اگر Playwright/other ابزار لازم شد، approval جدا و `package.json` تغییر بگیرد — **این فاز هیچ وابستگی نصب نکرد**؛
5. مالک قواعد و فرایند تغییر نسخه/بازبینی.

## 10. خروجی قابل‌سنجش هر گام (Definition of Done خلاصه)

| گام | Done وقتی که… |
|---|---|
| تأیید دانش | G0 با امضا؛ موارد NOT_VERIFIED تعیین تکلیف؛ فایل‌های مجاز نسخهٔ بعد مشخص |
| مغز Guide | facts + evaluator read-only تست شده؛ handler regression unchanged؛ ruleها نسخه‌دار؛ بدون هیچ DB write |
| آواتار/UI | dock و panel accessible؛ CTA به tab مجاز؛ draft حفظ؛ dedupe؛ UNKNOWN درست؛ off flag |
| Controller | rule مصوب + test منفی Backend + shadow + flag/rollback + approval G3 |
| آفلاین | اول مؤلفه‌های محلی موجود؛ بدون ادعای sync قطعی تا receipt؛ هیچ رهاسازی رزرو خودکار |
| تحویل | گزارش diff، تست‌ها، شواهد، ریسک residual؛ بازبینی تصمیم‌های انسانی |

**این نقشه راه تعهد تاریخ یا ادعای اجرای قابلیت نیست؛ ترتیب و دروازه‌های تصمیم را ثابت می‌کند.**

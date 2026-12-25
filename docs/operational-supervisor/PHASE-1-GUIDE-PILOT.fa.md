# پایلوت GUIDE جوجو — پیاده‌سازی مرحله‌ای و محدود

> شاخه: `jojo/phase1-guide-pilot` (از commit مستندات فاز صفر)
> Baseline: `2358cc1fd0a047301fa12b32226f8b43306317d2` + commit فاز صفر
> تاریخ: ۱۴۰۵/۱۰/۰۴ — ۲۵ دسامبر ۲۰۲۶
> **دامنه:** فقط صفحهٔ «سالن تولید» / ثبت طاقهٔ جدید. **حالت:** GUIDE فقط‌خواندنی. **تصمیم بازرگانی جدید:** هیچ.
> **توسعهٔ بعدی:** آواتار تصویری همه‌صفحه و راهنمای ۲۱ تب در `PHASE-1B-ALL-PAGE-AVATAR.fa.md` آمده است؛ این فایل snapshot پایلوت اولیه (commit `83b9f1f`) است.

## 1. چه چیزی اجازه داده شد و چه چیزی نه

مالک کار خواست «ادامه بده». این را به‌معنای اجازهٔ شروع پایلوت کم‌ریسک GUIDE گرفتم، نه تأیید D-01..D-08 یا ساخت Controller. بنابراین:

- **ساخته شد:** یک evaluator سمت Backend برای وضعیت ثبت طاقهٔ جدید + یک پنل/آواتار کوچک React در همان صفحه.
- **فعال نیست:** هیچ `BLOCK` جدید، هیچ نوشتن خودکار، هیچ اصلاح/حذف/آزادسازی رزرو، هیچ تصمیم شیفت/هم‌کار/reversal.
- **تغییر داده/اسکیمای Production:** صفر. هیچ migrationای نوشته/اجرا نشد.
- **ادعای تأیید کسب‌وکار:** همچنان باز (`REVIEW_REQUIRED`)؛ قواعد حاکم همان شواهد کد فاز صفر هستند.

## 2. API فقط‌خواندنی

### `GET /api/operational-supervisor/salon-state`

- پشت `requireMenu("salon", ...)` قرار دارد؛ بدون نشست 401، بدون دسترسی 403.
- فقط `GET` را می‌پذیرد؛ هر روش دیگر 405. هیچ handler نوشتن را صدا نمی‌زند.
- پارامترهای query: `machine`, `chelle_id`, `shom_chelle`, `ham_chelle`, `ham_pod`, `kala_id`, `weight`, `metr`, `tar_percent`, `pod_percent`, `formula_confirmed`, `editing_id`.
- `formula_confirmed` فقط به‌صورت یک واقعیت ورودیِ پیش‌نویس مصرف می‌شود؛ ثبت نهایی و gate واقعی همچنان `POST /api/salon` است.
- پاسخ (خلاصه):

```json
{
  "success": true,
  "operation": "production_roll.create",
  "rule_set_version": "jojo-guide-pilot-0.1.0",
  "mode": "guide",
  "as_of": "2026-12-25T12:30:00Z",
  "global_status": "GUIDE",
  "summary_fa": "...",
  "flow_steps": [
    {"key":"chelle_eligible","label":"...","state":"done","evidence":"chelle:301 gere:..."},
    {"key":"formula","label":"...","state":"current"},
    {"key":"warp_stock","label":"...","state":"remaining"},
    {"key":"weft_stock","label":"...","state":"remaining"},
    {"key":"ready","label":"...","state":"remaining"}
  ],
  "findings": [{
    "rule_id":"E-005", "decision":"GUIDE", "reason_code":"WARP_SHORTAGE",
    "message_fa":"...", "numbers":{"required":4,"available":2.5,"deficit":1.5},
    "next_action":{"tab":"...", "label":"..."}
  }]
}
```

- `global_status` یکی از `ALLOW/WARN/GUIDE/UNKNOWN` است (BLOCK در این پایلوت تولید نمی‌شود؛ MAP دارای BLOCK است اما UI برای آن آماده است).
- `ALLOW` در این پاسخ **مجوز ثبت نیست**؛ فقط یعنی «این زیرمجموعه از قواعد پایلوت مانعی ندید». `POST /api/salon` همچنان محدودیت‌های واقعی خود و قواعد کامل‌ترش را دارد.
- `UNKNOWN` واقعی است: خطای DB/خواندن داده یا حالت پشتیبانی‌نشده به صفر/ALLOW تبدیل نمی‌شود.
- `as_of` UTC زمان ارزیابی و `rule_set_version` نسخهٔ ثابت پایلوت است. این پایلوت هنوز Rule Registry پویا/ذخیره در DB ندارد.

## 3. کدام قواعد فاز صفر واقعاً پیاده شد؟

| قاعده | در این پایلوت | توضیح |
|---|---|---|
| E-001 | GUIDE | چله باید فعال یا در دو چلهٔ اخیر همان ماشین باشد؛ عدم تطابق شماره/هم‌بافت با چله هم GUIDE است. |
| E-002 | GUIDE | پیش‌نویس ناقص: ماشین/کالا/چله/وزن/متراژ/هم‌بافت‌ها؛ عدد نامعتبر query → 400. |
| E-003 | GUIDE | جمع درصدها باید ۱۰۰ و هر دو >۰ باشد. |
| E-004 | GUIDE | فرمول ترکیب جدید باید مشخص و تأییدشده باشد؛ اگر فرمول ذخیره‌شده configured باشد، تأیید مجدد لازم نیست. |
| E-005 | GUIDE | کمبود تار با استفاده از `salonMaterialRequirements`/`decideSalonStock` و ماندهٔ `readSalonMaterialStock`. |
| E-006 | GUIDE | کمبود پود یا قفل آفلاینِ بخشی از موجودی با `checkOnlineSalonWeftTx`؛ CTA «ورود نخ سالن» اگر مجاز باشد. |
| G-002 | UNKNOWN | خطای خواندن؛ هیچ عدد/ALLOW ساختگی ندارد. |
| PILOT-EDIT-001 | UNKNOWN | ویرایش سند فعلی در این نسخه پشتیبانی نمی‌شود؛ صراحتاً به اعتبارسنجی خود فرم ارجاع می‌دهد. |

قواعد بازتر (مثل D-002 مالک متفاوت، E-009 کهنگی snapshot و همهٔ موارد مربوط به نخ/چله/گره/خروج/آفلاین) در این برش **پیاده نشده‌اند**؛ این پایلوت یک «Rule Engine عمومی» کامل نیست.

### 3.1 ترتیب ارزیابی

1. اگر `editing_id > 0` → UNKNOWN و خروج صریح.
2. اعتبار ماشین/چله با `canonicalMachineNumber` و `productionChelleInfo` (همان تابع handler تولید).
3. تکمیل پیش‌نویس و تطابق شماره/هم‌بافت چله.
4. کالا با `nameByID`، فرمول با `resolveChelleFormula`.
5. موجودی تار و پود با `readSalonMaterialStock` و `checkOnlineSalonWeftTx` در یک `BeginTx(ReadOnly)` که در پایان `Rollback` می‌شود.
6. ترتیب نمایش findings: UNKNOWN، WARN، GUIDE. نخستین step باقی‌مانده «جاری» می‌شود؛ در حالت ALLOW، step «آماده برای ثبت نهایی» جاری است.

استفادهٔ مستقیم از helperهای موجود باعث می‌شود محاسبهٔ تار/پود دوباره در جوجو پیاده نشود. با این حال **هنوز همهٔ شاخه‌های handler** پوشش داده نشده‌اند؛ به همین دلیل ALLOW فقط advisory است.

## 4. UI جوجو

- فایل جدید `operational_cycle_go/web/src/JoJoPilot.jsx`.
- در تب `سالن تولید` یک دکمهٔ شناور کوچک «جوجو» پایین-چپ، با `aria-expanded` و وضعیت متنی/رنگی (نه فقط رنگ) نمایش داده می‌شود. بستن با کلیک/`Escape`.
- پنل: زمینهٔ صفحه (ماشین/چله/حالت ویرایش)، عنوان وضعیت، `summary_fa`، چک‌لیست ۵ مرحله‌ای با برچسب `انجام‌شده/جاری/باقی‌مانده/نامعلوم`، CTA برای `gere` یا `nakh-salon` در صورت دسترسی، و بخش «چرا؟ و منبع» شامل rule_id/version/زمان.
- زمینهٔ فرم: کاربر می‌تواند از طریق CTA به `gere` یا `nakh-salon` برود؛ `salonDraft` در state والد `App` نگه داشته می‌شود و با بازگشت به تب سالن، مقادیر پیش‌نویس و `formulaConfigured/formulaSource` برمی‌گردد. برای dropdownهای چله/پود گزینهٔ ذخیره‌شده هم به‌عنوان fallback بازیابی می‌شود.
- این draft فقط در حافظهٔ همین بارگذاری SPA است؛ با reload از بین می‌رود و با تغییر `session` پاک می‌شود. این محدودیت آگاهانه است.
- در حالت ویرایش، جوجو صریحاً `UNKNOWN / PILOT-EDIT-001` نشان می‌دهد.
- درخواست‌ها پس از debounce 350ms و فقط با تغییر context ارسال می‌شوند. هیچ form submit/autosave/خودکار CTA وجود ندارد.

## 5. فایل‌ها و اثر

| فایل | نوع | تغییر |
|---|---|---|
| `operational_cycle_go/cmd/server/supervisor.go` | کد سرور جدید | evaluator فقط‌خواندنی + parser + handler GET |
| `operational_cycle_go/cmd/server/supervisor_test.go` | تست جدید | ۶ تابع تست پایلوت |
| `operational_cycle_go/cmd/server/main.go` | خطوط 515-516 | تنها یک route جدید `requireMenu("salon", ...)` |
| `operational_cycle_go/web/src/JoJoPilot.jsx` | کامپوننت جدید | آواتار/پنل GUIDE |
| `operational_cycle_go/web/src/App.jsx` | تغییرات UI | import، state والد برای context/draft، پاس‌دادن prop به Salon/ActiveTab، بازیابی draft |
| `operational_cycle_go/web/src/style.css` | CSS | استایل‌های `jojo-*` و responsive |
| `docs/operational-supervisor/PHASE-1-GUIDE-PILOT.fa.md` | مستند | همین فایل |
| `docs/operational-supervisor/PROJECT-STATUS.fa.md` | مستند | به‌روزرسانی وضعیت ادامه |

**بدون تغییر:** هیچ migration، جدول، رکورد داده، موجودی، فایل تنظیمات Production، اسکریپت deploy یا workflow CI. فایل‌های `node_modules/` و `dist/` ناشی از build در gitignore هستند.

## 6. آزمون‌ها و شواهد

فایل `supervisor_test.go` شش تست را با fixture درون‌حافظه و `httptest` اجرا می‌کند:

1. `TestSupervisorSalonStateAllowsReadyDraftWithoutWriting` — پیش‌نویس کامل → ALLOW، ۵ step، زمان شاهد، و تعداد ردیف `salon`/`machine_consumption` قبل/بعد برابر.
2. `TestSupervisorSalonStateGuidesMaterialShortage` — نیاز/مانده/کسری تار و پود، CTA به `nakh-salon`.
3. `TestSupervisorSalonStateGuidesUnconfirmedFormula` — کالای ناموجود → E-002؛ فرمول ذخیره‌شده بدون تأیید مجدد مجاز؛ ترکیب جدید بدون تأیید → E-004.
4. `TestSupervisorSalonStateProtectsAccessAndMethod` — بدون نشست 401؛ viewer بدون مجوز `salon` با `user_menu_access.has_access=0` → 403؛ POST → 405.
5. `TestSupervisorSalonStateIsExplicitAboutUnsupportedEditAndUnknownFacts` — `editing_id>0` → UNKNOWN؛ DB بسته → UNKNOWN نه ۰/ALLOW.
6. `TestSupervisorSalonStateRefusesMalformedNumbers` — عدد نامعتبر → 400 با دلیل.

نتیجهٔ اجرای هدفمند (پیش از اجرای کامل نهایی):

```text
ok textile-operational-cycle/cmd/server 7.822s
```

نتیجهٔ مجموعهٔ کامل Go در `operational_cycle_go` (پس از پایلوت):

```text
ok textile-operational-cycle/cmd/legacysync 1.277s
ok textile-operational-cycle/cmd/server 86.562s
ok textile-operational-cycle/internal/factorylease 0.560s
cmd/importdb: no test files
exit code 0
```

`go vet ./cmd/server` نیز خروجی خطا نداشت و `gofmt -l` برای فایل‌های Go تغییرکرده خروجی نداشت. build نهایی وب:

```text
npm ci --no-audit --no-fund  → نصب ۹۷ بستهٔ موجود از package-lock (بدون تغییر manifest)
npm run build               → ✓ 514 modules transformed; built in 18.25s
```

`npm ci` فقط وابستگی‌های قفل‌شده را نصب کرد؛ `package.json`/`package-lock.json` تغییر نکرد. build برای ساختار فعلی هشدار موجود `pwa/install.js` (نه‌ماژول‌بودن اسکریپت) و حجم chunk >500kB را نمایش داد؛ این هشدارها از پیش‌موجود/غیرمرتبط با این تغییرند و build exit 0 داد. تلاش اول build به‌علت دسترسی ویندوز به مسیر موقت esbuild شکست خورد؛ با `TEMP/TMP` داخل workspace دوباره اجرا و موفق شد. آزمون مرورگر واقعی/کلیک/چند-دستگاه هنوز انجام نشده است.

`bash fw.sh verify` پس از تغییرات پایلوت: PASS، exit 0؛ جزئیات کامل در خروجی اجرا و گزارش نهایی commit ثبت می‌شود.

## 7. محدودیت‌ها و خطرهای مانده

- این «فاز ۳» از نقشه راه است نه Controller؛ `BLOCK` جدید ساخته نشده است.
- پایلوت فقط یک صفحه/یک گردش را پوشش می‌دهد؛ آواتار در تب‌های دیگر نمایش داده نمی‌شود.
- همهٔ preconditionهای واقعی handler در این برش نیستند؛ ALLOW آن‌ها را تضمین نمی‌کند.
- دادهٔ query از فرم تصویری می‌آید؛ ممکن است بین ارزیابی و submit تغییر کند. handler واقعی همچنان منبع تصمیم است.
- فرمول/موجودی در یک snapshot خوانده می‌شوند؛ race واقعی کوتاه با هم‌زمانی کاربران ممکن است. `BeginTx(ReadOnly)` فقط ثبات خواندن همان DB را فراهم می‌کند (در SQLite/Postgres بسته به dialect).
- draft reload/چند tab/tenant switching به صورت کامل تست نشده؛ draft با تغییر session پاک می‌شود و سبک‌ترین حالت ماندگاری ممکن است.
- هنوز Playwright/آزمون مرورگر واقعی اجرا نشده و `npm test` خاصی برای این وب موجود نیست. UI فقط با build معتبر شده، نه با تعامل واقعی.
- حذف‌ها/conflictهای آفلاین، آواتار PWA و ردیف‌های دیگر خروجی/چله در این تغییر نیستند.

## 8. Rollback

- این تغییر هیچ migration یا داده‌ای ندارد؛ برگشت کد کافی است: `git revert <commit>` یا برگشت فایل‌های فوق.
- خاموش‌کردن سریع در محیط توسعه: حذف render `<JoJoPilot>` و route جدید؛ رکورد ایجادشده‌ای وجود ندارد که بخواهد برگردد.
- پس از استقرار (که در این فاز انجام نشد) باید تأیید دوباره و review انسانی پیش از merge/main و rollout انجام شود.

# گزارش ممیزی فاز صفر — کشف گردش‌های عملیاتی و طراحی مبنای JOJO

> تاریخ: ۲۵ دسامبر ۲۰۲۶ / ۱۴۰۵/۱۰/۰۴
> مخزن: `khosravi1977/textile-erp-cloud`
> شاخهٔ مستقل: `jojo/phase0-workflow-discovery` (worktree جدا، بدون push)
> **Baseline نهایی کد:** `2358cc1fd0a047301fa12b32226f8b43306317d2`
> دامنهٔ تغییرات این مأموریت: فقط `docs/operational-supervisor/` (فایل‌های مستندات). کد عملیاتی، migration، پایگاه داده و Production تغییر نکرده‌اند.

> **به‌روزرسانی بعدی — پایلوت GUIDE:** این فایل snapshot ممیزی فاز صفر در commit `623ba87` است. در ادامهٔ کار، پایلوت محدود GUIDE در `PHASE-1-GUIDE-PILOT.fa.md` پیاده و آزمون شد؛ آن سند ملاک وضعیت فعلی شاخهٔ پایلوت است. ادعای «کد عملیاتی تغییر نکرد» در این گزارش مربوط به دامنهٔ همان commit فاز صفر است، نه commit بعدی پایلوت.

## 1. حکم

**کشف Phase 0 در سطح شواهد کد کامل شد؛ تأیید دانش عملیاتی مدیر هنوز انجام نشده و پیاده‌سازی JOJO آغاز نشده است.**

- ۱۰ خانواده بررسی شد: هشت خانوادهٔ درخواستی (A–H) و دو خانوادهٔ کشف‌شدهٔ مرزی (I خروج محصول و J پیوند مالی).
- ۱۸ ردیف گردش/کنترل با شواهد کد ثبت شد: ۱۶ مسیر نوشتن/کنترل تغییردهنده و ۲ مسیر خواندن/تشخیص.
- ۵ قابلیت از فهرست مورد انتظار در کد پیدا نشد و `NOT_VERIFIED` ماند.
- ۷۰ ردیف قانون در کاتالوگ طراحی ثبت شد: ۴۳ رفتار enforced فعلی Backend و ۲۷ پیشنهاد وابسته به تأیید. **هیچ rule محصولی تصویب‌شده یا فعال وجود ندارد؛ هیچ حرکتی از جوجو انجام نشده است.**
- هیچ ادعای «صحت Production»، «همهٔ حالت‌ها پوشش داده شد» یا «فاز پیاده‌سازی تمام شد» مطرح نیست.

## 2. مبنا، محدوده و روش

### 2.۱ تاریخچهٔ تغییر مبنا در حین کار

در ابتدا مخزن محلی روی detached `9a9b19e` بود. `origin/main` جلوتر بود؛ در طول کشف دو بار دیگر تغییر کرد:

- `f616b007…` — شامل PR #198 (مستندات).
- `2f641be491…` — PR #199 فقط CSS سالن.
- `2358cc1fd0a…` — PR #200 فقط افزودن تست `postgres_tenant_integration_test.go`.

شاخهٔ مستقلِ مستندات با fast-forward روی `2f641be` و سپس `2358cc1` قرار گرفت. PR #200 فقط یک فایل تست را اضافه کرد و خطوط handler/UI مورد استناد جابه‌جا نشد. در صورت ادامه کار باید SHA را دوباره بررسی کرد؛ شواهد خطی این اسناد مخصوص `2358cc1` است.

### 2.۲ منابع بررسی‌شده

- `AGENTS.md`، `fw.sh`، `docs/FIREWALL.md` و مستندات دامنه (به‌ویژه `OFFLINE_SALON_PHASE1.md`، مستندات offline-salon، مالی/قرارداد Viora و legacy sync).
- مسیرهای React: `operational_cycle_go/web/src/App.jsx` (تب‌ها، فرم‌ها، validation سمت UI و wiring)، `ChelleBeamSelect.jsx`، `Salon*`، `MachineFormulaFields.jsx`.
- Backend Go: `operational_cycle_go/cmd/server/main.go` (routes، auth، migrations، handlers)، `chelle_return.go`، `empty_beam_return.go`، `gere_assignment.go`، `machine_formula.go`، `salon_material_stock.go`، `salon_weft_stock.go`، `salon_weft_carryover.go`، `salon_recorded_beam.go`، `salon_reconciliation.go`، `offline_salon_*.go`.
- PWA آفلاین: `operational_cycle_go/offline_salon_web/src/{db,sync,domain,ui}`، `public/sw.js`، schema محلی و `tests/`.
- آزمون‌ها: `operational_cycle_go/cmd/server/*_test.go` مرتبط؛ `financial` و `portal_server` در سطح smoke/زمینه.
- GitHub: API عمومی issues:
  - [#175](https://github.com/khosravi1977/textile-erp-cloud/issues/175) پیگیری سالن/آفلاین؛
  - [#162](https://github.com/khosravi1977/textile-erp-cloud/issues/162) دامنهٔ Phase 1 آفلاین؛
  - [#141](https://github.com/khosravi1977/textile-erp-cloud/issues/141) ریسک همگام‌سازی ویرایش/حذف هزینهٔ عملیاتی؛
  - [#138](https://github.com/khosravi1977/textile-erp-cloud/issues/138)، [#135](https://github.com/khosravi1977/textile-erp-cloud/issues/135)، [#133](https://github.com/khosravi1977/textile-erp-cloud/issues/133)، [#130](https://github.com/khosravi1977/textile-erp-cloud/issues/130) زمینهٔ ممیزی‌های قبلی.
  این Issueها فقط زمینه‌اند؛ `open` بودن یک Issue اثبات وجود آن نقص امروز نیست (مثلاً محافظ‌های delete در کد فعلی نسبت به متن #133 اضافه شده‌اند). آن‌ها را به‌عنوان شاهد تأیید نشده/تاریخی علامت زدم.
- GitHub Actions (فقط خواندن): برای `2358cc1`، firewall/publish-images/deploy-vps تا زمان snapshot با conclusion `success` دیده شدند؛ برای `2f641be` نیز publish/firewall موفق بود. این نتیجه‌ها فقط وضعیت همان workflow/زمان را نشان می‌دهند.
- GET عمومی بدون ورود:
  - `https://textile.vioraapps.com/api/operational/api/health` → HTTP 200، بدنه `{"date":"1405/10/04","ok":true,"service":"operational-cycle-go"}`؛
  - `/health` پرتال → 200؛ `/operational/offline-salon/` → 200.
  اینها فقط health/پاسخ عمومی‌اند. نسخهٔ دقیق کد روی سرور، داده‌ها، نتیجهٔ تست‌های production و tenant/role واقعی با این GETها اثبات نمی‌شود.

هیچ ورود به حساب، فراخوانی API دادهٔ مشتری، تنظیم Production، restart، deploy، merge یا تغییر تنظیمات انجام نشد. تست‌ها فقط روی پایگاه دادهٔ موقت/درون‌حافظهٔ آزمون اجرا شدند نه Production.

### 2.۳ قرارداد شاهد

- در جدول‌ها `main.go` یعنی `operational_cycle_go/cmd/server/main.go`؛ `App.jsx` یعنی `operational_cycle_go/web/src/App.jsx`؛ نام فایل‌های `offline_salon_*.go` در همان `cmd/server` است؛ مسیرهای PWA نسبت به `operational_cycle_go/offline_salon_web/` هستند. در مواردی که فایل دیگری اراده شده، مسیر آن آمده است.
- `Confidence` = درجهٔ استنباط از شاهد (HIGH/MEDIUM/LOW)، نه درجهٔ اطمینان کسب‌وکار.
- `REVIEW_REQUIRED` برای همهٔ workflowها یعنی هنوز تأیید صاحب کارگاه ثبت نشده است. یک شاهد کد قوی جای تأیید مدیر را نمی‌گیرد.

## 3. نتایج کمّی و پاسخ پرسش‌های نهایی

| پرسش | پاسخ فاز صفر |
|---|---|
| چند خانواده شناسایی شد؟ | **۱۰**: A انبار نخ، B چله‌کشی/نورد، C گره، D نخ و تخصیص پود سالن، E تولید/ضایعات/فرمول، F برگشت/اصلاح/ابطال، G ماشین/شیفت/اپراتور، H آفلاین، I خروج محصول، J زمینهٔ مالی. |
| چند گردش کامل از نظر شاهد کد VERIFIED شد؟ | **۱۸ ردیف** در نقشه: ۱۶ مسیر نوشتن/کنترل و ۲ مسیر خواندن/تشخیص. همهٔ ۱۸ به سند/API/تابع مشخص وصل‌اند. **۰ مورد تأیید نهایی کسب‌وکار/آماده Production**. |
| چند گردش/قابلیت ناقص یا NOT_VERIFIED است؟ | **۵ شکاف قابلیتی** (N-01..N-05) در کد پیدا نشد: انتقال بین انبار، مرجوعی خام مستقل از چله‌پیچ، سند رسمی reversal، شیفت/تسویهٔ واقعی، مدل ماشین/اپراتور/هم‌کار. به‌علاوه چند شکاف کنترلِ مستند در بخش ۵ (مثل حذف `empty_beam_out` بدون گارد، ویرایش خروج مصرف‌شده) که «باگ اثبات‌شدهٔ Production» نیستند و باید تست/تصمیم شوند. |

### 3.۱ مهم‌ترین وابستگی‌ها (از گراف شاهددار)

1. **نخ (A01) → خروج چله‌کشی (A02) → ثبت چله (B02)**: دو کنترل aggregate در کلید `مالک/هم‌بافت/نوع نخ` در handler وجود دارد؛ سند ردیف‌به‌ردیف ورود را وصل نمی‌کند. (شواهد: `main.go:1809-1843`, `1871-1880`.)
2. **خروج نورد خالی باز (B01) + خروج نخ به همان چله‌پیچ → ثبت چله (B02)**: ثبت چله `destination` را با `empty_beam_out` باز تطبیق می‌دهد؛ برگشت نورد فقط مشتق است. (`chelle_return.go:23-27,100-121`.)
3. **ثبت چله → فهرست قابل گره (B03) → ثبت گره (C01)**: شرط واقعی `machin_chelle=''` و نبود `gere` تاریخی است؛ فهرست، تنها «تعریف همان query» است. (`gere_assignment.go:10-24`.)
4. **گره (C01) → تخصیص پود (D01) و تولید (E01)**: تخصیص به چلهٔ فعالِ همان ماشین نیاز دارد؛ تولید چلهٔ فعال یا دو چلهٔ اخیر را می‌پذیرد. (`main.go:2077-2090`, `2384-2490`, `2688-2709`.)
5. **ثبت چله + تخصیص پود → ثبت طاقه (E01)**: تار از وزن چله منهای مصرف/ضایعات؛ پود از ماندهٔ هم‌بافت/ماشین/چله منهای مصرف/ضایعات و قفل‌های آفلاین. (`salon_material_stock.go`, `salon_weft_stock.go`.)
6. **کد طاقهٔ synced → بارگیری و فاکتور خروج (I01)**: فاکتور کد را از `salon` می‌خواند؛ آفلاین «pending» تا synced کد قابل فاکتور نیست. (`main.go:2853-3025`, `offline_salon_production.go`.)
7. **lease/bootstrap/رزرو پود آفلاین (O01) → ثبت آفلاین/outbox (O02) → سند `salon` پس از receipt**: سنکرون سرور با همان قواعد سالن دوباره بررسی می‌کند؛ رزرو مصرف نیست. (`offline_salon_production.go`, `offline_salon_weft_reservations.go`.)
8. **هزینهٔ عملیاتی (W-J01) → فضای مالی**: همگام‌سازی `h_rozmare` هنگام GET فضای مالی؛ هیچ اتصال مستقل «تولید → بهای تمام‌شده/دفتر مالی» در کد پیدا نشد.

### 3.۲ خطاهایی که اکنون Backend کنترل می‌کند (نمونه‌ها)

- ورودی ناقص/نوع نخ یا مشتری نامعتبر در ورود نخ؛ وزن ≤0 → 400؛ حذف/ویرایشی که موازنهٔ انبار را منفی کند → 409.
- خروج نخ بدون موجودی؛ چله بدون خروج نخِ چله‌پیچ؛ وزن چله بیش از ارسالی؛ شمارهٔ چله تکراری → 400.
- ثبت چله بدون خروج باز نورد؛ نورد تکراریِ باز؛ چله روی ماشین دیگر/فعال → 400/409.
- تخصیص پود به چلهٔ غیرفعال؛ مالک متفاوت بدون confirm؛ تخصیص/مرجوعی بیش از مانده؛ تعارض با رزرو آفلاین → 400/409.
- تولید برای چلهٔ غیرفعال/بیش از دو چلهٔ اخیر؛ فرمول ناتأیید/جمع ≠100؛ کمبود تار/پود؛ تعارض قفل آفلاین → 400/409.
- حذف چله‌ای که در گره/نخ سالن/تولید/ضایعات ارجاع دارد؛ حذف طاقهٔ invoiced/بارگیری‌شده → 409.
- جلسهٔ بارگیری منقضی/بسته؛ کد ناشناخته/کالای غیرهم‌کالا/رزرو تکراری؛ شمارهٔ فاکتور تکراری → 400/404/409/410.
- در آفلاین: کد خارج از lease/متعلق به کاربر دیگر، کد تکراری، `STALE_REFERENCE`، `FORMULA_STALE`، `STOCK_INSUFFICIENT`؛ replay UUID قبلی با receipt (یا `IDEMPOTENCY_KEY_REUSED`)؛ نبود نتیجه/خطای گذرا رد قطعی نیست.
- `close_all` با صف ثبت‌شدهٔ حل‌نشده → 409؛ `resolve_queue` غیرمدیر → 403؛ `requireMenu`/`requireAuth` روی routeها.

جزئیات کامل با شماره‌خط در `WORKFLOW-EXCEPTIONS.fa.md`.

### 3.۳ خطاها/کنترل‌هایی که هنوز مشخص نیست یا کنترل نمی‌شود

1. **حذف `empty_beam_out` و فاکتور کامل بدون گارد ارجاع/وضعیت** (`main.go:2375-2382`, `3020-3022`). حذف درستِ سندهای مصرف‌شده در برخی مسیرها گارد دارد، اما این دو مسیر نه. این شکاف static است، روی دادهٔ Production بازتولید نشده.
2. **ویرایش کلید خروج نخ پس از مصرف**: شاخهٔ `POST nakh-khor` با `p.id>0` فقط موجودی کلید جدید را می‌سنجد؛ شرط معکوس‌کردن سابقهٔ چلهٔ برگشتی در آن دیده نشد (`main.go:2192-2241`)؛ نیاز به تست منفی و تصمیم سخت‌گیرانه. ریسک، نه اثبات خرابی رخ‌داده.
3. **تکرار رکورد گره برای همان چله/ماشین** محدود نمی‌شود؛ هیچ UNIQUE آن را نمی‌گیرد (`main.go:733`, validation skip same machine). تعداد رکورد/تأثیر آتی وابسته به تصمیم کسب‌وکار.
4. **`machine_consumption` snapshot کامل نیست در همهٔ مسیرها**: `nakhSalon` و `podCarryover` rebuild نمی‌کنند، ولی `consumptionMachines` زنده از `activeMachineStatus` می‌خواند (`main.go:1701-1707`, `5175-5280`). برای JoJo نباید snapshot کهنه ملاک `ALLOW` باشد.
5. **نبود سند reversal/audit trail ساختاری**: اصلاح‌ها update/delete فیزیکی‌اند؛ تاریخ بعضی اسناد در ویرایش بازنویسی می‌شود؛ `resetCycle` (admin) چند جدول را پاک می‌کند و `f_khor`، `loading_*`، `production_waste` و receiptهای offline را در پاک‌سازی خود ندارد (`main.go:4972-4994`). این قابلیت‌ها برای v1 باید فقط `GUIDE/WARN` باشند، نه BLOCK خودساخته.
6. **نبود شیفت/اپراتور/وضعیت پایدار ماشین** (N-04/N-05): نشست آفلاین، شیفت عملیاتی نیست؛ `close_all` رزرو و کد را آزاد نمی‌کند. هرگونه آزادسازی/تسویه ناموجود باید `UNKNOWN` و تصمیم مدیر باشد.
7. **مدل مالی/تولید شکاف دارد**: `h_rozmare` hard-delete است و همگام‌سازی روی sourceهای موجود ردیف می‌سازد؛ Issue #141 ریسک projection/core یتیم را توضیح می‌دهد. در این فاز من فقط اتصال را در کد بررسی کردم، نه ادعای بررسی کامل مالی/Production.
8. **UI بعضاً خطای fetch را با فهرست خالی یکی می‌کند** (`App.jsx:1074`, `1122-1128`). این برای جوجو خطر «۰ بودن ساختگی» دارد؛ باید `UNKNOWN` جدا شود.
9. **کنترل‌های security/tenant**: sessionها در حافظهٔ سرور و `search_path` per tenant با `MaxOpenConns(1)` + mutex؛ `requireMenu` روی مسیرها. این معماری یک محافظ سطح مسیر است، ولی تست نفوذ/بررسی role واقعی Postgres/financial RLS در این فاز انجام نشد (Issue #135 را به‌عنوان زمینه دیدم).

## 4. آنچه در کد «نیست» — `NOT_VERIFIED`

| ID | قابلیت مورد انتظار | یافته |
|---|---|---|
| N-01 | انتقال بین انبارها با سند `warehouse transfer` | هیچ route/جدول/فرم مستقل پیدا نشد؛ ورودی‌های فعلی انبار مبدأ/مقصد ندارند. `v_kh_moto` انتقال متفرقه است بدون اثر موازنهٔ وزنی. |
| N-02 | مرجوعی نخ خام از چله‌پیچ به‌عنوان سند جدا | فقط چلهٔ برگشتی (W-B02) سند دارد؛ مرجوعی پود سالن (W-D02) متفاوت است؛ اصلاح خروج، edit/delete است. |
| N-03 | سند reversal رسمی/وضعیت‌دار برای سندهای اصلی | پیدا نشد؛ اصلاح با overwrite/delete؛ `resetCycle` پیامدهای پاک‌سازی ناقص دارد. |
| N-04 | شیفت کارخانه: open/close، شیفت‌بندی، تسویهٔ رزرو پایان شیفت | جدول/route `shift` پیدا نشد. `offline_salon_sessions` فقط نشست دستگاه است. |
| N-05 | اپراتور/دستگاه ثابت روی ماشین، وضعیت پایدار ماشین، چند هم‌کار/سهم مالکیت | `user_salon`/`operator_name` فقط ثبت‌کننده‌اند؛ ماشین free-text و وضعیت مشتق از چله/گره است؛ مدل co-weaver/salary share پیدا نشد. تخصیص چند ردیف پود همین هم‌بافت ممکن است ولی مالکیت شریک را ثابت نمی‌کند. |

تعریف این‌ها به‌معنی «قابلیت در آینده لازم نیست» نیست؛ فقط در baseline فعلی مستند/پیاده نیستند.

## 5. گردش مرجع «ورود چله»: مقایسه با انتظار مدیر

ترتیب کلی مدیر با handlerها هم‌راستاست، ولی در چهار نقطه باید دقیق‌تر شود:

1. ورود نخ (W-A01) → خروج نخ برای چله‌کشی (W-A02، فقط `destination_type='warper'`) → خروج نورد خالی (W-B01) → ثبت چله (W-B02).
2. «ثبت چله» یعنی **برگشت نخ تبدیل‌شده به تار + شناسنامهٔ چله**؛ وزن چله با نخ ارسالی به همان چله‌پیچ/مالک/هم‌بافت/نخ مقایسه می‌شود. این ثبت، نخ را دوباره به موجودی انبار اضافه نمی‌کند.
3. ثبت چله به‌تنهایی «چلهٔ قابل گره» نمی‌سازد مگر `machin_chelle=''` و هیچ `gere` تاریخی نداشته باشد؛ پس از گره، همان ستون پر می‌شود.
4. «برگشت نورد خالی» سند جدا/دکمه نیست؛ از وجود چله‌ای با نورد/چله‌پیچ و تاریخ/شناسهٔ بعد از خروج مشتق می‌شود. N-01/N-02 را با این اشتباه نکن.
5. فهرست گره شرط وزن/کیفیت را اضافه نمی‌کند؛ اگر مدیر «تمامیت عملیاتی» بیشتر می‌خواهد، **PROPOSED** است و باید rule approval بگیرد.

## 6. آفلاین: نتیجهٔ کوتاه‌شده و مسئولیت‌های جوجو

- PWA فعلی فقط `production_roll` را آفلاین می‌پذیرد؛ مهاجرت schema محلی و outbox با UUID/idempotency/لفتٔ کد/رزرو پود پیاده شده است.
- `pending`/`sending`/`rejected` پذیرش نیستند. فقط receipt سرور `synced`؛ خطای شبکه/قطعی کد را «رد قطعی» نکن.
- retry با همان UUID/payload؛ rejected با review/ویرایش و UUID جدید روی همان کد؛ `IDEMPOTENCY_KEY_REUSED` ممنوعیت قطعی.
- session pause/close_all رزرو/کد را آزاد نمی‌کند؛ close_all با صف حل‌نشده 409.
- snapshot تخمینی؛ `UNKNOWN` روی خطای خواندن/کهنگی؛ هیچ شاهد live از دادهٔ قدیمی ادعا نکن.
- قاعده‌های «reversal»/«shift settlement»/«co-weaver» برای آفلاین وجود ندارند.

## 7. GitHub/سرور و زمینهٔ مالی

- **GitHub:** repository public با `origin/main` روی `2358cc1` در snapshot؛ PM های اصلی open. GitHub Actions برای این SHA publish/firewall/deploy (رابطهٔ زمان ثبت شده) موفق‌اند؛ اما CI سبز = قبولی گیت‌های خودکار، نه صحت داده.
- **سرور:** بررسی فقط GETهای عمومی؛ `health` عملیاتی `ok:true`، پرتال 200، مسیر PWA 200. مقدار service/date برگردانده شد؛ min‑commit/image digest قابل اثبات نبود، no login/no production query. به‌همین دلیل «Production روی کد baseline» `NOT_VERIFIED`.
- **مالی:** context از `financial/internal/presentation/handler/operational_expense_auto_sync.go`, router مالی، قرارداد Viora و Issue #141. `h_rozmare` در زمان GET فضای مالی همگام می‌شود؛ projection هزینه/گردش + typed core transaction `OP-<id>` ایجاد می‌شود؛ حذف/ویرایش هزینه مسیر reversal/update مستقل ندارد. این یک زمینهٔ معماری است، نه audit کامل مالی. JoJo v1 فقط عملیاتی است و حق نوشتن مالی ندارد.

## 8. JOJO: تصمیم طراحی (بدون پیاده‌سازی)

- **جایگاه:** GUIDE + CONTROLLER؛ در v1 فقط GUIDE. کنترل‌های قطعی آینده در Backend، با rule مصوب و تست.
- **هسته:** Context از tenant/session/ صفحه/سند فعلی → Facts از اسناد واقعی با `as_of` → Rule Engine قطعی → پیام فارسی → CTA به tab موجود با حفظ فرم → بازخوانی سند.
- **وضعیت:** completed/current/remaining/unknown؛ «completed» فقط با سند؛ هیچ‌چیز از بازدید صفحه استنتاج نمی‌شود.
- **آواتار:** دکمهٔ کوچک شناور با open/close، drawer/bottom-sheet، بدون modal اجباری؛ نشانگر برای هر وضعیت؛ RTL و a11y.
- **مدل داده:** Ruleهای نسخه‌دار با evidence/owner/status/freshness/tests؛ هیچ Approvedی در این فاز نیست.
- **بنچمارک ۵۰:** ۵۰ نمونه از کاتالوگ ثانویه 101 systems؛ الگوهای قابل انتقال: سادگی workflow، least privilege، deterministic policy، شاهد و eval، HITL، explanation، ground truth از ابزار، tool contract، عدم auto-write. این بنچمارک، ادعای بررسی دست‌اول محصولات یا رتبه‌بندی نیست.
- **حق نشستن/پیش‌قدم:** جوجو در v1 حق نوشتن ندارد؛ `ALLOW` او مجوز Backend نیست؛ `UNKNOWN` باید صریح نمایش داده شود؛ هیچ LLM در تصمیم مالی/امنیتی/موجودی مداخله ندارد.

## 9. آزمون‌ها، فایرول و اعتبارسنجی

### 9.۱ آنچه اجرا شد (روی محیط توسعه، بدون Production)

| دستور/بررسی | نتیجه |
|---|---|
| `go test ./cmd/server -count=1` در `operational_cycle_go` | PASS؛ خروجی `ok textile-operational-cycle/cmd/server ...` (یک بار 36.412s، پس از به‌روزرسانی baseline آزمون کامل دوباره). |
| `go test ./... -count=1` در `operational_cycle_go` (baseline نهایی) | PASS (exit 0)؛ `cmd/legacysync`، `cmd/server` و `internal/factorylease` موفق؛ `cmd/importdb` testless. `cmd/server` در این اجرا 164.021s. |
| `go test ./... -count=1` در `portal_server` | PASS (exit 0)؛ `textile_erp_portal` (9.094s) و `textile_erp_portal/tools/hardener` (0.901s). |
| `go test ./... -count=1` در `financial` | PASS (exit 0)؛ مجموعهٔ packageهای آزمون‌شده موفق؛ این یک اجرای default است و تأیید آزمون‌های نیازمند PostgreSQL/سرویس خارجی نیست. |
| `bash fw.sh verify` با Git Bash 5.2.37 | PASS (exit 0)؛ همهٔ self-test‌ها PASS و guardها خروجی 0 دادند. (صدور هشدارهای ledger-allowlisted جزء رفتار فعلی گارد است.) |
| `git diff --check` (برای فایل‌های مرحله‌بندی‌شده) | پس از `git add` در انتها PASS شد؛ جزئیات وضعیت نهایی در جمع‌بندی همین گزارش/گیت شاخه آمده است. |
| PWA `npm test` / build PWA / build وب عملیاتی | **اجرا نشد**: `node_modules` در دو پوشهٔ web و offline_salon_web و financial/web وجود ندارد؛ طبق محدودیت فاز صفر هیچ وابستگی نصب نشد. Node v24.18.0 موجود بود؛ `npm test` بدون نصب ممکن نیست. |
| PostgreSQL integration tests | **اجرا نشد / SKIP** چون `TEST_POSTGRES_DSN` تنظیم نشده بود. `TestPostgresFormulaListSupportsNamedMachines`, `TestPostgresOfflineCoordinator`, `TestPostgresOperationalTenantIsolation` با `go test -v -run TestPostgres` به‌صورت SKIP ظاهر شدند. PR #200 assertion تازه‌ای به همان `TestPostgresOperationalTenantIsolation` اضافه کرد؛ اجرای SQLite جایگزین تأیید PostgreSQL/tenant isolation واقعی نیست. |

### 9.۲ پروتکل دقیق آزمون / محدودیت

- `go test ./cmd/server -list '^Test'` نام تست‌ها را خواند. کد تست‌ها تغییر داده نشد. تست‌های server از پایگاه‌های موقت/درون‌حافظه و `httptest` استفاده می‌کنند؛ هیچ داده/سرویس Production درگیر نبود.
- تعداد توابع تست سرور در لیست `go test ./cmd/server -list '^Test'`: ۱۱۷ (شامل زیرتست‌ها نیست). این عدد پوشش همهٔ حالت‌های ممکن نیست.
- طبق `fw.sh`: `verify = self-tests + guard`. `fw.sh verify-full` (اگر اجرا شود) همهٔ Go test سه ماژول را هم اجرا می‌کند.
- تست‌های JS/PWA به دلیل نبود وابستگی‌ها اجرا نشدند؛ این «PASS» نیست. هیچ `npm ci`، `npm install`، build یا نصب ابزار جدیدی انجام نشد.
- آزمون UI مرورگر واقعی/موبایل/چند دستگاه در این فاز انجام نشد؛ ادعای UX ذیل «طراحی» است نه «تأیید اجرا».

### 9.۳ شاهدها و آستانه‌ها

- شواهد اصلی در بخش ۲ و فایل‌های `MASTER-WORKFLOW-MAP`/`OPERATIONAL-STATES`/`WORKFLOW-EXCEPTIONS` با شماره‌خط آمده‌اند.
- `JOJO-RULE-CATALOG`: ۷۰ ردیف، ۴۳ `BACKEND_OBSERVED`، ۲۷ `PROPOSED` (شامل یک controller پیشنهادی)؛ **۰ Approved، ۰ فعال، ۰ BLOCK مجاز از جوجو**.
- ۵ شکاف N-01..N-05 هیچ‌کدام `VERIFIED` نشده و هرگز نباید مبنای `ALLOW`/`BLOCK` جوجو شوند.

## 10. فایل‌های ایجاد/تغییرکرده

فقط فایل‌های زیر در worktree شاخهٔ مستقل اضافه شدند (بدون تغییر فایل عملیاتی):

1. `docs/operational-supervisor/MASTER-WORKFLOW-MAP.fa.md`
2. `docs/operational-supervisor/WORKFLOW-DEPENDENCIES.fa.md`
3. `docs/operational-supervisor/OPERATIONAL-STATES.fa.md`
4. `docs/operational-supervisor/WORKFLOW-EXCEPTIONS.fa.md`
5. `docs/operational-supervisor/OFFLINE-WORKFLOW-MAP.fa.md`
6. `docs/operational-supervisor/JOJO-RULE-CATALOG.fa.md`
7. `docs/operational-supervisor/JOJO-UX-SPEC.fa.md`
8. `docs/operational-supervisor/JOJO-IMPLEMENTATION-ROADMAP.fa.md`
9. `docs/operational-supervisor/PHASE-0-AUDIT-REPORT.fa.md`
10. `docs/operational-supervisor/PROJECT-STATUS.fa.md`
11. `docs/operational-supervisor/JOJO-AGENTIC-50-BENCHMARK.fa.md` (افزودهٔ خواستهٔ بنچمارک ۵۰ نمونه)

فایل‌های قبلی مخزن تغییر محتوایی نکرده‌اند. commit محلی مستندات روی شاخهٔ مستقل ثبت شده است؛ هیچ push/merge/deploy انجام نشد. هیچ migration، DB، inventory، environment/setting یا Production لمس نشد.

## 11. مواردی که باید «نمی‌دانیم» را نگه داریم

- صحت و کامل بودن داده‌های Production و اینکه کدام rule روی داده واقعی چند بار خطا می‌دهد.
- SHA/تصویر دقیق مستقر در Production (GET سلامت این را نمی‌دهد).
- نقش واقعی PostgreSQL/RFCهای RLS مالی (مرتبط با Issue #135) و امنیت کامل multi-tenant در برابر مهاجم.
- همهٔ حالت‌های چند مرورگر/دستگاه واقعی/نصب PWA/ارتقا/قطع برق.
- درستی همهٔ گزینه‌های UI در ویرایش‌های تاریخی (فقط مسیرهای اصلی با کد/تست پوشش‌دار).
- صحت کامل مسیرهای financial/projection/core برای حذف/ویرایش هزینه (Issue #141؛ کد جاری در این فاز تحلیل سطحی شد).
- مدل عملیاتی مدیر برای شیفت/co-weaver/اپراتور/ماشین؛ نیاز به تأیید انسانی.

## 12. تصمیم و درخواست بازبینی

برای ورود به مرحلهٔ بعدی، مدیر/مالک باید:

1. نقشهٔ ۱۸ گردش و ۵ شکاف N-01..N-05 را با دانش کارخانه تطبیق دهد و موارد اشتباه/ناقص را علامت بزند.
2. تصمیم‌های D-01..D-08 در `PROJECT-STATUS.fa.md` را پاسخ دهد؛ به‌ویژه سیاست گرهٔ مجدد، اصلاح/ابطال، شیفت و co-weaver.
3. اجازهٔ passage G0/G1/G2 را برای پایلوت «ورود چله → گره» و سپس «ثبت طاقهٔ سالن» ثبت کند.

**تا آن زمان:** هیچ آواتار، Rule Engine، Controller، migration، یا کد عملیاتی ساخته/فعال نمی‌شود. پس از تأیید، ترتیب `Usecase discovery → approval → brain → UI → controls` در `JOJO-IMPLEMENTATION-ROADMAP.fa.md` ملاک است.

## پیوست — شاهدهای اصلی برای بازبینی لازم

| موضوع | فایل/بخش |
|---|---|
| Routes و requireMenu/auth | `operational_cycle_go/cmd/server/main.go:507-625` |
| schema core و migration | `operational_cycle_go/cmd/server/main.go:720-870` |
| نخ انبار/چله/گره/نخ سالن/نورد | `main.go:1730-2382`؛ `chelle_return.go`؛ `empty_beam_return.go`؛ `gere_assignment.go` |
| تولید/فرمول/انبار/ضایعات | `main.go:2526-2851`, `3704-3865`, `4972-5052`؛ `salon_material_stock.go`؛ `salon_weft_stock.go`؛ `salon_weft_carryover.go`؛ `machine_formula.go` |
| خروج/بارگیری | `main.go:2853-3523`؛ `loading_test.go`؛ `out_invoice_unlimited_test.go` |
| آفلاین | `offline_salon_web/src/{db,sync,domain}`؛ `cmd/server/offline_salon_*.go`؛ `docs/OFFLINE_SALON_PHASE1.md` |
| مالی | `financial/internal/presentation/handler/operational_expense_auto_sync.go`؛ `financial/internal/presentation/router/router.go:44,110-120`؛ `docs/architecture/VIORA-INTELLIGENCE-CONTRACT.md` |
| تست‌های کلیدی | `operations_acceptance_test.go`, `beam_formula_test.go`, `machine_formula_apply_test.go`, `gere_assignment_test.go`, `chelle_return_test.go`, `salon_weft_stock_test.go`, `salon_stock_rules_test.go`, `weight_precision_test.go`, `loading_test.go`, `offline_salon_*_test.go` |
| GitHub و CI | GitHub issue و Actions URLهای بخش ۲.۲؛ runهای `publish-images`/`deploy-vps` برای `2358cc1` در snapshot |

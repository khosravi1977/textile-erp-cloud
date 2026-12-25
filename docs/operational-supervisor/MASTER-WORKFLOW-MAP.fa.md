# نقشهٔ جامع گردش‌های عملیاتی Textile ERP — فاز صفر

> **مبنای شواهد:** `khosravi1977/textile-erp-cloud`، شاخهٔ کاری `jojo/phase0-workflow-discovery`، commit `2358cc1fd0a047301fa12b32226f8b43306317d2` (۲۵ دسامبر ۲۰۲۶ / ۱۴۰۵/۱۰/۰۴). این SHA در پایان کشف از `origin/main` گرفته شد؛ تغییر نسبت به `2f641be` فقط افزودن یک تست PostgreSQL بود و خطوط handlerها/UI تغییر نکرد.
> **دامنه:** کشف ایستای کد و پایگاه داده در مخزن. GETهای عمومی `/health` و `/operational/offline-salon/` نیز در همین روز بررسی شدند؛ هیچ ورود، پرس‌وجوی داده مشتری، تغییر تنظیمات، deploy یا test دستی روی Production انجام نشد.
> **تعریف `VERIFIED` در این فاز:** «این ادعای محدود، با کد/آزمون موجود در baseline اثبات شده است». این واژه به‌معنای تأیید دانش عملیاتی مدیر یا مجوز انتشار نیست. همهٔ گردش‌ها تا تأیید صاحب کار، `REVIEW_REQUIRED` هستند.
> **قاعدهٔ تصمیم:** تصمیم‌های ایمنی و مالی باید قطعی و سمت Backend اجرا شوند؛ مدل زبانی مرجع تصمیم نیست. این سند فقط دانش فاز صفر است و هیچ موتور، آواتار یا control جدیدی پیاده نشده است.

**اختصار شاهد در همهٔ جدول‌ها:** `main.go` = `operational_cycle_go/cmd/server/main.go`؛ `App.jsx` = `operational_cycle_go/web/src/App.jsx`؛ نام‌های `offline_salon_*.go` و بقیهٔ فایل‌های `.go` در `operational_cycle_go/cmd/server/` هستند؛ `src/...` در بخش PWA نسبت به `operational_cycle_go/offline_salon_web/` است. هر جا مسیر کامل آمده، همان مسیر کامل معتبر است.

## 1. خلاصهٔ اجرایی

۱۰ خانواده شناسایی شد: هشت خانوادهٔ خواسته‌شده (A تا H) و دو خانوادهٔ واقعیِ مرزی که باید برای ناظر دیده شوند: خروج محصول (I) و پیوند مالی (J).

**۱۸ ردیف گردش/کنترل** با شواهد کد ثبت شده است: ۱۶ مسیر نوشتن و ۲ مسیر خواندن/تشخیص. همه از نظر شواهد کد VERIFIED و از نظر تأیید کسب‌وکار `REVIEW_REQUIRED` هستند. پنج قابلیت مورد انتظار در کد پیدا نشد و `NOT_VERIFIED` ثبت شده‌اند (بخش ۴).

سه نکتهٔ معماری که مستقیماً بر طراحی جوجو اثر دارند:

1. **دفترِ موجودی، سندِ مستقل نیست.** برای نخ انبار، موجودی با `SUM(nakh_vor) - SUM(|nakh_khor|) - SUM(w_nakh_salon)` در ابعاد مالک، هم‌بافت و نوع نخ محاسبه می‌شود؛ برای تار، وزن چله منهای مصرف و ضایعات؛ برای پود، جمع تخصیص‌های مثبت/منفی همان ماشین/چله/هم‌بافت منهای مصرف و ضایعات. `machine_consumption` یک snapshot مشتق‌شده است، نه مرجع حقیقت.
2. **بیشتر سندها state ستون ندارند.** وضعیت‌های «برگشته»، «چلهٔ فعال»، «قابل گره» و «باقیمانده» غالباً از joinها و قواعد مشتق می‌شوند. خواندن نام ستون یا متن UI به‌تنهایی شاهد وضعیت نیست.
3. **اپراتور می‌تواند اشتباه را با edit/delete درجا اصلاح کند؛ سند reversal واقعی وجود ندارد.** بعضی حذف‌ها محافظت‌شده‌اند (مصرف، فاکتور، بارگیری) و بعضی نه. این تفاوت باید در قواعد جوجو صریح باشد و `BLOCK` فقط روی Backend معتبر باشد.

## 2. نقشهٔ ماژول‌ها و مرز تناظر

| لایه | محل واقعی | یافتهٔ اصلی |
|---|---|---|
| منوی عملیاتی | `operational_cycle_go/web/src/App.jsx` | در baseline فعلی `2f3b980`، منو ۲۱ تب دارد و `reports` صفحهٔ واقعی `ReportsPro2` است (`App.jsx:3346`)؛ یادداشت قدیمی «placeholder» در snapshot فاز صفر دیگر معتبر نیست. |
| Backend عملیاتی | `operational_cycle_go/cmd/server/main.go:507-565` | `http.ServeMux` و `requireMenu`؛ handlerهای عملیاتی در همان فایل و فایل‌های `cmd/server/*.go` هستند. |
| دادهٔ عملیاتی | `operational_cycle_go/cmd/server/main.go:720-870` | DDL/ALTER در `migrate()`؛ PostgreSQL برای هر مستأجر schema جدا (`main.go:333-415`) و SQLite برای توسعه/ورود داده. |
| سالن آفلاین | `operational_cycle_go/offline_salon_web/` + `cmd/server/offline_salon_*.go` | فقط ثبت `production_roll` آفلاین، با SQLite WASM، Outbox، lease کد، رزرو پود و نشست دستگاه. |
| خروج محصول | `operational_cycle_go/cmd/server/main.go:3084-3523` | `loading_sessions` + `loading_session_items` + `loading_reservations` و `f_khor`؛ بارگیری تلفنی و فاکتور خروج. |
| زمینهٔ مالی | `financial/` و `operational_cycle_go/cmd/server/main.go:3527-3657` | `h_rozmare` (هزینهٔ عملیاتی) هنگام GET فضای مالی همگام می‌شود؛ همهٔ رخدادهای تولید به دفتر مالی متصل نیستند. |
| فرایندهای پشتیبان | `.github/workflows/`، `portal_server/main.go`، `deploy/production/` | portal مسیر `/operational/*` را پس از کنترل دسترسی ماژول proxy می‌کند؛ استقرار از `publish-images` → `deploy-vps`. نتیجه‌های CI فقط شاهد همان workflow هستند، نه تصدیق محتوای داده یا صحت کسب‌وکار. |

## 3. مدل گردش‌ها

راهنمای ستون‌ها: «موجودی» یعنی اثری که handler واقعاً روی موازنه محاسباتی می‌گذارد، نه نام جدول. «الزام دسترسی» یعنی menu key روی route؛ در نشست محلی، `admin` از `requireMenu` عبور می‌کند؛ در نشست Portal، `MenuKeys` نشست باید همان منو یا `*` را داشته باشد (`main.go:584-609`، `684-700`). اطلاعات نقش/tenant در نشست سمت سرور نگه داشته می‌شود (`main.go:1194-1269`).

### خانوادهٔ A — انبار نخ

#### W-A01 — ورود نخ به انبار

| ستون | مقدار |
|---|---|
| Workflow ID | W-A01 |
| Process name | ثبت/ویرایش/حذف ورود نخ (nakh_vor) |
| Starting point | تب «ورود نخ»؛ `POST /api/nakh-vor` یا `DELETE /api/nakh-vor/{id}` |
| User role | دارندهٔ menu key `nakh-vor` |
| Source tab/page | `ورود نخ` (`App.jsx:991-1025`) |
| Input data | هم‌بافت نخ، وزن، مشتری (`mosh_id`)، نوع نخ (`nakh_id`)؛ ID در ویرایش/حذف |
| Preconditions | مشتری و نوع نخ باید در اطلاعات اولیه وجود داشته باشند؛ هم‌بافت غیرخالی؛ `weight > 0`؛ در ویرایش/حذف، ماندهٔ بعد از تغییر در کلید مالک/هم‌بافت/نخ منفی نشود |
| Created document | ردیف `nakh_vor`؛ ویرایش یا حذف فیزیکی همان ردیف نیز مجاز است، فقط اگر موازنهٔ کلید منفی نشود |
| Database tables | `nakh_vor`؛ مشتری/نخ از `mosh_name`/`nakh_name`؛ اثر روی محاسبهٔ `nakh_khor`/`nakh_salon` |
| Backend API/handler | `POST /api/nakh-vor` → `nakhVor`؛ `DELETE /api/nakh-vor/{id}` → `nakhVorByID`؛ `warehouseYarnBalance` (`main.go:1730-1818`) |
| Inventory impact | +وزن ورود در کلید (مالک، هم‌بافت، نوع نخ)؛ تاریخ ثبت برای سند جدید `jalaliToday()` است. منفی‌شدن کل موازنه در حذف/ویرایش با 409/400 متوقف می‌شود. |
| State transition | وضعیت ذخیره‌شده ندارد؛ سند ثبت‌شده قابل ویرایش و حذف است، مشروط به کنترل موازنه. |
| Next process | W-A02 برای خروج به چله‌پیچ/مقصد دیگر یا W-D01 برای نخ سالن |
| Next eligible page | «خروج نخ» یا «ورود نخ سالن»؛ صفحه فقط راهنمای مسیر است، نه اثبات انجام مرحله. |
| Exception paths | ورودی نامعتبر/شناسهٔ ناموجود → 400؛ حذف با موازنهٔ منفی → 409؛ رکورد حذف‌شده → `writeSave` موفق بدون 404 (رفتار فعلی). |
| Offline behavior | نه؛ فقط API آنلاین و ذخیرهٔ سنتی در دیتابیس سرور. PWA فعلی ورود نخ ندارد. |
| Permission requirements | `requireMenu("nakh-vor", ...)` روی `main.go:519-520` |
| Evidence | `main.go:1730-1818`؛ `App.jsx:991-1025`؛ تست‌های `operations_acceptance_test.go:147-187` (موازنه/محدودیت خروج) |
| Confidence | HIGH (handler + فرم + آزمون مستقیم موازنه) |
| Approval status | REVIEW_REQUIRED |

#### W-A02 — خروج نخ از انبار

| ستون | مقدار |
|---|---|
| Workflow ID | W-A02 |
| Process name | خروج نخ به چله‌پیچ یا مشتری/مصرف دیگر (`nakh_khor`) |
| Starting point | تب «خروج نخ»؛ `POST /api/nakh-khor` |
| User role | دارندهٔ menu key `yarn-out` |
| Source tab/page | خروج نخ (`App.jsx:2088-2205`) |
| Input data | هم‌بافت، وزن خروج، مالک نخ/مشتری (`owner_mosh`)، مقصد (`mosh_name`)، نوع نخ، نوع مقصد (`warper`/`other`) |
| Preconditions | هم‌بافت/مالک/نخ غیرخالی؛ وزن > 0؛ مقصد یکی از دو نوع مجاز؛ موازنهٔ انبار در ابعاد مالک/هم‌بافت/نخ ≥ وزن |
| Created document | ردیف `nakh_khor` با `w_vor_nakh_khor` منفی. «مالک» در `owner_mosh_nakh_khor` و «مقصد» در `moshname_nakh_khor` ذخیره می‌شود. |
| Database tables | `nakh_khor`؛ کنار `nakh_vor` و `nakh_salon` موازنهٔ انبار را می‌سازد |
| Backend API/handler | `nakhKhor` و `nakhKhorByID` (`main.go:2183-2263`)؛ `warehouseYarnBalance` |
| Inventory impact | −وزن از موازنهٔ مالک/هم‌بافت/نخ؛ برای مقصد `warper`، «مانده نزد چله‌پیچ» با وزن چله‌های برگشتی همان چله‌پیچ/مالک/هم‌بافت/نخ مقایسه می‌شود. |
| State transition | وضعیت ندارد؛ ویرایش/حذف فیزیکی؛ حذف خروجی‌ای که در چله مصرف شده با 409 رد می‌شود. |
| Next process | W-B02 برای چلهٔ برگشتی از چله‌پیچ؛ یا ثبت خروج مقصد دیگر بدون سند مصرف تفصیلی |
| Next eligible page | «ورود چله» (برای destination=warper) |
| Exception paths | موجودی ناکافی → 400؛ حذف خروجی مصرف‌شده → 409؛ نوع مقصد نامعتبر → 400. ویرایش کلید خروجی بدون کنترل سابقهٔ consumo در handler جدید نیست (ریسک نیازمند آزمون؛ بخش استثناها). |
| Offline behavior | نه |
| Permission requirements | `requireMenu("yarn-out", ...)`؛ صفحهٔ ماندهٔ چله‌پیچ از `/api/warper-yarn-balance` همان key (`main.go:530`) |
| Evidence | `main.go:2183-2263`؛ `App.jsx:2088-2205`؛ `main.go:5338-5390`؛ `main.go:1809-1843`؛ `operations_acceptance_test.go:163-187` |
| Confidence | HIGH برای جریان اصلی؛ MEDIUM برای ریسک ویرایش کلید (فقدان شرط، بدون بازتولید) |
| Approval status | REVIEW_REQUIRED |

#### W-A03 — خواندن موازنهٔ نخ انبار (خواندنی)

| ستون | مقدار |
|---|---|
| Workflow ID | W-A03 |
| Process name | محاسبه/نمایش موجودی نخ انبار بر حسب مالک، هم‌بافت و نوع نخ |
| Starting point | `GET /api/nakh-khor?inventory=1`، `GET /api/nakh-vor`، `GET /api/warper-yarn-balance` یا محاسبهٔ داخلی پیش از نوشتن |
| User role | menu key `yarn-out` برای endpoint موجودی؛ دادهٔ «ورود نخ» با `nakh-vor` |
| Source tab/page | «خروج نخ»: جدول موجودی دقیق و «گزارش مانده نخ نزد چله‌پیچ» (`App.jsx:2088-2205`) |
| Input data | فیلترهای اختیاری مالک، هم‌بافت، نوع نخ، چله‌پیچ |
| Preconditions | هیچ state ذخیره‌شده‌ای خوانده نمی‌شود؛ مجموع‌ها از اسناد/بازآرایی می‌آیند |
| Created document | ندارد |
| Database tables | `nakh_vor`، `nakh_khor`، `nakh_salon`، `chelle` (برای مانده نزد چله‌پیچ) |
| Backend API/handler | `yarnInventory`، `warperYarnBalances`، `warperYarnBalance` (`main.go:5136-5166`, `5338-5390`)؛ `warehouseYarnBalance`/`warperYarnAmounts` (`main.go:1809-1843`)؛ `GET /api/nakh-khor?inventory=1` (`main.go:2186-2188`) |
| Inventory impact | ندارد؛ خواندن محاسبه‌شده است. `warehouseYarnBalance` در مسیر نوشتن نیز به‌عنوان گارد به کار می‌رود. |
| State transition | ندارد |
| Next process | W-A02، W-D01 یا نمایش هشدار کمبود؛ نتیجهٔ خواندن به‌تنهایی «انجام گردش» نیست. |
| Next eligible page | «خروج نخ»، «ورود نخ سالن» |
| Exception paths | خطای DB در برخی گزارش‌ها می‌تواند به صفر ادغام نشود و در `warperYarnBalance` به `fail(500)` برگردد؛ دادهٔ خالی از خطا باید با احتیاط تفسیر شود. |
| Offline behavior | PWA آوردهٔ موجودی را در snapshot می‌گیرد و تخمین محلی می‌زند؛ مرجع نیست. |
| Permission requirements | `yarn-out` برای `/api/nakh-khor` و `/api/warper-yarn-balance`؛ `nakh-vor` برای لیست ورود |
| Evidence | `main.go:5136-5166`, `5338-5390`, `2183-2191`, `1809-1818`؛ `offline_salon_web/src/domain/stock.js` |
| Confidence | HIGH برای ابعاد موازنه؛ MEDIUM برای صحت گزارش‌های aggregate در حالت‌های ناسازگار |
| Approval status | REVIEW_REQUIRED |

### خانوادهٔ B — چله‌کشی، نورد و چله

#### W-B01 — خروج نورد خالی

| ستون | مقدار |
|---|---|
| Workflow ID | W-B01 |
| Process name | خروج نورد خالی به چله‌پیچ (`empty_beam_out`) |
| Starting point | تب «خروج نورد خالی»؛ `POST /api/empty-beam-out` |
| User role | menu key `empty-beam-out` |
| Source tab/page | خروج نورد خالی (`App.jsx:2207-2274`) |
| Input data | `beam_id` (کد نورد)، `warper_id` (چله‌پیچ)، توضیح |
| Preconditions | شناسهٔ نورد/چله‌پیچ معتبر؛ برای نورد انتخاب‌شده «خروج باز» دیگری وجود نداشته باشد. خروج باز با وجود چلهٔ برگشتی با همان نورد، چله‌پیچ، تاریخ ≥ خروج و `id_chelle > chelle_id_at_exit` از بین می‌رود. |
| Created document | `empty_beam_out` با `chelle_id_at_exit = MAX(id_chelle)` در زمان خروج (برای تشخیص چرخه‌های بعدی) |
| Database tables | `empty_beam_out`؛ `kod_navard`/`chellepich` برای نام/شناسه؛ وضعیت برگشت مشتق از `chelle` |
| Backend API/handler | `emptyBeamOut` و `emptyBeamOutByID` (`main.go:2265-2382`)؛ `emptyBeamPendingMatch` (`empty_beam_return.go:5-18`) |
| Inventory impact | «آماری/فیزیکی نورد» است، نه کاهش/افزایش مقدار وزنی انبار. UI هم صریح می‌گوید «فقط آماری و اثر مالی ندارد» (`App.jsx:2227`). |
| State transition | `نزد چله‌پیچ` ↔ `برگشته` فقط در GET محاسبه می‌شود (خط 2295-2298)؛ ستون status ندارد. |
| Next process | W-B02 |
| Next eligible page | «ورود چله»؛ `ChelleBeamSelect` خروج‌های باز همان نورد/چله‌پیچ را می‌خواند |
| Exception paths | خروج دوم برای نوردی که خروج باز دارد → 409؛ حذف `empty_beam_out` محافظ مصرف/برگشت ندارد و برخلاف قاعدهٔ traceability است. |
| Offline behavior | نه |
| Permission requirements | `requireMenu("empty-beam-out", ...)` (`main.go:533-534`) |
| Evidence | `main.go:2265-2382`, `empty_beam_return.go:5-18`؛ `App.jsx:2207-2274`؛ `main_test.go` اطراف 382 (خروج باز تکراری)؛ `chelle_return_test.go` |
| Confidence | HIGH برای تشخیص برگشت؛ HIGH برای فقدان گارد حذف (خواندن کد) |
| Approval status | REVIEW_REQUIRED |

#### W-B02 — ورود چلهٔ آماده و ثبت شناسنامه

| ستون | مقدار |
|---|---|
| Workflow ID | W-B02 |
| Process name | ورود/ویرایش/حذف چله آماده از چله‌کشی (`chelle`)؛ برگشت نورد خالی به‌صورت مشتق |
| Starting point | تب «ورود چله»؛ `POST /api/chelle`؛ سپس `GET /api/chelle/returnable-beams` در UI برای پرکردن انتخابگر |
| User role | menu key `chelle` |
| Source tab/page | ورود چله (`App.jsx:1029-1066`) |
| Input data | شمارهٔ چله، نوع نخ، وزن چله، چله‌پیچ، مشتری/مالک، هم‌بافت چله، نورد (`kod_navard_id`)، در ویرایش `beam_exit_id` |
| Preconditions | نورد/نخ/چله‌پیچ/مالک شناسه‌های معتبر؛ شمارهٔ چله یکتا (case-insensitive)؛ وزن > 0؛ نخ به همان چله‌پیچ/مالک/هم‌بافت/نوع در `nakh_khor` وجود دارد؛ وزن ثبت‌شده از کل ارسال‌شدهٔ همان کلید بیشتر نشود؛ برای سند جدید یا تغییر نورد/چله‌پیچ باید یک «خروج باز» از `empty_beam_out` با همین نورد و چله‌پیچ وجود داشته باشد. |
| Created document | `chelle`؛ برای سند جدید `machin_chelle=''` (هنوز به ماشین وصل نیست). برگشت نورد سند جداگانه ندارد؛ از تطبیق چله مشتق می‌شود. |
| Database tables | `chelle`، `empty_beam_out`، `nakh_khor`، `kod_navard`، `chellepich`، `mosh_name`، `nakh_name` |
| Backend API/handler | `chelle`/`chelleByID` (`main.go:1845-1928`)، `chelleReturnableBeams` و `saveChelleReturn` (`chelle_return.go:11-131`) |
| Inventory impact | وزن چله مصرف/برگشت نخ چله‌پیچ را از `warperYarnAmounts` افزایش می‌دهد (تارِ تشکیل‌شده). موازنهٔ انبار از طریق `nakh_khor` قبلی قبلاً کم شده است؛ خود چله یک سند تبدیل/بازگشت تار است، نه ورود دوبارهٔ نخ به انبار. |
| State transition | ثبت (`machin_chelle=''`) → پس از گره `machin_chelle` ممکن می‌شود (W-C01)؛ ویرایش/حذف با محدودیت؛ `machin_chelle` یک denormalization مشتق‌شده از گره است. |
| Next process | W-B03/W-C01 (در صورت داشتن ماشین) یا ویرایش؛ W-D/E پس از گره |
| Next eligible page | «گره» (در فهرست چله‌های قابل انتخاب) زمانی که `machin_chelle=''` و هیچ رکورد گره تاریخی متناظر نباشد |
| Exception paths | شماره تکراری → 400؛ نبود خروج باز → 409؛ وزن بیش از مانده نزد چله‌پیچ → 400؛ کاهش وزن زیر تار مصرف‌شده/ضایعات → 409؛ حذف چله با ارجاع گره/سالن/تولید/ضایعات → 409 (`main.go:1902-1927`). |
| Offline behavior | نه (فقط ثبت سالن آفلاین `production_roll` پیاده شده است). |
| Permission requirements | `requireMenu("chelle", ...)` روی `main.go:521-523` |
| Evidence | `main.go:1845-1928`, `chelle_return.go:23-131`, `empty_beam_return.go:5-18`؛ `App.jsx:1029-1066` و `ChelleBeamSelect.jsx`؛ `operations_acceptance_test.go:237-324,349-370`؛ `chelle_return_test.go` |
| Confidence | HIGH |
| Approval status | REVIEW_REQUIRED |

#### W-B03 — فهرست چلهٔ قابل گره (خواندنی/تشخیصی)

| ستون | مقدار |
|---|---|
| Workflow ID | W-B03 |
| Process name | قابلیت انتخاب چله در فرم گره |
| Starting point | `GET /api/gere?available=1`؛ در UI هنگام باز شدن تب گره و بعد از هر save |
| User role | menu key `gere` |
| Source tab/page | فراخوانی `api('/gere?available=1')` در `Gere` (`App.jsx:1070-1108`) |
| Input data | ندارد؛ نتیجه به انتخاب `chelle_id` در فرم می‌رود |
| Preconditions | طبق SQL: `COALESCE(machin_chelle,'')=''` و هیچ رکورد `gere` (متصل با `chelle_id_gere` یا legacy با شماره چله) وجود نداشته باشد؛ نتیجه بر اساس `id_chelle` نزولی است. |
| Created document | ندارد |
| Database tables | `chelle`، `gere` |
| Backend API/handler | `gere` در شاخهٔ `available=1` (`main.go:1930-1937`)؛ ثابت `gereAvailableQuery` (`gere_assignment.go:10-24`) |
| Inventory impact | ندارد |
| State transition | «قابل گره» یک state ذخیره‌شده نیست؛ با تغییر `machin_chelle` یا وجود گره مشتق می‌شود. برداشتن آخرین رکورد گره می‌تواند چله را دوباره وارد این فهرست کند. |
| Next process | W-C01 |
| Next eligible page | «گره»؛ شماره چله در Select نمایش داده می‌شود |
| Exception paths | چله‌ای که قبلاً به ماشین دیگری گره خورده در فهرست نمی‌آید؛ اگر رکورد گره حذف شده باشد، سابقهٔ آن دیگر در این شرط نیست. |
| Offline behavior | PWA چله‌ها را در snapshot می‌آورد، اما ثبت گره آفلاین نیست. |
| Permission requirements | `gere` |
| Evidence | `gere_assignment.go:10-24`؛ `main.go:1930-1937`؛ `App.jsx:1070-1108` |
| Confidence | HIGH |
| Approval status | REVIEW_REQUIRED |

### خانوادهٔ C — گره

#### W-C01 — ثبت، جابه‌جایی یا حذف گره

| ستون | مقدار |
|---|---|
| Workflow ID | W-C01 |
| Process name | ثبت/ویرایش/حذف اتصال چله به ماشین (`gere`) |
| Starting point | تب «گره»؛ `POST /api/gere`؛ `DELETE /api/gere/{id}` |
| User role | menu key `gere` |
| Source tab/page | گره (`App.jsx:1070-1108`) |
| Input data | گره‌زن (`gerezan_id`)، `chelle_id`، شماره ماشین؛ ID در ویرایش/حذف |
| Preconditions | گره‌زن و چله معتبر؛ ماشین غیرخالی و نرمال‌شده؛ چله به ماشین دیگری فعال نباشد؛ رکورد تاریخی دیگر با همین چله روی ماشین متفاوت وجود نداشته باشد؛ برای Postgres قفل ردیف چله (`FOR UPDATE`)؛ چله در حالت new نباید سابقهٔ گرهی با ماشین متفاوت داشته باشد. |
| Created document | `gere` (تاریخ روز؛ `chelle_id_gere`، `machin_gere`، `shom_chelle_gere`)؛ همین رکورد history و assignment است. `chelle.machin_chelle`، `chelle_formul` و رکورد گرهٔ قبلی ماشین در همان tx به‌روزرسانی/جایگزین می‌شوند. |
| Database tables | `gere`، `chelle`، `chelle_formul`، `gerezan` |
| Backend API/handler | `gere`/`gereByID` (`main.go:1930-2037`)؛ `validateGereAssignmentTx` (`gere_assignment.go:45-93`)؛ `activateLatestChelleForMachineTx` (`main.go:928-...`) |
| Inventory impact | ندارد؛ فقط تخصیص ماشین/چله و آماده‌سازی مجوزهای بعدی تولید/نخ سالن را تغییر می‌دهد. |
| State transition | افزودن → یک `gere`؛ ویرایش همان رکورد می‌تواند ماشین/چله را عوض کند؛ حذف فیزیکی و بازگشت `machin_chelle` به آخرین گره معتبر همان ماشین. هیچ status ذخیره‌شده‌ای وجود ندارد. |
| Next process | W-D01 (تخصیص نخ پود) و W-E01 (تولید) پس از آماده‌سازی |
| Next eligible page | «ورود نخ سالن»، «سالن تولید» |
| Exception paths | چله روی ماشین دیگر → 400؛ گره‌زن/چله/ماشین نامعتبر → 400؛ سند تکراری با همان چله و همان ماشین در DB یافت نشد که رد شود؛ حذف رکورد آخر می‌تواند سابقهٔ انتخاب را پاک کند و چله دوباره eligible شود. |
| Offline behavior | نه؛ فقط PWA snapshot چله‌های فعال/اخیر را می‌بیند. |
| Permission requirements | `gere` |
| Evidence | `main.go:1930-2037`, `gere_assignment.go:10-93`, `main.go:928-...`؛ آزمون‌های `gere_assignment_test.go:29-143` |
| Confidence | HIGH برای کنترل‌های اصلی؛ MEDIUM برای پیامد ویرایش/حذف تاریخی (نیازمند سناریوی پذیرش) |
| Approval status | REVIEW_REQUIRED |

### خانوادهٔ D — نخ سالن و تخصیص پود

#### W-D01 — ورود نخ پود به سالن/تخصیص به ماشین و چله

| ستون | مقدار |
|---|---|
| Workflow ID | W-D01 |
| Process name | تخصیص پود از انبار به ماشین/چله (`nakh_salon`، `vor_khor='vorud'`) |
| Starting point | تب «ورود نخ سالن»؛ `POST /api/nakh-salon` با `vor_khor='vorud'` |
| User role | menu key `nakh-salon` |
| Source tab/page | ورود نخ سالن (`App.jsx:1112-1249`) |
| Input data | `chelle_id` (فعال روی ماشین)، `machine`، `ham_nakh` (هم‌بافت نخ پود)، `weight`، `mosh_name` (مالک)، `nakh_name`، `vor_khor='vorud'`؛ `allow_owner_mismatch` فقط پس از تأیید صریح |
| Preconditions | ماشین و چله باید `chelle.machin_chelle` فعال یکسان داشته باشند؛ وزن > 0؛ نوع نخ/مالک در lookup معتبر؛ اگر مالک چله با مالک نخ متفاوت است، flag تأیید مغایرت لازم است؛ موازنهٔ انبار مالک+هم‌بافت+نخ ≥ وزن؛ برای Postgres قفل مواد |
| Created document | `nakh_salon` مثبت؛ هویت تخصیص `(machine, chelle_id, ham_nakh, owner, yarn)` است و خرید/برگشت همان جدول را با علامت متفاوت می‌نویسد. |
| Database tables | `nakh_salon`، `chelle`، `mosh_name`، `nakh_name`؛ موازنهٔ `warehouseYarnBalance` |
| Backend API/handler | `nakhSalon` (`main.go:2039-2149`)؛ `warehouseYarnBalance` (`1809-1818`)؛ `readSalonMaterialStock` (`salon_material_stock.go:52-88`) |
| Inventory impact | انبار: −وزن؛ پود تخصیصیهٔ ماشین/چله/هم‌بافت: +وزن. «تار» تخصیص پود نیست؛ تار از `chelle.w_chelle` و اتصال گره می‌آید. |
| State transition | وضعیت ندارد؛ سند مثبت قابل ویرایش/حذف است. بازگشت W-D02 ردیف منفی می‌نویسد، نه تغییر state. |
| Next process | W-E01 (مصرف پود در تولید)؛ W-D03 برای انتقال باقیمانده |
| Next eligible page | «سالن تولید» (با گزینهٔ پود قابل انتخاب که `available>0` و `selectable` دارد) |
| Exception paths | چله روی این ماشین فعال نیست → 400؛ مغایرت مالک بدون تأیید → 409؛ موجودی ناکافی → 400؛ گزارش تخصیص بیش از مانده → 400؛ حذف/کاهش با تعارض موجودی → 409. |
| Offline behavior | در PWA فقط رزرو پود (snapshot) انجام می‌شود، نه ثبت ورود نخ سالن؛ رزرو قطعاً مصرف نیست. |
| Permission requirements | `requireMenu("nakh-salon", ...)` (`main.go:526-527`) |
| Evidence | `main.go:2039-2149`؛ `salon_material_stock.go:37-98`؛ `App.jsx:1112-1249`؛ `operations_acceptance_test.go:190-236`؛ `salon_weft_stock_test.go` |
| Confidence | HIGH |
| Approval status | REVIEW_REQUIRED |

#### W-D02 — برگشت نخ از سالن به انبار

| ستون | مقدار |
|---|---|
| Workflow ID | W-D02 |
| Process name | مرجوعی پود از ماشین/چله به انبار (`vor_khor='khoroj'`) |
| Starting point | همان تب «ورود نخ سالن»؛ `POST /api/nakh-salon` با `vor_khor='khoroj'` |
| User role | menu key `nakh-salon` |
| Source tab/page | `ورود نخ سالن`؛ Select «نوع» با گزینهٔ «خروج» (`App.jsx:1236`) |
| Input data | همان ابعاد W-D01 + وزن مرجوعی |
| Preconditions | چله فعال همان ماشین؛ مالک/نخ معتبر؛ وزن > 0؛ `machineYarnBalance(machine,chelle,owner,ham_nakh,yarn)` ≥ وزن؛ حفظ رزروهای آفلاین دیگران (قفل‌ها) |
| Created document | `nakh_salon` با `w_nakh_salon` منفی و `vor_khor='khoroj'` |
| Database tables | `nakh_salon`؛ اثر بر موازنهٔ پود ماشین/چله و انبار |
| Backend API/handler | `nakhSalon` خطوط 2100-2145؛ `machineYarnBalance` (`main.go:1820-1830`)؛ `hallChangeConflict`/`hallReductionConflict` (`salon_material_stock.go:124-174`) |
| Inventory impact | پود تخصیصیهٔ ماشین/چله −وزن؛ انبار +وزن (با sign منفی در جمع `warehouseYarnBalance`). برآورد تار تغییر نمی‌کند. |
| State transition | ردیف منفی؛ سند اصلی وضعیت ندارد. حذف فیزیکی هم مسیر اصلاح/ابطال فعلی است. |
| Next process | تخصیص مجدد W-D01 یا W-D03؛ بازگشت به انبار پایان فرآیند نیست، موجودی را قابل مصرف می‌کند. |
| Next eligible page | «ورود نخ سالن» یا «خروج نخ» |
| Exception paths | برگشت بیش از مانده → 400؛ کاهش/حذف متعارض با رزرو آفلاین یا مانده → 409؛ چله/مالک مغایر → 400/409. |
| Offline behavior | نه؛ مقدار رزروشدهٔ آفلاین از مرجوعی/ویرایش آنلاین قابل برداشت نیست مگر با آزادسازی/تخصیص مجدد پود. |
| Permission requirements | `nakh-salon` |
| Evidence | `main.go:2100-2145`, `2039-2149`؛ `salon_material_stock.go:124-174`؛ `salon_weft_stock_test.go:183-...`؛ `offline_salon_weft_reservations.go:259-286` |
| Confidence | HIGH |
| Approval status | REVIEW_REQUIRED |

#### W-D03 — انتقال/تسویهٔ پود باقیمانده بین چله‌ها

| ستون | مقدار |
|---|---|
| Workflow ID | W-D03 |
| Process name | انتقال پود باقیماندهٔ چلهٔ قبلی به چلهٔ جدید یا مرجوع‌کردن آن به انبار |
| Starting point | پس از تغییر چله روی ماشین در UI سالن تولید؛ `GET /api/salon/pod-carryover-info/{machine}/{oldChelle}` و `POST /api/salon/pod-carryover` |
| User role | menu key `salon` (مسیر زیر `/api/salon/` با requireMenu salon) |
| Source tab/page | «سالن تولید» هنگام داشتن چلهٔ جدید (`App.jsx:1450-1490`) |
| Input data | `machine`، `old_chelle`، `new_chelle`، `action` = `assign_new` یا `return_inventory` |
| Preconditions | چلهٔ قبلی به‌طور یکتا با همین شماره قابل شناسایی باشد (در غیر این صورت error)؛ چلهٔ جدید روی همان ماشین باشد؛ باقیماندهٔ پود پس از قفل‌های آفلاین > 0؛ تلاقی چند هم‌بافت/مالک و ضایعات مشترک نامشخص → 409؛ برای `assign_new` چلهٔ مقصد باید از چلهٔ قبلی متفاوت و روی همان ماشین باشد. |
| Created document | برای هر دسته: یک `nakh_salon` منفی روی چلهٔ قدیم و برای `assign_new` یک ردیف مثبت روی چلهٔ جدید؛ در `return_inventory` فقط ردیف منفی/مرجوعی. رکوردهای سند جدید در API ساخته می‌شوند، نه فرم جدا. |
| Database tables | `nakh_salon`؛ `chelle`، `offline_weft_reservations` برای مانده |
| Backend API/handler | `podCarryoverInfo`/`podCarryover` (`salon_weft_carryover.go:10-106`)؛ `carryoverBatches` (`salon_material_stock.go:183-236`) |
| Inventory impact | انتقال داخلی بین چله‌ها: خالص پود ماشین ثابت، اما به تفکیک چله/هم‌بافت منتقل می‌شود. `return_inventory`: انبار افزایش، ماشین کاهش. تار دست‌نخورده است. |
| State transition | رکوردهای `nakh_salon` مثبت/منفی؛ state جداگانه ندارد. |
| Next process | W-E01 روی چلهٔ جدید یا W-D01 برای تخصیص بیشتر |
| Next eligible page | «سالن تولید» |
| Exception paths | رزروشده بودن بخشی از باقیمانده → مقدار قابل استفاده کم می‌شود؛ چند دستهٔ هم‌بافت با ضایعات مشترک → `errAmbiguousWeftCarryover` و 409؛ چلهٔ مقصد نامعتبر → 400. |
| Offline behavior | نه؛ endpoint آنلاین است و رزروها را برای این تصمیم لحاظ می‌کند. |
| Permission requirements | `salon` |
| Evidence | `salon_weft_carryover.go:10-106`؛ `salon_material_stock.go:176-236`؛ `App.jsx:1450-1490`؛ `salon_weft_stock_test.go:146-182`؛ `offline_salon_weft_reservations_test.go:419-478` |
| Confidence | HIGH |
| Approval status | REVIEW_REQUIRED |

### خانوادهٔ E — تولید، ضایعات و فرمول

#### W-E01 — ثبت طاقهٔ تولید

| ستون | مقدار |
|---|---|
| Workflow ID | W-E01 |
| Process name | ثبت/ویرایش/حذف طاقهٔ تولید با کد طاقه (`salon`) |
| Starting point | تب «سالن تولید»؛ `POST /api/salon`؛ `DELETE /api/salon/{id}` |
| User role | menu key `salon` |
| Source tab/page | سالن تولید (`App.jsx:1253-1954`) |
| Input data | ماشین، کالا (`kala_id`)، متراژ، وزن، چله (`chelle_id` و شماره/هم‌بافت)، هم‌بافت پود، درصد تار و پود، `formula_confirmed`؛ ثبت‌کننده از نشست گرفته می‌شود |
| Preconditions | داده کامل، اعداد finite و مثبت؛ چله باید فعال/یکی از دو چلهٔ اخیر همان ماشین باشد؛ هم‌بافت/شماره با چله مطابق؛ درصدها معتبر، جمع ۱۰۰ و هر دو > 0؛ برای ترکیب جدید باید `formula_confirmed` باشد؛ موجودی تار و پود کافی؛ ماشین/چله تطبیق؛ در ویرایش فقط همان چله/ماشین ثبت‌شده یا چلهٔ فعال؛ رزرو آفلاین مانع مصرف آنلاین است. |
| Created document | ردیف `salon`؛ کد `id_salon` از `nextSalonCodeTx` و درج در `salon_code_history`؛ فرمول به `chelle_formul` snapshot می‌شود. در ویرایش همان `id_salon` بازنویسی می‌شود. |
| Database tables | `salon`، `chelle_formul`، `chelle`، `nakh_salon`، `production_waste`، `machine_consumption`؛ `f_khor`/`loading_reservations` برای حذف |
| Backend API/handler | `salon` (`main.go:2636-2851`)، `salonByPath` (`4810-4879`)، `salonFormula` (`2605-2633`)، `resolveChelleFormula` (`2526-2579`) |
| Inventory impact | مصرف تار = `ROUND(weight*tar%/100*100)/100` kg از وزن چله منهای مصرف قبلی و ضایعات؛ مصرف پود = همان فرمول از موجودی همان گروه هم‌بافت. مقدار پود به تفکیک هم‌بافت محاسبه می‌شود. `machine_consumption` پس از ثبت/ویرایش/حذف rebuild می‌شود. حذف طاقه اگر در `f_khor` یا رزرو بارگیری باشد 409 می‌شود. |
| State transition | «تولیدشده» state ذخیره‌شده ندارد؛ درج به‌معنای مصرف فوری است. ویرایش جایگزین مقادیر می‌کند؛ حذف فیزیکی با شرط invoice/loading و پس از آن rebuild. هیچ سند reversal مرحله‌ای وجود ندارد. |
| Next process | W-E02، W-I01 (بارگیری/فاکتور خروج)، گزارش مصرف W-E03؛ پس از تولید، خروج از فهرست «قابل انتخاب» نیست چون چلهٔ فعال را تغییر نمی‌دهد. |
| Next eligible page | «فاکتور خروج» یا «مصرف تار و پود و ضایعات» |
| Exception paths | داده ناقص/فرمول نامعتبر → 400؛ چله نامعتبر/غیرفعال یا تطابق نداشتن → 400؛ کمبود تار/پود → 409؛ نقض قفل آفلاین → 409؛ حذف طاقهٔ invoiced/بارگیری‌شده → 409؛ رکورد حذف‌شده در ویرایش → 404. |
| Offline behavior | PWA `production_roll` همین قواعد را در سرور دوباره اعتبارسنجی می‌کند؛ کد از lease می‌آید، نه `nextSalonCodeTx`. |
| Permission requirements | `salon` (`main.go:535-536`)؛ `DELETE` از همان handler؛ `salon` برای همهٔ مسیرهای `/api/salon/*` |
| Evidence | `main.go:2636-2851`, `2384-2603`, `4810-4970`؛ `salon_material_stock.go:37-98`؛ `App.jsx:1253-1954`؛ `beam_formula_test.go`, `salon_weft_stock_test.go`, `operations_acceptance_test.go:325-348` |
| Confidence | HIGH برای مسیر اصلی و فرمول/موجودی؛ MEDIUM برای همهٔ حالت‌های ویرایش تاریخی |
| Approval status | REVIEW_REQUIRED |

#### W-E02 — ضایعات تولید

| ستون | مقدار |
|---|---|
| Workflow ID | W-E02 |
| Process name | ثبت/ویرایش/حذف ضایعات تار، پود، پارچه، لبه یا سایر (`production_waste`) |
| Starting point | تب «مصرف تار و پود و ضایعات»؛ `POST /api/production-waste` |
| User role | menu key `consumption` |
| Source tab/page | مصرف تار و پود و ضایعات (`App.jsx:1958-1977` برای جدول مصرف؛ بخش ضایعات در کد مسیر `/production-waste` در بخش API) |
| Input data | ماشین، `chelle_id` یا شماره چله، نوع (`tar`/`pod`/`fabric`/`selvage`/`other`)، وزن، علت اجباری، توضیح، اقدام اصلاحی؛ اپراتور از نشست |
| Preconditions | ماشین/چله با سابقهٔ معتبر روی ماشین؛ وزن > 0؛ نوع مجاز؛ علت غیرخالی؛ کاهش موجودی تار/پود بیش از مانده یا نقض قفل آفلاین نباید ایجاد شود؛ در ویرایش/حذف اثر قبل/بعد در tx بررسی و rebuild می‌شود. |
| Created document | `production_waste`؛ `chelle_id_waste` و تاریخ؛ `operator_name` از نشست. تغییر/حذف فیزیکی همان رکورد. |
| Database tables | `production_waste`؛ `chelle`، `nakh_salon`، `salon`، `machine_consumption` |
| Backend API/handler | `productionWaste`/`productionWasteByID` (`main.go:3704-3836`)؛ `readSalonMaterialStock`؛ `checkOnlineWeftLocks` |
| Inventory impact | `tar` از تار؛ `pod` از پود؛ ضایعات دیگر به نسبت سهم تار/پود در هزینهٔ موازنه تقسیم می‌شوند (`mixedWeftCharge` در `salon_material_stock.go:76-86`). `machine_consumption` rebuild می‌شود. |
| State transition | وضعیت مستقل ندارد. |
| Next process | بازبینی مصرف/کسری؛ هیچ مرحلهٔ تأیید/تسویهٔ مجزا وجود ندارد. |
| Next eligible page | «مصرف تار و پود و ضایعات» یا «سالن تولید» |
| Exception paths | داده ناقص → 400؛ اختلاف چله/ماشین → 400؛ ضایعات بیش از مانده → 409؛ نقض رزرو آفلاین → 409؛ حذف فیزیکی هم مجاز است و rebuild انجام می‌شود. |
| Offline behavior | نه؛ PWA فقط `production_roll` را می‌فرستد. |
| Permission requirements | `consumption` (`main.go:555-557`) |
| Evidence | `main.go:3704-3836`؛ `salon_material_stock.go:37-98`؛ `operations_acceptance_test.go:325-348`؛ `salon_material_stock.go:76-86` |
| Confidence | HIGH |
| Approval status | REVIEW_REQUIRED |

#### W-E03 — نگهداری فرمول تولید ماشین

| ستون | مقدار |
|---|---|
| Workflow ID | W-E03 |
| Process name | ذخیرهٔ پیش‌فرض فرمول ماشین و اعمال صریح آن روی چله/طاقه‌های موجود (`machine_formul`/`chelle_formul`) |
| Starting point | تب «فرمول تولید ماشین‌ها»؛ `POST /api/formulas` (حتی برای ذخیرهٔ سادهٔ پیش‌فرض) |
| User role | menu key `formulas` (و `salon` برای خواندن فرمول جاری) |
| Source tab/page | فرمول تولید ماشین‌ها (`App.jsx:46`, handler `/api/formulas`؛ `MachineFormulaFields.jsx`) |
| Input data | ماشین، `tar_percent`، `pod_percent`، توضیح، `apply_existing` = `none`/`matching`/`all`/`chelle:<شماره>` |
| Preconditions | جمع دقیق ۱۰۰، هر درصد ≥0 در ذخیرهٔ ماشین؛ ماشین آزاد متنی نرمال‌شده؛ اعمال روی رکوردها فقط با scope صریح و در همان ماشین؛ اعمال تغییر ممکن است با رزرو پود آفلاین تعارض کند → 409؛ لغو/حذف پیش‌فرض ممکن است rebuild را تغییر دهد. |
| Created document | `machine_formul` پیش‌فرض ماشین؛ snapshot `chelle_formul` در هر چله/ترکیب؛ `machine_formul_archive` در بازنویسی؛ در اعمال، `salon.tar_percent_salon/pod_percent_salon` و رکورد چله‌فرمول بازنویسی می‌شوند. |
| Database tables | `machine_formul`، `chelle_formul`، `machine_formul_archive`، `salon`، `machine_consumption` |
| Backend API/handler | `formulas`/`formulaByID` (`machine_formula.go:31-144`، `main.go:3838-3865`)؛ `applyMachineFormulaTx` (`machine_formula.go:225-241`)؛ `resolveChelleFormula` (`main.go:2526-2579`) |
| Inventory impact | خود فرمول موجودی را جابه‌جا نمی‌کند، اما با اعمال روی رکوردهای قبلی/تولید، مصرف تار/پود و مانده‌ها محاسبه‌شده را تغییر می‌دهد؛ rebuild هم انجام می‌شود. |
| State transition | پیش‌فرض → snapshot برای هر ترکیب؛ تغییر پیش‌فرض بدون `apply_existing` سابقهٔ طاقه‌ها را بازنویسی نمی‌کند؛ اعمال صریح همان‌ها را عوض می‌کند؛ حذف پیش‌فرض not necessarily effect on existing snapshot. |
| Next process | W-E01؛ فرمول‌های snapshot در آینده اولویت بیشتری از پیش‌فرض ماشین دارند. |
| Next eligible page | «سالن تولید» |
| Exception paths | جمع درصد ≠ 100 → 400؛ ماشین نامعتبر → 400؛ تعارض با قفل پود آفلاین → 409؛ اعمال بدون scope => saved only; اعمال روی همان مقدار با scope صریح هم اجرا می‌شود. |
| Offline behavior | snapshot فرمول‌ها در bootstrap می‌آید؛ تغییر فرمول پس از snapshot می‌تواند در sync به `FORMULA_STALE` ختم شود. |
| Permission requirements | `formulas` برای `/api/formulas`؛ مسیرهای `/api/salon/formula` از requireMenu salon |
| Evidence | `machine_formula.go:31-267`؛ `main.go:2526-2633`, `3838-3865`؛ `beam_formula_test.go`؛ `machine_formula_apply_test.go`؛ `machine_formula_postgres_test.go` |
| Confidence | HIGH |
| Approval status | REVIEW_REQUIRED |

### خانوادهٔ H — عملیات آفلاین (سالن تولید)

#### W-O01 — دریافت بازهٔ کد طاقه و snapshot/رزرو پود

| ستون | مقدار |
|---|---|
| Workflow ID | W-O01 |
| Process name | دریافت یا تمدید lease کد طاقه و گرفتن snapshot مرجع/رزرو پود برای دستگاه آفلاین |
| Starting point | ورود به PWA آفلاین؛ `POST /api/offline-salon/code-lease`، `GET /api/offline-salon/bootstrap?device_id=...` |
| User role | menu key `salon`؛ دستگاه با `device_id` معتبر و کاربر نشست فعال |
| Source tab/page | PWA مستقل `/operational/offline-salon/` (در UI اصلی لینک «نصب اپ آفلاین سالن» برای دارندهٔ salon) |
| Input data | `device_id`، `entity_type=production_roll`، `need` (ensure/more)، `count` 1..100، lease فعلی/`client_next_code`؛ snapshot شامل ماشین، چله، فرمول، گزینهٔ پود، تنظیمات برچسب |
| Preconditions | نشست معتبر و menu salon؛ device_id معتبر؛ نوع entity فقط `production_roll`؛ اگر بازهٔ active قابل استفاده برای همین دستگاه/کاربر وجود دارد همان بازگردانده می‌شود؛ bootstrap در tx، رزرو قبلی همان دستگاه را جایگزین و پود قابل تخصیص را تا سقف موجودی بین دستگاه‌ها تقسیم می‌کند. |
| Created document | `offline_code_leases` (`active`/`exhausted`)، `offline_devices`، `offline_weft_reservations`؛ snapshot محلی فقط خواندنی/مرجع است. |
| Database tables | `offline_code_leases`، `offline_devices`، `offline_weft_reservations`، `offline_sync_receipts`؛ مرجع `salon`، `chelle`، ...؛ local: `code_leases`, `outbox`, `rolls`, `ref_*` |
| Backend API/handler | `offlineSalonCodeLease` (`offline_salon_lease.go:89-204`)؛ `offlineSalonBootstrap` (`offline_salon_bootstrap.go:148-...`)؛ `offlineReserveWeftSnapshot` (`offline_salon_weft_reservations.go:113-215`)؛ `nextSalonCodeTx` (`offline_salon_schema.go:132-138`) |
| Inventory impact | `code_lease` فقط رزرو شماره است؛ رزرو پود مقدار قابل استفادهٔ آنلاین را کم می‌کند اما «مصرف» نیست. هیچ ادعای کسر تا sync معتبر نیست. |
| State transition | lease: active → exhausted پس از مصرف کد پایانی (و status revoked فقط پذیرفته/گزارش می‌شود؛ مسیر revoke در handler یافت نشد)؛ reservation با refresh جایگزین، با sync مصرف‌شده کم یا حذف می‌شود؛ snapshot با `snapshot_version` جایگزین یا مهرزمانی می‌شود. |
| Next process | W-O02 |
| Next eligible page | فرم ثبت طاقهٔ PWA آفلاین (نه «ورود نخ سالن») |
| Exception paths | device/user/lease mismatch → 403/عدم اعتبار؛ تعداد خارج از 1..100 → 400؛ نشست 401؛ داده bootstrap ناقص؛ رزرو پود بیش از باقیمانده → سقف کم؛ درخواست هم‌زمان/تکرار → همان lease یا خطای auth. |
| Offline behavior | نیاز به اتصال اولیه برای lease/بootstrap دارد؛ پس از آن، snapshot و lease محلی در SQLite persist می‌شوند. |
| Permission requirements | `requireMenu("salon", ...)` روی routes `offline_salon_static.go:23-32`؛ static path روی portal بعد از کنترل ماژول operational. |
| Evidence | `offline_salon_lease.go:89-204`؛ `offline_salon_bootstrap.go:148-...`؛ `offline_salon_weft_reservations.go:113-215`؛ `offline_salon_schema.go:19-138`؛ `offline_salon_static.go:23-32` |
| Confidence | HIGH |
| Approval status | REVIEW_REQUIRED |

#### W-O02 — ثبت آفلاین طاقه و همگام‌سازی تدریجی

| ستون | مقدار |
|---|---|
| Workflow ID | W-O02 |
| Process name | ثبت طاقه در دستگاه بدون شبکه، صف SQLite/Outbox و sync سرور |
| Starting point | فرم PWA `production_roll`؛ سپس `POST /api/offline-salon/sync` |
| User role | menu key `salon`؛ دستگاه/کاربر مالک lease |
| Source tab/page | PWA آفلاین `/operational/offline-salon/`؛ بخش‌های اصلی `src/ui/entryForm*`, `src/db/*`, `src/sync/*` |
| Input data | payload طاقه: `metr`، `weight`، `machine`، `kala_id`، `ham_pod`، `ham_chelle`، `shom_chelle`، `chelle_id`، درصدها، `formula_confirmed`، `formula_source`، `tarikh`؛ envelope: `client_uuid`، `client_seq`، `captured_at`، `lease_id`، `roll_code`، `payload_hash`، `device_id`، `batch_id`، `app_version` |
| Preconditions | کد در بازهٔ lease همین device/user؛ کد تکراری نباشد؛ چله باید هنوز فعال یا در پنجرهٔ دو چلهٔ اخیر باشد؛ وزن/فرمول معتبر و موجودی سرور کافی؛ رزرو پود دستگاه/سهمیه؛ `payload_hash` با payload و receipt قبلی تطابق داشته باشد؛ `session` و حضور نشست تایید شده باشد. |
| Created document | محلی: `rolls` + `outbox` (UUID یگانه، payload/hash، status، attempts)؛ سرور: `salon` با کد lease + `offline_sync_receipts` + rebuild مصرف + کاهش رزرو + به‌روزرسانی lease. |
| Database tables | local `rolls`، `outbox`، `sync_log`، `sync_meta`، `code_leases`، `ref_*`؛ server `salon`، `offline_sync_receipts`، `offline_code_leases`، `offline_weft_reservations`، `machine_consumption` |
| Backend API/handler | `offlineSalonSync` (`offline_salon_sync.go:85-284`)؛ `offlineProcessSyncRecord`؛ `applyOfflineProductionRoll` (`offline_salon_production.go:38-226`)؛ client: `src/sync/syncEngine.js`, `src/db/outbox.js`, `src/db/db.worker.js` |
| Inventory impact | فقط پس از پذیرش سرور و در tx: مصرف تار/پود از `salon`، rebuild، کاهش رزرو پود. ردشده هیچ اثر موجودی ندارد. برآورد محلی تخمینی و محافظه‌کارانه است. |
| State transition | outbox: pending → sending → synced یا rejected؛ sending با خطای گذرا/بازگشایی → pending؛ rejected با اصلاح → UUID جدید + superseded؛ sending پس از crash → pending. ردیف sync receipts یکتای client_uuid مانع تکرار اثر است. |
| Next process | پس از synced، کد در `salon` ثبت است و برای W-I01 قابل استفاده؛ rejected باید کاربر/مدیر بررسی کند. |
| Next eligible page | صف PWA، سپس «فاکتور خروج» در صورت موفقیت؛ در ردشده، همان فرم اصلاح |
| Exception paths | `STALE_REFERENCE`، `STOCK_INSUFFICIENT`، `FORMULA_REQUIRED`، `FORMULA_STALE`، `DUPLICATE_CODE`، `LEASE_OWNER_MISMATCH`، `CODE_NOT_LEASED`، `DUPLICATE_IN_BATCH`، `IDEMPOTENCY_KEY_REUSED`، 401/403، 5xx/شبکه؛ `offlinePayloadHashRe` و UUID invalid → rejected. |
| Offline behavior | ثبت محلی مستقل از سرور ممکن است (با snapshot/lease موجود). replay همان UUID idempotent است. اگر بعد از commit پاسخ گم شود، تلاش بعدی receipt قبلی را می‌خواند. |
| Permission requirements | `salon`؛ device/user مالک lease؛ `sync` و `bootstrap` و `code-lease` همگی requireMenu salon. |
| Evidence | `offline_salon_sync.go:151-284`؛ `offline_salon_production.go:38-226`؛ `src/db/outbox.js:41-192`؛ `src/domain/outboxState.js:86-174`؛ `src/sync/syncEngine.js:265-394`؛ `src/sync/protocol.js:266-319`؛ تست‌های `offline_salon_*` |
| Confidence | HIGH برای قواعد اجرایی؛ MEDIUM برای همهٔ حالت‌های مرزی شبکه/clock |
| Approval status | REVIEW_REQUIRED |

#### W-O03 — توقف/بستن نشست دستگاه و کنترل صف

| ستون | مقدار |
|---|---|
| Workflow ID | W-O03 |
| Process name | مدیریت نشست حضور دستگاه، توقف/بستن اپراتور و محافظت از صف حل‌نشده |
| Starting point | پنل مدیر «هماهنگ‌کننده کد طاقه و نخ شعب آفلاین» و heartbeat PWA؛ `POST /api/offline-salon/presence`، `/api/offline-salon/sessions` |
| User role | کاربر عادی سالن برای نشست خود؛ مدیر/ادمین برای همه |
| Source tab/page | `SalonSessions.jsx` / `SalonCoordinator.jsx` در `سالن تولید`؛ PWA heartbeat |
| Input data | `device_id`، `session_id`، `username`، `action` heartbeat/close/pause/pause_all/close_all/close_stale/resolve_queue، `note`؛ گزارش شمارش صف `pending/sending/rejected` |
| Preconditions | نشست معتبر؛ username با نشست برابر؛ device/session معتبر؛ برای `resolve_queue` مدیر و note 3..500؛ `close_all` اگر دستگاهی صف حل‌نشده/ردشدهٔ ثبت‌شده دارد → 409؛ برای close_all، عادی فقط نشست‌های خودش |
| Created document | `offline_salon_sessions` (`open`/`paused`/`closed`)، `offline_salon_device_queue_reports`، `offline_salon_queue_exceptions` (append-only) |
| Database tables | `offline_salon_sessions`، `offline_salon_device_queue_reports`، `offline_salon_queue_exceptions`؛ `offline_devices` |
| Backend API/handler | `offlineSalonPresence` و `offlineSalonSessions` (`offline_salon_presence.go:14-253`)؛ `offlineSalonResolveDeviceQueue` (`offline_salon_queue_guard.go`) |
| Inventory impact | ندارد؛ توقف/بستن نشست کد، نخ یا رزرو را آزاد یا مصرف نمی‌کند. صریحاً در تست/داک. |
| State transition | `open` → `paused` با درخواست مدیر؛ `open`/`paused` → `closed` با `close_all`، `open` کهنه (>100s) → `closed` با `close_stale`، heartbeat با action close → closed؛ `paused` دیگر open نمی‌شود و کلاینت reopen با UUID جدید آغاز می‌کند. |
| Next process | بازگشایی صریح نشست در PWA/ورود مجدد؛ صف باقی می‌ماند؛ برای پایان کار باید صف بررسی شود. |
| Next eligible page | پنل مدیر سالن تولید؛ PWA وضعیت/صف |
| Exception paths | `403` کاربر/دستگاه دیگر؛ stale صرفاً قطع ارتباط است و بسته‌شدن نیست؛ `close_all` با صف حل‌نشده 409؛ گزارش شمارش صف نامعتبر 400؛ `resolve_queue` غیرمدیر 403. |
| Offline behavior | heartbeat/PWA presence نیاز به شبکه دارد؛ ثبت‌های آفلاین و صف محلی در نبود شبکه باقی می‌مانند. `close_all` از سمت سرور در ارتباط بعدی اپراتور قفل/توقف را اعمال می‌کند، نه قطع دسترسی محلی فوری. |
| Permission requirements | `salon` برای همهٔ مسیرهای offline-salon؛ مدیریت همهٔ نشست‌ها فقط role `admin`/`manager`؛ بقیه فقط نشست خودشان (`offline_salon_presence.go:75-88`) |
| Evidence | `offline_salon_presence.go:14-253`؛ `offline_salon_queue_guard.go:1-110`؛ `offline_salon_lease.go:47-52`؛ docs `offline-salon-code-coordinator-2026-12-20.md:5-50`؛ تست‌های presence/queue |
| Confidence | HIGH |
| Approval status | REVIEW_REQUIRED |

### خانوادهٔ I — خروج محصول (خانوادهٔ کشف‌شده)

#### W-I01 — بارگیری و فاکتور خروج طاقه

| ستون | مقدار |
|---|---|
| Workflow ID | W-I01 |
| Process name | ایجاد/تکمیل جلسهٔ بارگیری، تأیید طاقه‌ها و ثبت فاکتور خروج (`loading_sessions`/`f_khor`) |
| Starting point | «فاکتور خروج» → `POST /api/out-invoice` یا `POST /api/out-invoice/loading`؛ اسکن موبایل با `POST /api/loading/{token}/scan` و `.../confirm`؛ `DELETE /api/out-invoice/...` |
| User role | menu key `out-invoice`؛ اسکنر باید مستقیماً به `out-invoice` دسترسی داشته باشد|
| Source tab/page | «فاکتور خروج» (`App.jsx:2331-2515`, 2926-...); صفحهٔ LoadingMobile (`2674-...`) |
| Input data | شماره فاکتور/سند، مشتری، کالا، آرایه/لیست کد طاقه، شماره فاکتور قدیم، توکن جلسه بارگیری؛ کد اسکن/تأیید |
| Preconditions | فاکتور: شماره/مشتری/کالا و ≥1 ردیف؛ شماره فاکتور یکتا (جز همان قبلی)؛ همهٔ طاقه‌ها موجود و هم‌کالا؛ هر طاقه در فاکتور دیگر نباشد؛ رزرو بارگیری متعلق به همین جلسه باشد؛ جلسه فعال/منقضی‌نشده؛ شناسهٔ کاربر/جلسه‌ای که فاکتور را می‌سازد با `created_by` مطابقت؟ این شرط برای finalize به‌صورت مستقیم در handler دیده نشد؛ بارگیری start menu out-invoice است. |
| Created document | `loading_sessions` (active → completed/cancelled/expired)، `loading_session_items`، `loading_reservations`؛ `f_khor` (ردیف به ازای هر کد طاقه). |
| Database tables | `loading_sessions`، `loading_session_items`، `loading_reservations`، `f_khor`، `salon`، `taghe` مشتق |
| Backend API/handler | `outInvoice`/`outInvoiceByPath` (`main.go:2853-3025`)؛ `createLoadingSession` (`3090-3190`)؛ `loadingMobile` (`3272-3311`)؛ `scanLoadingTaghe`/`confirmLoadingTaghe`/`removeLoadingTaghe` (`3354-3495`) |
| Inventory impact | **مستقیم روی موجودی نخ/پارچه/چله اثر ندارد و موجودی کارتنی/انبار محصول جدایی وجود ندارد.** خروج محصول را به‌عنوان سند خارج‌شده ثبت می‌کند و رابطهٔ قابلیت خروج/مصرف تکراری را در فاکتور/رزرو محدود می‌کند. |
| State transition | جلسه: active → completed (با فاکتور دارای توکن)، active → cancelled (لغو/ایجاد جلسهٔ جدید همان کاربر)، active → expired (cleanup). فاکتور status ندارد؛ ویرایش با جایگزینی ردیف‌ها و DELETE فیزیکی فاکتور. |
| Next process | پایان خروج؛ گزارش مالی/عملیاتی؛ برای محاسبهٔ سود/هزینه، مسیر Financial جداگانه است. |
| Next eligible page | «فاکتور خروج»؛ صفحهٔ بارگیری موبایل با URL/توکن |
| Exception paths | طاقه ناموجود/کالای متفاوت/قبلاً فاکتورشده/رزرو جلسهٔ دیگر → 409/400؛ بارگیری با کد نامعتبر یا جلسهٔ منقضی → 404/410؛ فاکتور شماره تکراری → 409؛ حذف اینوویس کامل guard خاص ندارد؛ حذف جلسه/جلسهٔ منقضی رزرو را آزاد می‌کند. |
| Offline behavior | **نه.** PWA آفلاین فقط `production_roll` است؛ فاکتور خروج و بارگیری هنوز آفلاین نیست (`OFFLINE_SALON_PHASE1.md:7-9, 47-50`). بارگیری با اسکنر تلفنی و نشست وب آنلاین است، نه صف آفلاین. |
| Permission requirements | `out-invoice` روی /api/out-invoice و /api/loading/* (`loadingEmployee` خودش `out-invoice` را چک می‌کند؛ `main.go:3248-3270`) |
| Evidence | `main.go:2853-3025`, `3084-3523`؛ `App.jsx:2331-2515`؛ `loading_test.go`؛ `out_invoice_unlimited_test.go` |
| Confidence | HIGH برای جریان آنلاین؛ MEDIUM برای اینکه دقیقاً چه نقشی allowable finalize است (شرط created_by در finalize دیده نشد) |
| Approval status | REVIEW_REQUIRED |

### خانوادهٔ J — پیوند با مالی (زمینهٔ لازم برای ناظر)

#### W-J01 — همگام‌سازی هزینهٔ عملیاتی به فضای مالی

| ستون | مقدار |
|---|---|
| Workflow ID | W-J01 |
| Process name | همگام‌سازی خودکار هزینه‌های `h_rozmare` با هزینه/گردش و تراکنش هستهٔ مالی |
| Starting point | `GET /api/workspace` (فضای مالی) اجرای `syncOperationalExpenses` |
| User role | هر کاربر مجاز مالی که Workspace را می‌خواند؛ نوشتن مالی با context همان کاربر/شرکت |
| Source tab/page | «هزینه‌ها» در عملیات → فضای مالی؛ خارج از دامنهٔ فوری JoJo و فقط مرز و اثر آن مستند شده |
| Input data | `h_rozmare`: تاریخ، عنوان هزینه، ثبت‌کننده، زیرگروه/بافنده، مبلغ (ریال)، شرح، شمارهٔ سند، حساب پرداخت‌کننده |
| Preconditions | دسترسی/شرکت معتبر در مالی؛ `operationalbridge` برای company؛ حساب بانک/صندوق پیش‌فرض مالی موجود؛ تبدیل تاریخ تقویمی؛ source row معتبر؛ صفحهٔ مالی GET |
| Created document | expense + movement در `financial_workspace_states` و تراکنش `financecore` با `ExternalTransactionID="OP-<id>"` و idempotency key `operational-exp-<id>`؛ برای هزینه‌های جدید |
| Database tables | `h_rozmare` (عملیاتی)، `financial_workspace_states`، ledger/core جدول‌های مالی؛ `operational_platform_users` / `operational_tenants` برای resolve شرکت |
| Backend API/handler | `WorkspaceRootAutomated` → `syncOperationalExpenses` (`financial/internal/presentation/handler/operational_expense_auto_sync.go:23-127`)؛ `mergeOperationalExpensesIntoState` و `PostTransaction` |
| Inventory impact | ندارد؛ اثر مالی: هزینه/پرداخت/ثبت تراکنش. |
| State transition | همگام‌سازی upsert/idempotent برای source row؛ تغییر هزینه قابل به‌روزرسانی projection است؛ حذف/ویرایش core برای حالت‌های قبلی مسیر reversal/update مستقل ندارد (ریسک ثبت‌شده در Issue #141). |
| Next process | بازبینی ناطر مالی، گردش/تراز، گزارش مغایرت |
| Next eligible page | فضای مالی (مالی)؛ نه یک صفحهٔ جوجوی عملیاتی |
| Exception paths | نبود حساب پیش‌فرض → sync خطا؛ خطای bridge → آخرین وضعیت خوب + لاگ؛ حذف `h_rozmare` فعلاً کلاسیک hard delete است؛ هزینه‌های ویرایشی ممکن است projection را تغییر دهند ولی تراکنش هستهٔ قبلی را نه. |
| Offline behavior | نه؛ برای مالی عملیاتی/آفلاین در این فاز شاهد پیاده‌سازی یافت نشد. |
| Permission requirements | endpoint مالی با Auth/company context؛ operational `/api/expenses` با menu `reports` و `/api/financial-accounts` با menu `reports` (`main.go:540-542`, `3527-3657`) |
| Evidence | `operational_expense_auto_sync.go:23-127`, `165-...`؛ `main.go:3527-3657`؛ `financial/internal/presentation/router/router.go:44,110-120`؛ Issue #141 GitHub |
| Confidence | MEDIUM برای جزئیات کامل مالی؛ HIGH برای اتصال هزینه/صفحه و idempotency |
| Approval status | REVIEW_REQUIRED — زمینه است، نه تأیید کامل مالی |

## 4. قابلیت‌های خواسته‌شده که در baseline پیدا نشدند — NOT_VERIFIED

| ID | قابلیت مورد انتظار | نتیجهٔ جست‌وجو | پیامد برای جوجو |
|---|---|---|---|
| N-01 | انتقال نخ بین انبارها به‌عنوان سند مستقل (`warehouse transfer`) | هیچ route/جدول/فرم با این مفهوم در operational پیدا نشد؛ ورود/خروج فعلی ابعاد مالک/هم‌بافت/نخ/مقصد دارند نه انبار مبدأ/مقصد. `v_kh_moto` فقط ثبت متفرقه و بدون اثر موازنه است (`main.go:1994-2085`, schema 753). | انتقال انبار را پیشنهاد نکن؛ اگر لازم شد ابتدا مدل انبار/موضع و سند جدید تعریف شود. |
| N-02 | مرجوعی نخ خام از چله‌پیچ به‌عنوان سند مستقل | تنها چلهٔ برگشتی (W-B02) سند دارد؛ نخ خروجی با edit/delete تعدیل می‌شود. `nakh_salon khoroj` مرجوعی پود سالن است نه مرجوعی نخ چله‌پیچ. | «مرجوعی نخ از چله‌پیچ» را از «ثبت چله» و «اصلاح خروج» جدا نشان بده. |
| N-03 | سند بازگشت/reversal رسمی و stateful برای اسناد | هیچ جدول/route reversal به‌نام برای نخ/طاقه/ضایعات یافت نشد؛ اصلاح با update/delete فیزیکی، `resetCycle` برای admin، یا جایگزینی فاکتور است. | جوجو نباید reversal خیالی پیشنهاد دهد؛ مسیر اصلاح موجود را با هشدار و مجوز نمایش دهد. |
| N-04 | شیفت واقعی کارخانه: باز/بسته شدن، شیفت‌بندی و تسویهٔ رزرو در پایان شیفت | هیچ جدول/route shift یافت نشد. `offline_salon_sessions` نشست دستگاه است و `close_all` فقط نشست‌ها را می‌بندد؛ رزرو/کد را آزاد نمی‌کند. `machine_consumption` snapshot است، نه shift settlement. | «شیفت» را مترادف نشست دستگاه نگیر؛ تسویه/بستن مالی و عملیاتی ادعا نکن. |
| N-05 | تخصیص پایدار اپراتور/دستگاه به ماشین و وضعیت مستقل ماشین، و سهم چند هم‌باف/هم‌کار | `salon.user_salon`/`production_waste.operator_name` فقط ثبت‌کننده‌اند؛ ماشین متن آزاد است. ثبت تخصیص پود چند دسته‌ای و چند مالک ممکن است، اما مفهوم co-weaver/سهم شریک روی یک طاقه یا roll allocation دیده نشد. وضعیت ماشین از چلهٔ فعال مشتق است (`activeMachineStatus`، `main.go:5175-5280`). | وضعیت ماشین را از اسناد/CHELLE نشان بده؛ برای هم‌باف چندگانه فقط واقعیت `nakh_salon` را نشان بده و سهم مالکیت را «نامشخص» بگذار. |

این پنج مورد «نبود ادعای اثبات‌شده در کد» است، نه حکم دربارهٔ اینکه مدیر از کارخانه چه می‌خواهد. پیش از تبدیل هر یک به rule قابل BLOCK باید دانش عملیاتی و طراحی داده تأیید شود.

## 5. تطبیق با مثال «گردش ورود چله» مدیر

مدیر این توالی را پیشنهاد داده بود: ورود نخ → خروج نخ برای چله‌کشی → خروج نورد خالی → ورود چله آماده → ثبت چله و شناسنامه → ظاهر شدن در فهرست گره → انتخاب برای گره. نتیجهٔ مقایسه با کد:

1. «ورود نخ» وجود دارد و سند `nakh_vor` می‌سازد (W-A01).
2. «خروج نخ برای چله‌کشی» فقط با `destination_type=warper` و مقصد=چله‌پیچ سند می‌شود؛ کنترل آن aggregate و در ابعاد مالک/هم‌بافت/نخ است، نه بر اساس یک بچ/انبار/فرد (W-A02).
3. «خروج نورد خالی» واقعاً وجود دارد؛ ولی الزام آن برای ثبت چله در handler جدید `chelle` (از مسیر `saveChelleReturn`) وجود دارد. سند `empty_beam_out` وضعیت ذخیره‌شده ندارد و برگشتش از چله مشتق می‌شود (W-B01/W-B02).
4. «ورود چله» وجود دارد، ولی از نظر داده **«برگشت نخ از چله‌پیچ + تشکیل شناسنامهٔ چله»** است، نه ورود جداگانهٔ نخ به انبار. وزن چله با نخ ارسالی همان چله‌پیچ/مالک/هم‌بافت/نخ مقایسه می‌شود (W-B02).
5. پس از ثبت چله، `machin_chelle` خالی است و شماره/هم‌بافت/وزن در شناسنامه ثبت می‌شود؛ اما تنها ثبت چله برای نمایش در فهرست گره کافی نیست: باید `machin_chelle` خالی باشد و هیچ گره تاریخی متناظر نداشته باشد (W-B03). گره هم بعد از ثبت، `machin_chelle` را پر می‌کند (W-C01).
6. «چلهٔ معتبر در فهرست گره» طبق کد فقط `machin_chelle` خالی و نبود گره قبلی است؛ **شرط وزن، مصرف، برگشت نورد در فرمول همان فهرست نیست**. اعتبار عملیاتی کامل‌تر ممکن است سیاست مدیر باشد و باید `PROPOSED` بماند.

**نتیجه:** ترتیب کلی مدیر با کد هم‌خوان است، اما سه دقیق‌سازی لازم دارد: خروج نورد پیش از `POST /chelle` اجباری است؛ «ورود چله» سند تبدیل نخ نزد چله‌پیچ/ثبت شناسنامه است؛ و «انتخاب‌شدن در گره» تابع `machin_chelle` خالی و فقدان سابقهٔ گره است، نه بازدید صفحه یا تغییر UI.

## 6. جمع‌بندی وضعیت برای فاز بعد

- نقشهٔ شواهد این فایل برای خواندن ماشینی جوجو، ورودی **طراحی** است نه Schema آمادهٔ اجرا.
- برای هر rule آینده باید `rule_id`، `evidence`، `decision`، `preconditions`، `source_of_truth`، `stale_after` و `approval_status` وجود داشته باشد.
- هیچ rule بر پایهٔ «نام تب» ساخته نمی‌شود؛ شناسایی مرحله از endpoint/گذرواژهٔ خواندنی و اسناد واقعی همان tenant گرفته می‌شود.
- اگر API خطا/تایم‌اوت داد، جوجو `UNKNOWN` می‌دهد؛ اگر رکورد نبود `NOT_FOUND`؛ این دو یکسان نیستند. جزئیات در `JOJO-RULE-CATALOG.fa.md` و `WORKFLOW-EXCEPTIONS.fa.md`.

### شواهد متقاطع آزمون‌ها (بدون ادعای اجرای آن‌ها در این بخش)

فهرست حداقلی تست‌های مرتبط: `operations_acceptance_test.go` (موازنه/خروج/چله/ضایعات/گره)، `beam_formula_test.go` (snapshot/فرمول)، `machine_formula_apply_test.go`، `gere_assignment_test.go`، `chelle_return_test.go`، `salon_weft_stock_test.go`، `salon_stock_rules_test.go`، `weight_precision_test.go`، `loading_test.go`، `out_invoice_unlimited_test.go`، `offline_salon_auth_test.go`، `offline_salon_bootstrap_test.go`، `offline_salon_stock_parity_test.go`، `offline_salon_weft_reservations_test.go`، `offline_salon_coordinator_test.go`، `offline_salon_presence_test.go`، `postgres_tenant_integration_test.go`.

اجرای واقعی و نتیجهٔ آن در `PHASE-0-AUDIT-REPORT.fa.md` ثبت شده است؛ وجود این نام‌ها در فایل تست به‌تنهایی PASS نیست.

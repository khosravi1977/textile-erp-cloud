# گزارش اجرای تست — Textile ERP v4.1

**تاریخ Snapshot:** 2026-12-12  
**Branch:** `fix/operational-stock-and-delete-safety`  
**PR:** [#144](https://github.com/khosravi1977/textile-erp-cloud/pull/144)

## وضعیت تست‌ها در Snapshot ثبت‌شده

| Commit / Run | نوع | نتیجه | تفسیر |
|---|---|---|---|
| `4afbf85f9e176973f109f79da1bdf02cccc30389` / CI run `48950163382` | CI اصلی | SUCCESS | مجموعه تست‌های تعریف‌شده در آن HEAD موفق شد؛ تغییرات بعدی chelle هنوز در این run نبودند. |
| `4afbf85f9e176973f109f79da1bdf02cccc30389` / Firewall run `48950163501` | Firewall + portal smoke | SUCCESS | Guard self-test، Guardها و Portal firewall contract smoke پاس شدند. |
| `9cc1100c82ae5dbee19a47369921c4b036c383fe` / CI run `48950353273` | CI اصلی | FAILURE | کامپایل Operational به علت import اشتباه در `chelle_return.go`: `strings` بلااستفاده بود و `fmt` وارد نشده بود. |
| `9cc1100c82ae5dbee19a47369921c4b036c383fe` / Firewall run `48950353287` | Firewall | SUCCESS | Guardهای منبع و Portal smoke پاس شدند؛ این موفقیت، خطای compile در CI اصلی را خنثی نمی‌کند. |
| `60d0e3fe6282f6d5c38361c7381f77c4a71bfe7f` / CI run `48950439602` | CI اصلی | FAILURE | همان import compile error در آن HEAD رفع نشده بود. |
| `60d0e3fe6282f6d5c38361c7381f77c4a71bfe7f` / Firewall run `48950439565` | Firewall | SUCCESS | Guardها پاس شدند. |
| `d1ed785c6e0acc2d8c713fa3f2e3e439c69e0dbd` / Firewall run `48950636295` | Firewall | SUCCESS | Guard self-tests، Guardهای اصلی، Portal smoke و commit-lint پاس شدند. |
| `d1ed785c6e0acc2d8c713fa3f2e3e439c69e0dbd` / CI run `48950636292` | CI اصلی | IN PROGRESS در زمان ثبت | پس از شروع تست‌های PostgreSQL/Financial هنوز نتیجه نهایی در این Snapshot مشاهده نشده بود. |
| `37ea16c81836f3efff2597e6c46ff0abafd658d6` / Firewall run `48950560069` | Firewall | SUCCESS | نسخه قبلی Guard را پاس کرد. |
| HEAD فعلی پس از این Snapshot | CI / Firewall | باید از Actions بازخوانی شود | هر commit جدید run تازه ایجاد می‌کند؛ نتیجه HEAD قبلی برای HEAD جدید PASS محسوب نمی‌شود. |

## تکمیل تست‌های PR #144 پس از Snapshot قبلی

| Commit / Run | نوع | نتیجه | تفسیر |
|---|---|---|---|
| `94a97ef5fd4341dc18d2f463cfe648a74295c108` / CI run `48971463131` | CI اصلی | SUCCESS | تمام مراحل quality job شامل Operational tests، PostgreSQL tenant integration، هر دو frontend، Portal، Telegram، Compose و Kustomize پاس شدند. تست reset غیرفعال و حفظ داده نیز در همین HEAD اجرا شد. |
| `94a97ef5fd4341dc18d2f463cfe648a74295c108` / Firewall run `48971463201` | Firewall + commit-lint | SUCCESS | Guardها و commit-lint موفق شدند. |
| `d3ee9a0b4c6a4d32bcb389287363630758b52f49` / CI run `48971852357` | CI اصلی | IN PROGRESS | پس از افزودن PostgreSQL test برای رقابت دو نمونه API و fault-injection مربوط به search_path؛ نتیجه این SHA هنوز نهایی نشده است. |
| `d3ee9a0b4c6a4d32bcb389287363630758b52f49` / Firewall run `48971852364` | Firewall + commit-lint | IN PROGRESS در زمان Snapshot | نتیجه همان HEAD را دوباره از Actions بررسی کنید. |

### تست‌های جدید در HEAD جاری

- `TestPostgresOperationalConcurrentYarnAllocationUsesSharedLock`: دو نمونه مستقل API با دو pool مجزای PostgreSQL برای یک tenant، هم‌زمان تلاش می‌کنند ۶۰+۶۰ کیلوگرم از موجودی ۱۰۰ کیلوگرمی را به سالن تخصیص دهند. انتظار: دقیقاً یک درخواست موفق، یک درخواست ردشده، مانده انبار ۴۰kg و تخصیص کل ۶۰kg.
- `TestOperationalSearchPathDefaultResetFailureRejectsRequest`: با تزریق خطا در انتخاب schema پیش‌فرض، انتظار 500 و عدم اجرای handler.
- `TestOperationalSearchPathTenantSelectionFailureRejectsRequest`: با تزریق خطا در انتخاب schema tenant، انتظار تلاش برای بازگرداندن schema پیش‌فرض، پاسخ 500 و عدم اجرای handler.

این سه تست به HEAD `d3ee9a0...` اضافه شده‌اند؛ تا مشاهده نتیجه run همان SHA، وضعیت آن‌ها **PENDING** است.

## Failure واقعی و اقدام اصلاحی

لاگ CI run `48950353273`:
- `cmd/server/chelle_return.go:10:2: "strings" imported and not used`
- `cmd/server/chelle_return.go:173:34: undefined: fmt`

اقدام اصلاحی:
- `strings` از import حذف شد.
- `fmt` اضافه شد.
- سپس تغییرات دیگری در validation چله و تست‌های یکتایی/immutability اضافه شد.
- CI مجدد برای commitهای بعدی Trigger شده است؛ نتیجه نهایی را از Actions برای آخرین SHA بگیرید.

## تست‌های رگرسیون افزوده‌شده در PR #144

- تخصیص نخ سالن از موجودی دقیق Owner/Hambaft/Yarn.
- رد تخصیص بیش از موجودی.
- جلوگیری از حذف/کاهش ورود نخِ تخصیص‌یافته.
- جلوگیری از کاهش/تغییر خروج نخ به چله‌پیچ به‌نحوی که وزن چله برگشتی بی‌پشتوانه شود.
- حذف طاقه دارای فاکتور خروج، تاریخچه بارگیری یا رزرو.
- ID نامعتبر و رکورد ناموجود در حذف طاقه.
- reset سیکل فقط admin و atomic.
- حذف چله دارای وابستگی.
- حذف گره دارای گردش نخ/تولید/ضایعات.
- حذف نورد خالی پس از برگشت چله ممنوع.
- ویرایش سابقه خروج نورد خالی فقط تا قبل از تکمیل چرخه.
- حذف فاکتور خروج؛ 404 برای فاکتور ناموجود.
- حذف ضایعات/فرمول با lock و rebuild consumption.
- تغییر هویت چله پس از تخصیص ماشین ممنوع.
- جلوگیری از تغییر شماره چله به شماره تکراری در transaction.

## آنچه هنوز تست نشده است

- PostgreSQL concurrent writers برای سایر جریان‌های yarn/beam/stock فراتر از سناریوی رقابت تخصیص سالنِ افزوده‌شده در HEAD جاری.
- Test برای خطای rollback در مسیرهای حذف/اصلاح تراکنشی؛ reset کلی اکنون غیرفعال است و حذف عملیاتی دسته‌جمعی اجرا نمی‌شود.
- restore واقعی backup در Stage و rollback release.
- Tenant isolation با نقش runtime غیر-superuser و NOBYPASSRLS.
- خطای انتخاب schema پیش‌فرض و tenant با fault injection افزوده شده و منتظر نتیجه CI روی HEAD جاری است؛ خطای reset پس از پایان handler و بازیابی اتصال هنوز نیاز به تست PostgreSQL مستقل دارد.
- Production E2E و reconciliation داده واقعی.

**قاعده:** تا زمانی که run آخرین HEAD به نتیجه success نرسیده، PR #144 سبز یا آماده Merge نیست.


## تکمیل تست‌های هم‌زمانی و حذف/فاکتور — کد HEAD abcb8256

| Commit / Run | نوع | نتیجه | تفسیر |
|---|---|---|---|
| `abcb8256ec0b0a173848ab9eb707c1ab777d9832` / CI run `48972762777` | Operational tests | SUCCESS | تمام تست‌های Go عملیاتی از جمله PostgreSQL integration tests در مرحله Operational tests پاس شدند. بقیه مراحل workflow هنوز در زمان Snapshot در حال اجرا بودند. |
| `abcb8256ec0b0a173848ab9eb707c1ab777d9832` / Firewall run `48972762782` | Firewall + portal smoke | PENDING | run هنوز در صف اجرا بود؛ نتیجه PASS نیست. |

### تست‌های جدید در این HEAD

- `TestAcceptanceGereCannotMoveUsedChelleToAnotherMachine`: پس از ثبت حرکت نخ سالن، تغییر ماشین همان چله به M-2 با 409 رد می‌شود و assignment قبلی و movement باقی می‌مانند.
- `TestPostgresGereAndHallYarnAllocationSerializeOnSharedLock`: دو API مستقل با دو pool مجزای PostgreSQL به‌صورت هم‌زمان تخصیص نخ سالن و تغییر ماشین چله را شروع می‌کنند؛ فقط یکی اجازه commit دارد و رابطه machine/beam/movement باید سازگار بماند.
- `TestPostgresInvoiceAndRollDeleteSerializeOnSameRowLock`: صدور فاکتور و حذف طاقه در دو API مستقل رقابت می‌کنند؛ اگر invoice برنده شد roll و `f_khor` باید هر دو بمانند؛ اگر حذف برنده شد هیچ رکورد فاکتور نباید باقی بماند.
- `TestPostgresOperationalConcurrentYarnAllocationUsesSharedLock`: دو تخصیص 60kg در برابر موجودی 100kg؛ دقیقاً یکی موفق و مانده 40kg.
- `TestOperationalSearchPathDefaultResetFailureRejectsRequest`, `TestOperationalSearchPathTenantSelectionFailureRejectsRequest`, `TestOperationalSearchPathCleanupFailureBlocksNextRequest`: fault injection مسیر tenant schema.

### شکست‌های قبلی و اصلاح

- HEAD `9a2e772...`: CI Operational tests به علت انتظار status=400 در تست قدیمی و پاسخ جدید 409 شکست خورد؛ تست با قرارداد تعارض 409 هماهنگ شد.
- Firewall همان HEAD: `main.go` برابر 6540 خط و از سقف 6538 عبور کرده بود. handlerهای `gere` به `gere_handlers.go` منتقل شدند؛ `main.go` به 6334 خط کاهش یافت.
- HEAD `5cb6d942...`: compile error به علت import استفاده‌نشده `strings` در `gere_handlers.go`؛ در commit `abcb825...` حذف شد. Operational tests step روی همین کد پس از اصلاح success گزارش شد.

**وضعیت نهایی:** کد HEAD `abcb825...` مرحله تست عملیاتی را پاس کرده است؛ کل CI/Firewall برای HEAD فعلیِ branch پس از تغییرات مستندات باید دوباره تکمیل شود. نتیجه موفق Operational tests به‌تنهایی به معنای موفقیت کل workflow یا آمادگی Merge نیست.


## تست قفل تراکنشی چرخه بارگیری — HEAD `776c3df...`

| Commit / Run | نوع | نتیجه | تفسیر |
|---|---|---|---|
| `776c3dfd43b4a1205ad5fd119d75b05cb113078d` / CI run `48973561054` | Operational tests | SUCCESS | تست‌های عملیاتی و PostgreSQL integration در همان HEAD موفق شدند؛ Financial/PG migration و Portal هم success بودند. سایر مراحل CI در زمان Snapshot هنوز در حال اجرا بودند. |
| `776c3dfd43b4a1205ad5fd119d75b05cb113078d` / Firewall run `48973561020` | Firewall + portal smoke | SUCCESS | guard self-tests، guards و Portal auth smoke پاس شدند. |

### Regression جدید

- `TestPostgresLoadingSessionRowLockSerializesConfirmCancelAndInvoice`: سه حالت race را روی PostgreSQL با دو pool جداگانه تست می‌کند: confirmation پس از لغو، invoice finalization با snapshot لغوشده، و cancel درخواست‌شده روی جلسه completed. تست از یک تراکنش مستقل برای نگه داشتن قفل ردیف جلسه استفاده می‌کند و انتظار دارد writer دوم تا بعد از commit متوقف بماند و سپس status واقعی را ببیند.
- مسیرهای confirmation، cancellation و invoice finalization اکنون session row را ابتدا lock می‌کنند و سپس (در صورت نیاز) roll rows را lock می‌کنند. Active→cancelled/completed باید دقیقاً یک ردیف را تغییر دهد.

**وضعیت نهایی:** مرحله Operational tests برای HEAD `776c3df...` موفق است. CI کامل برای HEAD مستندات به‌روزشده بعدی هنوز باید بازبینی شود؛ نتیجه این مرحله به‌تنهایی آمادگی Merge یا Production را ثابت نمی‌کند.


## تست‌های چرخه بارگیری و لغو — HEAD کد `d2a9534`

| Commit / Run | نوع | نتیجه | تفسیر |
|---|---|---|---|
| `d2a9534a99999cdba538d6cfcd67483853405f3f` / CI run `48973787028` | Operational tests | SUCCESS | تمام تست‌های Go عملیاتی و PostgreSQL integration در همان HEAD پاس شدند؛ شامل تست قفل loading session و تست لغو موفق/آزادسازی رزرو. |
| همان HEAD / Firewall run `48973787010` | Firewall + portal smoke | SUCCESS | guard self-tests، guards و Portal auth smoke پاس شدند. |
| همان HEAD / Full CI | اجرای کلی | IN PROGRESS در Snapshot | پس از موفقیت تست‌های مالی، PostgreSQL، عملیاتی، Portal و build مالی؛ Financial UI regression و مراحل بعدی هنوز اجرا می‌شدند. |

### Regressionهای جدید چرخه بارگیری

- `TestPostgresLoadingSessionRowLockSerializesConfirmCancelAndInvoice`: سه حالت stale snapshot با PostgreSQL و دو pool مستقل: confirmation پس از لغو، invoice finalization پس از لغو، و cancel درخواست‌شده روی جلسه completed.
- `TestLoadingSessionCancellationReleasesReservationAndRejectsLateConfirmation`: مسیر عادی لغو موفق، آزادسازی reservation، status=`cancelled` و رد confirmation بعدی با 410.
- همه مسیرهای نوشتن session اکنون ابتدا loading_sessions row را lock می‌کنند و سپس (در صورت نیاز) salon roll row را؛ RowsAffected برای active→cancelled/completed برابر 1 الزام شده است.

### Release blocker مربوط به RLS

- Static source review تأیید کرد `deploy/docker-compose.vps.yml` از `DB_USER` به‌عنوان `POSTGRES_USER` و همچنین برای هر دو API runtime استفاده می‌کند.
- `DB_APP_USER` در env example تعریف شده ولی Compose آن را pass نمی‌کند و script ایجاد role به init directory متصل نیست.
- این نقص در فایل‌های استقرار CONFIRMED است؛ وضعیت role روی VPS زنده UNVERIFIED است. تست cross-tenant با runtime role غیر-superuser انجام نشده و به علت نبود اتصال runtime/Stage BLOCKED است.
- PostgreSQL docs تصریح می‌کند superuserها RLS را bypass می‌کنند. مرجع رسمی: https://www.postgresql.org/docs/current/ddl-rowsecurity.html و https://docs.docker.com/guides/postgresql/immediate-setup-and-data-persistence/.

**وضعیت:** کد Operational روی HEAD `d2a9534...` پاس شده؛ PR کامل هنوز تا اتمام full CI و حل Release Gate امنیت نقش runtime، بازبینی مستقل و Stage backup/restore آماده Merge یا Production نیست.


## New PostgreSQL concurrency regression — waste vs. beam reassignment

- Test: `TestPostgresWasteRevalidatesBeamAfterWaitingForStockLock`.
- Setup: two independent PostgreSQL pools and an isolated tenant schema; the waste API request is deliberately blocked behind the same tenant-scoped advisory lock used by stock/beam writers.
- Race: while waste is waiting, a second transaction changes the gere/chelle assignment from M-1 to M-2 and commits.
- Expected: stale M-1 waste request returns HTTP 409, writes no production_waste row, and M-2 remains the active machine.
- Code guard: exact chelle ID/number/machine relationship is rechecked in the waste transaction immediately after acquiring the stock lock.
- Execution status: **CI_PENDING** on the latest PR #151 commit; no PASS claim until GitHub Actions records the test as successful.

# برنامه اصلاحات — Textile ERP v4.1

## اصول اجرایی

- هیچ اصلاحی روی `main` یا Production بدون PR، CI، rollback plan و Gateهای امنیتی انجام نمی‌شود.
- هر تغییر باید تست بازتولید، Regression و بررسی اثر بر داده تاریخی داشته باشد.
- قبل از تغییرات DB/Role/Migration، backup معتبر و restore آزمایش‌شده در Stage الزامی است.
- مواردی که به فرضیه کسب‌وکار PENDING وابسته‌اند، تا تأیید مالک فرایند نساجی Verified Fixed نمی‌شوند.

## فاز A — اصلاحات عملیاتی فوری (در PR #144)

| اولویت | مورد | اقدام | پذیرش |
|---|---|---|---|
| P0 | پاک‌سازی ناقص سیکل تولید | endpoint برای مدیر نیز با 410 غیرفعال؛ حذف کنترل اجرایی UI و نمایش علت؛ طراحی مجدد فقط با backup/restore، آرشیو و reconciliation کامل | non-admin = 403 و admin = 410؛ هیچ رکورد عملیاتی تغییر نکند |
| P0 | Race در تخصیص نخ سالن | موجودی داخل tx پس از قفل؛ تست دو نمونه مستقل API/PostgreSQL در PR #144 افزوده شده | تنها یک تخصیص ۶۰kg از موجودی ۱۰۰kg موفق شود؛ مانده نهایی ۴۰kg |
| P0 | Race در خروج/ورود نخ | عملیات stock mutation مشترک و transactional | مانده منفی یا حذف/ویرایش ناسازگار ممنوع |
| P0 | کنترل مانده چله‌پیچ | محاسبه ارسال/برگشت در tx قفل‌شده | وزن چله از موجودی ارسال‌شده بیشتر نشود |
| P1 | حذف طاقه | کنترل فاکتور/بارگیری/رزرو + PostgreSQL FOR UPDATE روی همان ردیفی که فاکتور و تأیید بارگیری قفل می‌کنند | تست رقابت دو instance؛ یا فاکتور/رزرو ثبت شود و حذف 409، یا حذف برنده شود و فاکتور 400/404؛ هرگز سند یتیم ساخته نشود |
| P1 | حذف/ویرایش چله، گره و نورد | قفل مشترک stock mutation؛ بازخوانی تخصیص چله/ماشین داخل تراکنش؛ جلوگیری از انتقال چله مصرف‌شده | تست SQLite و رقابت PostgreSQL دو instance؛ identity چله و حرکت نخ با هم سازگار بمانند |
| P1 | حذف ضایعات/فرمول | قفل و بازسازی مصرف در همان تراکنش | rebuild اتمیک و 404 برای نبود رکورد |
| P1 | خروج فاکتور | تراکنش و پاسخ 404 برای مورد ناموجود | no-op success ممنوع |

**وضعیت:** کد در PR #144. Firewall روی HEADهای اخیر موفق شده است؛ CI اصلی برای آخرین HEAD باید نتیجه نهایی خود را گزارش کند. PR هنوز ادغام نشده است.

## فاز B — جداسازی Tenant و امنیت دیتابیس

### B0. Finding now confirmed in checked-in VPS Compose — HIGH / RELEASE BLOCKER

- `deploy/docker-compose.vps.yml:10` passes `DB_USER` as `POSTGRES_USER` to the PostgreSQL 16 image.
- `deploy/docker-compose.vps.yml:71` and `:134` pass the same `DB_USER` to Financial API and Operational API runtime.
- `deploy/.env.vps.example:6-7` defines `DB_APP_USER` and `DB_APP_PASSWORD`, but the Compose file does not use or pass them.
- `deploy/postgres-init/01-create-app-role.sh` exists, but there is no `/docker-entrypoint-initdb.d` mount or other invocation in the checked-in VPS Compose path. `publish-images.yml` mirrors upstream `postgres:16-alpine`; it does not bake this script into the image.
- PostgreSQL official image documentation identifies `POSTGRES_USER` as the bootstrap superuser name; PostgreSQL documentation states superusers always bypass RLS. Therefore the checked-in VPS Compose path gives both APIs a superuser identity. This is a confirmed deployment-source flaw; whether the running VPS currently uses the same Compose revision and DB role remains **UNVERIFIED**.
- `financial/.../migrations/012_012_tenant_rls_policies.up.sql` enables RLS, but does not enable FORCE RLS; header comment already marks FORCE as a production requirement.

**Do not hot-change credentials or Compose.** Both APIs run migrations during application startup on their primary connection. A safe correction must separate migration/owner access from runtime, adjust API bootstrapping, grant existing and future object privileges, decide FORCE RLS/table ownership, and prove upgrade/rollback on a restored Stage clone. Until then this is a Release Gate blocker.

### B1. Runtime PostgreSQL roles — HIGH

1. نقش bootstrap/migration و نقش API runtime را جدا کن.
2. نقش runtime برای هر سرویس حداقل دسترسی لازم را داشته باشد؛ باید `NOSUPERUSER`، `NOCREATEDB`، `NOCREATEROLE` و `NOBYPASSRLS` باشد.
3. جدول‌ها، sequenceها، functionها، schemaها و default privileges را برای role runtime کامل کن.
4. RLS policies را برای تمام جدول‌های tenant-scoped inventory، production، journals، settlements، reports و audit logs map کن.
5. درباره FORCE RLS تصمیم بگیر؛ مالک جدول، role و مسیر migration را به‌دقت مدیریت کن.
6. تست‌های مثبت و منفی cross-tenant را با همان role runtime اجرا کن.
7. rollout سازگار با نسخه قبل، credential rotation، backup/restore و rollback را در Stage ثابت کن.

**STOP:** تا وقتی role واقعی Production، image digest، ownership، backup و restore مشخص نیست، Compose و رمزهای Production را تغییر نده.

### B2. Operational search_path — HIGH

1. مسیرهای `SET search_path` در login/session middleware را trace کن.
2. خطای reset دیگر نباید نادیده گرفته شود؛ PR #144 اکنون پیش از handler، انتخاب schema پیش‌فرض را الزامی کرده و شکست default/tenant selection را fail-closed می‌کند.
3. تست تزریق خطا برای شکست default reset و tenant selection در PR #144 اضافه شده؛ نتیجه CI آخرین HEAD باید جداگانه تأیید شود.
4. هنوز تست parallel tenant switching با خطای post-handler reset و اتصال PostgreSQL چندنمونه‌ای لازم است.
5. در فاز بعد، connection pinning و transaction-local search_path / set_config را به‌عنوان راهکار معماری پایدار ارزیابی کن.

### B3. CompanyID context — HIGH

1. تمام call-siteهای `normalizeCompanyID` و `requestctx.CompanyID` را inventory کن.
2. fallback شرکت 1 را برای مسیرهای API/async بررسی کن.
3. tenant context نامعتبر باید fail-closed باشد، مگر یک internal migration path صریح و مجاز.
4. تست JWT، API key، background worker، Telegram و portal bridge را با context خالی/نامعتبر انجام بده.

## فاز C — Financial startup/readiness

1. `RunMigrations` و عملیات seed را به required/optional طبقه‌بندی کن.
2. خطای required migration باید سرویس را از readiness خارج کند یا startup را fail کند.
3. تست failure وسط migration و retry/idempotency بساز.
4. یک migration status/health check قابل مشاهده داشته باش.
5. تغییرات را در Stage با نسخه قبل و rollback plan اجرا کن.

## فاز D — پوشش کامل گردش مواد و داده

1. تمام جداول/endpointهای تغییر‌دهنده stock را استخراج و مبدأ/مقصد تراکنش‌ها را map کن.
2. جریان F01–F11 را مطابق v4.1 تکمیل کن.
3. دانه‌بندی reconciliation: Owner + Hambaft + Yarn + Beam + Machine + Unit + تاریخ + هر Lot/Specification موجود.
4. مرز هر تبدیل واحد را مستند کن؛ هیچ تبدیل Ne/Nm/Denier/وزن/متراژ بدون ضریب تأییدشده ایجاد نکن.
5. تراکنش، rollback، idempotency، duplicate submissions و concurrency در PostgreSQL تست شوند.
6. تطبیق موجودی افتتاحیه، ورودی‌ها، خروجی‌ها، چله، نخ سالن، مصرف، ضایعات، طاقه و فاکتور خروج انجام شود.
7. خروجی کنترل اختلاف باید شامل کلید هویت، واحد اصلی، سند مبدأ، سند مقصد و evidence باشد.

## فاز A تکمیلی — چرخه بارگیری و لغو هم‌زمان (PR #144)

| اولویت | مورد | اقدام | پذیرش |
|---|---|---|---|
| P0 | تأیید بارکد بعد از لغو جلسه | خواندن/قفل جلسه با SELECT FOR UPDATE پیش از قفل طاقه؛ اعتبارسنجی status و expiry داخل transaction | تأیید پس از لغو 410؛ بدون reservation یا session item تازه |
| P0 | صدور فاکتور با snapshot قدیمی جلسه | قفل جلسه قبل از قفل طاقه‌ها؛ بررسی مجدد invoice/customer/kala/status؛ RowsAffected برای active→completed | جلسه لغوشده فاکتور نگیرد؛ invoice و session completion اتمیک باشند |
| P0 | لغو جلسه پس از تکمیل | قفل جلسه و بررسی مالک/وضعیت داخل transaction؛ RowsAffected باید 1 باشد | لغو جلسه completed با 410 رد شود؛ رزروها فقط بعد از لغو موفق حذف شوند |
| P1 | حذف یک قلم از بارگیری | قفل و اعتبارسنجی فعال بودن جلسه قبل از حذف item/reservation | جلسه بسته‌شده قلم یا رزرو جدید را تغییر ندهد |

**Lock order:** تمام write pathهای بارگیری/فاکتور ابتدا ردیف `loading_sessions` را قفل می‌کنند و سپس به سراغ ردیف‌های `salon` می‌روند. مسیرهای cancellation/cleanup فقط ردیف جلسه و رزروها را لمس می‌کنند و نباید بعد از قفل جلسه برای قفل طاقه تلاش کنند.

**Regression:** `TestPostgresLoadingSessionRowLockSerializesConfirmCancelAndInvoice` سه حالت stale snapshot را با دو pool مستقل PostgreSQL و lock کنترل‌شده اجرا می‌کند. مرحله Operational tests روی HEAD `776c3df...` موفق است؛ کل CI/Firewall برای HEAD فعلی هنوز باید تکمیل شود.

## Release Gate

Merge فقط وقتی مجاز است که:
- آخرین HEAD PR، تمام CI/Firewall/commit-lint را پاس کرده باشد.
- reviewer مستقل/Adversarial تغییرات را بررسی کرده باشد.
- تست‌های PostgreSQL، concurrency و regression موفق باشند.
- DB role، tenant isolation و backup/restore Gateها برای Release مربوط به آن بررسی شده باشند.
- rollback راه‌اندازی/تست شده باشد.
- مالک پروژه Release را تأیید کند.

Production deployment در این مرحله انجام نشده و نباید از وضعیت CI به‌عنوان تأیید سلامت Production برداشت شود.


### فاز A تکمیلی — هم‌زمانی هویت چله و طاقه (PR #144)

| اولویت | مورد | اقدام | پذیرش |
|---|---|---|---|
| P0 | تخصیص گره در برابر ورود نخ سالن | gere، nakhSalon و ثبت طاقه از lockSalonMaterials مشترک استفاده می‌کنند؛ داده ماشین/چله داخل transaction دوباره خوانده می‌شود | تست رقابت PostgreSQL با دو pool؛ دقیقاً یک عملیات از دو عملیات ناسازگار commit شود |
| P0 | جابه‌جایی چله مصرف‌شده به ماشین دیگر | اگر گردش نخ سالن، تولید، ضایعات یا خروج نورد به چله متصل است، تغییر ماشین با 409 رد شود | سابقه پایین‌دست به شناسه ماشین دیگری منتقل نشود |
| P0 | صدور فاکتور در برابر حذف طاقه | DELETE ردیف salon را با FOR UPDATE قفل می‌کند؛ سپس dependencyهای فاکتور/بارگیری/رزرو را بررسی می‌کند | تست دو API مستقل؛ فاکتور یا حذف برنده می‌شود، سند یتیم ممنوع |

شواهد: TestAcceptanceGereCannotMoveUsedChelleToAnotherMachine, TestPostgresGereAndHallYarnAllocationSerializeOnSharedLock, TestPostgresInvoiceAndRollDeleteSerializeOnSameRowLock. مرحله Operational tests روی HEAD abcb8256 موفق است؛ کل CI/Firewall در زمان این ثبت هنوز کامل نشده است.


## B4. Static financial API-key identity — HIGH / CONDITIONAL RELEASE REVIEW

Source reviewed on the current financial authorization proposal:
- `financial/internal/presentation/middleware/auth.go`, `resolveIdentity`, API-key branch.
- If `FINANCIAL_API_KEY` is configured and matches, the identity is built from caller-supplied `X-Company-ID`, `X-User-ID`, and `X-User-Role`; missing values default to company 1, user 1, role admin.
- The regular JWT path requires a positive company/user ID and a non-empty role.
- The checked-in VPS and financial environment examples inspected during this audit do not declare `FINANCIAL_API_KEY` or `ALLOW_DEV_AUTH`. This does not prove that the live VPS lacks either variable.

**Classification:** HIGH / DESIGN_WEAKNESS; runtime activation and integration ownership UNVERIFIED. No production exploitation or cross-tenant read/write was tested or observed.

**Required next steps:**
1. Identify every legitimate consumer of the API-key branch and verify which environments set the variable; inspect runtime configuration only with read-only authorized access.
2. If retained, provision a fixed server-side identity mapping from key to one tenant, fixed service principal, and least-privilege permission set. Never derive tenant or role authorization from caller-supplied headers.
3. Add positive and negative integration tests: fixed-tenant access allowed; changing `X-Company-ID` or `X-User-Role` must not change identity; missing/rotated key rejected.
4. If there is no supported integration, remove/disable this authentication branch through a reviewed change after confirming no production consumer relies on it.
5. Keep D-SEC-002 open until the runtime configuration and permitted integration scope are verified. No secret rotation or Production change from this audit session.

**STOP:** do not disable or rotate the key on Production until its consumers, rollback and compatible release path are confirmed.


### D-OPS-011 — ضایعات در برابر تغییر تخصیص چله

- **Guard:** پس از گرفتن `lockSalonMaterials`، شناسه و شماره چله و رابطه فعلی آن با ماشین، در همان تراکنش دوباره بررسی شود.
- **Conflict behavior:** اگر فقط snapshot پیش از قفل با ماشین درخواست تطبیق داشته باشد و پس از گرفتن قفل دیگر چله با آن ماشین مرتبط نباشد، درخواست با HTTP 409 رد شود.
- **Regression:** `TestPostgresWasteRevalidatesBeamAfterWaitingForStockLock` با دو pool مستقل، قفل واقعی PostgreSQL، انتقال M-1 به M-2 در حین انتظار و اثبات عدم درج ضایعات قدیمی.
- **Release status:** FIXED_IN_PR_CI_PENDING؛ تا موفقیت CI و بازبینی مستقل بسته نشود.

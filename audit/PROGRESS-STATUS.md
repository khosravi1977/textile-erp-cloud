# وضعیت پیشرفت ممیزی Textile ERP — v4.1

**تاریخ ثبت:** 2026-12-12  
**مخزن:** `khosravi1977/textile-erp-cloud`  
**Commit مبنای ممیزی:** `51cf88e6d93a66930abc124033304fc311d970a0`  
**شاخه اصلاحات:** `fix/operational-stock-and-delete-safety`  
**Pull Request:** [#144](https://github.com/khosravi1977/textile-erp-cloud/pull/144)  
**Issue پیگیری اصلی:** [#130](https://github.com/khosravi1977/textile-erp-cloud/issues/130)

> این سند برای تحویل کار به عامل/تیم بعدی است. پیش از هر ادامه، HEAD واقعی شاخه و وضعیت Actions را از GitHub دوباره بخوانید؛ SHA ثبت‌شده در این سند فقط خط مبنای Snapshot اولیه است.

## 1. وضعیت کلی

| بخش | وضعیت | توضیح |
|---|---|---|
| بازیابی MASTER PROMPT v4.1 | تکمیل | فایل کامل 1,220 خطی در گفت‌وگو خوانده شد. |
| احراز Commit و ساختار مخزن | تکمیل | Tree کامل، 442 فایل و 92 دایرکتوری؛ Commit مبنا ثبت شد. |
| فاز صفر — وضعیت دسترسی و محیط | ناقص | سورس و GitHub Actions قابل دسترسی؛ دیتابیس زنده، بکاپ Production، Restore و Stage مستقل احراز نشده‌اند. |
| ممیزی جریان مواد عملیاتی | در حال انجام | ورود نخ، خروج به چله‌پیچ، برگشت چله، گره/تخصیص ماشین، نخ سالن، پود انتقالی، تولید، ضایعات، طاقه و فاکتور خروج بررسی شده‌اند؛ نگاشت کامل تمام شاخه‌ها هنوز باقی است. |
| امنیت چندمستاجری مالی/عملیاتی | یافته‌های اولیه ثبت شده | RLS/runtime role و search_path نیازمند بررسی و تست ایزوله‌اند. |
| اصلاحات عملیاتی | در PR #144 | فقط روی شاخه مجزا؛ main و Production تغییر نکرده‌اند. |
| تست‌های نسخه نهایی | در حال اجرا | در زمان ثبت این Snapshot، Firewall روی HEAD قبلی موفق و CI اصلی روی HEAD جاری هنوز در حال اجرا بود. نتیجه نهایی را فقط از Actions بخوانید. |
| Production E2E و Reconciliation | BLOCKED | دسترسی احراز‌شده به DB/VPS/Stage در این نشست موجود نبود. |

## 2. معماری احراز‌شده در سورس

- Backendها سه ماژول Go مستقل هستند: `financial`، `operational_cycle_go` و `portal_server`.
- Frontendهای مالی و عملیاتی با React/Vite ساخته می‌شوند.
- پایگاه داده اصلی در Compose برابر PostgreSQL 16 است؛ SQLite برای داده قدیمی/تست/انتقال نیز در کد پشتیبانی می‌شود.
- Redis، Docker Compose و اجزای مانیتورینگ Prometheus/Grafana در Manifestها حضور دارند.
- بخش عملیاتی PostgreSQL از Schema مجزا برای Tenantها استفاده می‌کند و جداول عملیاتی را در فهرست `operationalTenantTables` جابه‌جا/مهاجرت می‌کند.
- مبنای اولیه: Tree شامل 442 blob؛ 192 فایل Go و 37 فایل SQL.

## 3. اصلاحات انجام‌شده در PR #144

1. کنترل موجودی تخصیص نخ به سالن و مرجوعی نخ به داخل تراکنش و پس از گرفتن قفل مشترک منتقل شد.
2. ثبت/ویرایش/حذف ورود نخ و ثبت/ویرایش/حذف خروج نخ در تراکنش و با قفل مشترک قرار گرفت؛ کاهش یا حذف ورود نخِ تخصیص‌یافته/مصرف‌شده رد می‌شود.
3. ویرایش یا حذف خروج نخ به چله‌پیچ که مبنای وزن چله برگشتی است، وقتی مانده را از وزن چله‌های ثبت‌شده کمتر کند، رد می‌شود.
4. ثبت و ویرایش چله، مانده خروج نخ نزد چله‌پیچ را پس از قفل و داخل همان تراکنش دوباره محاسبه می‌کند؛ بررسی قدیمی پیش از تراکنش حذف شد.
5. یکتایی شماره چله در تراکنش و پس از قفل کنترل می‌شود؛ تغییر هویت چله دارای وابستگی‌های پایین‌دست متوقف می‌شود.
6. حذف چله/گره، طاقه، خروج نورد خالی، ضایعات، فرمول ماشین و فاکتور خروج، شناسه و وجود رکورد و وابستگی‌های مهم را کنترل می‌کند؛ بازسازی مصرف در تراکنش انجام می‌شود.
7. حذف و ویرایش خروج نورد خالی پس از ثبت چله برگشتی محافظت می‌شود؛ ویرایش نورد قبلی/جدید با قفل‌های مرتب‌شده انجام می‌شود.
8. پاک‌سازی کلی سیکل تولید برای admin نیز با HTTP 410 غیرفعال شد؛ پیاده‌سازی قبلی فقط بخشی از جداول را حذف می‌کرد و می‌توانست تاریخچه نخ، نورد، ضایعات، فاکتور و بارگیری را ناسازگار کند. UI کنترل اجرایی ندارد و علت غیرفعال بودن را نشان می‌دهد.
9. برای حفظ Guard سقف اندازه فایل، توابع mutation از `main.go` به `stock_mutation_handlers.go` منتقل شدند.

## 4. فایل‌های کد مهم برای ادامه

- `operational_cycle_go/cmd/server/stock_mutation_handlers.go`: کنترل موجودی و mutationهای نخ/سالن/طاقه؛ reset-cycle اکنون fail-closed با 410 است.
- `operational_cycle_go/cmd/server/chelle_return.go`: ثبت و ویرایش چله، قفل نورد، کنترل مانده نخ چله‌پیچ و یکتایی شماره چله.
- `operational_cycle_go/cmd/server/main.go`: مسیرهای حذف چله، گره، نورد خالی، ضایعات، فرمول و فاکتور خروج.
- `operational_cycle_go/web/src/App.jsx`: نمایش پیام غیرفعال بودن reset برای مدیر، بدون دکمه یا ورودی تأیید.
- `operational_cycle_go/cmd/server/operations_acceptance_test.go`: تست‌های رگرسیون افزوده‌شده.

## 5. ریسک‌های باز با اولویت

- **HIGH — SEC-RLS-001:** Compose از `DB_USER` هم برای `POSTGRES_USER` و هم برای API runtime استفاده می‌کند؛ نمونه مقدار `erp_user` است. در Docker Official Postgres، `POSTGRES_USER` نقش superuser می‌سازد. Migrationهای RLS در بخش عمده جداول فقط ENABLE دارند و نقش superuser RLS را دور می‌زند. این پیکربندی خلأ کنترل دفاعی را تأیید می‌کند، اما نشت واقعی بین مشتریان اثبات نشده و نقش واقعی Production نیز مشاهده نشده است.
- **HIGH — OPS-TENANT-001:** `serializeDatabaseAccess` خطاهای تغییر/بازگردانی `search_path` را نادیده می‌گیرد؛ باید fail-closed و با تست PostgreSQL ایزوله شود.
- **HIGH — SEC-RLS-002:** `normalizeCompanyID` در صورت نبود CompanyID، مقدار 1 را برمی‌گرداند؛ تمام call-siteها و مسیرهای خارج از middleware باید بررسی شوند.
- **MEDIUM — FIN-STARTUP-001:** خطای اجرای Migration/EnsureFinancialUsers در API مالی فقط log می‌شود و سرویس ادامه می‌یابد؛ fail-fast/readiness باید طراحی شود.
- **BLOCKED:** دسترسی مستقیم Production DB، backup، restore، staging و Reconciliation مشتریان برقرار نشده است.

## 6. قواعد ادامه برای عامل بعدی

1. HEAD شاخه `fix/operational-stock-and-delete-safety` و وضعیت PR #144 را دوباره از GitHub بخوان.
2. اجرای CI مربوط به دقیق‌ترین HEAD را مبنا قرار بده؛ نتیجه commit قبلی را به commit جدید تعمیم نده.
3. هیچ PASS بدون اجرای تست و مشاهده نتیجه گزارش نشود.
4. آزمون‌های PostgreSQL/CI را از تست‌های SQLite تفکیک کن.
5. اصلاحات RLS/runtime role، search_path و Production migration را بدون محیط Stage/backup/rollback قابل اثبات اجرا یا Merge نکن.
6. هیچ Merge، Release یا Production deployment بدون Gateهای v4.1 و شواهد rollback انجام نشود.
7. در گزارش پوشش از وضعیت‌های MEASURED / NOT_APPLICABLE / NOT_VERIFIED / BLOCKED / INCONCLUSIVE استفاده کن؛ درصد ساختگی نساز.

## 7. اقدام بعدی

- دریافت نتیجه نهایی CI برای HEAD فعلی PR #144.
- رفع هر شکست تست و اجرای مجدد تا نتیجه سبز کامل.
- تکمیل نگاشت F01–F11 و Relation Map برای تمام جدول‌ها و APIهای عملیاتی/مالی.
- تکمیل گزارش Tenant Isolation، DB Role و fail-closed search_path در محیط ایزوله.
- ادامه ممیزی 20 حوزه تخصصی به‌صورت Workstreamهای مشخص؛ استقلال Agent جداگانه ادعا نشود.


## 8. اصلاح تکمیلی — بستن reset ناقص (2026-12-12)

- PR: #144 — branch `fix/operational-stock-and-delete-safety`.
- اصلاح backend: `stock_mutation_handlers.go` — `resetCycle` برای درخواست admin پس از احراز نشست/نقش با `410 Gone` خاتمه می‌یابد؛ هیچ DELETE یا transaction مخرب اجرا نمی‌شود.
- اصلاح UI: بخش اجرایی reset حذف شد و فقط دلیل غیرفعال بودن نمایش داده می‌شود.
- تست جدید: `TestAcceptanceResetCycleIsDisabledAndPreservesOperationalData`؛ انتظار 403 برای manager و 410 برای admin و حفظ ردیف‌های `nakh_vor`, `nakh_salon`, `salon`.
- Commits کد ثبت‌شده: `a7f6fc32f60ba4f5520e3e4db4a1f67e7a5d530b`, `1b18a03db75eb13e128466eec416a995b5f1b075`, `cae955966d10825ff3d83dfe55b3727dd83eb2b4`.
- CI/Firewall برای HEAD پس از این اصلاح باید جداگانه بررسی شود؛ تا مشاهده runهای همان SHA، وضعیت تست این تغییر NOT_RUN است.
- Defect جدید `D-OPS-007` به علت ناقص بودن dependency graph ثبت شد؛ این یافته از D-OPS-001 (کنترل دسترسی) تفکیک شده است.
- هیچ merge، deployment یا عملیات روی Production انجام نشده است.


## 9. اصلاح fail-closed چندمستاجری و تست PostgreSQL هم‌زمانی (2026-12-12)

- HEAD کد: `136f187f39c14a6aa19f5d3cd331ef8c445915a6` برای middleware و `d3ee9a0b4c6a4d32bcb389287363630758b52f49` پس از افزودن تست‌ها.
- `serializeDatabaseAccess` اکنون پیش از هر API request، موفقیت بازگرداندن connection به schema پیش‌فرض را الزامی می‌کند؛ در خطا handler اجرا نمی‌شود.
- شکست انتخاب schema tenant نیز با پاسخ 500 متوقف می‌شود و تلاش برای بازگرداندن schema پیش‌فرض ثبت می‌شود. خطای cleanup پس از handler با log بحرانی ثبت می‌شود؛ درخواست بعدی تا reset موفق به handler نمی‌رسد.
- دو تست fault injection به `postgres_tenant_integration_test.go` افزوده شده‌اند: شکست reset پیش‌فرض و شکست انتخاب tenant.
- تست PostgreSQL رقابت دو نمونه مستقل API با poolهای مجزا اضافه شد: دو درخواست ۶۰kg روی موجودی ۱۰۰kg؛ انتظار فقط یک commit و مانده ۴۰kg.
- Workflow CI در فایل `.github/workflows/ci.yml` یک PostgreSQL 16 service دارد و `TEST_POSTGRES_DSN` را به job می‌دهد؛ بنابراین `postgres_tenant_integration_test.go` در CI نباید به علت نبود DSN skip شود.
- آخرین CI/Firewall قبل از این تست‌های جدید: commit `94a97ef...` — CI run `48971463131` SUCCESS، Firewall run `48971463201` SUCCESS؛ این run شامل reset-disable test است اما تست‌های جدید دانه‌بندی رقابت چندنمونه‌ای و search_path نیست.
- CI/Firewall آخرین HEAD `d3ee9a0...` در زمان این ثبت هنوز در حال اجرا هستند؛ نتیجه نهایی PENDING است.
- موارد باز: PostgreSQL runtime role/RLS، fail-closed در سایر مسیرهای company context، صحت business key هم‌بافت پود (owner/yarn)، تست خطای cleanup پس از handler و Production backup/restore/reconciliation.
- هیچ merge، deployment، migration یا تغییر Production انجام نشده است.


## 10. هم‌زمانی تخصیص چله/ماشین، تولید و حذف طاقه/فاکتور (2026-12-12)

- HEAD کد ثبت‌شده: abcb8256ec0b0a173848ab9eb707c1ab777d9832؛ PR #144 هنوز Open و روی base commit 51cf88e6 قرار دارد.
- مسیر gere به فایل مستقل operational_cycle_go/cmd/server/gere_handlers.go منتقل شد تا Guard سقف اندازه main.go رعایت شود. main.go در HEAD فعلی 6334 خط است (سقف Guard برابر 6538).
- ثبت/ویرایش تخصیص گره اکنون در transaction و پس از گرفتن lockSalonMaterials، رکورد قدیمی گره و چله مقصد را دوباره می‌خواند. تغییر ماشین چله‌ای که در گردش نخ سالن، تولید، ضایعات یا خروج نورد استفاده شده با 409 متوقف می‌شود.
- nakhSalon و salon پس از lock مشترک، machine/beam identity و snapshot را دوباره بررسی می‌کنند تا داده pre-transaction stale وارد موجودی/تولید نشود.
- تست‌های جدید: TestAcceptanceGereCannotMoveUsedChelleToAnotherMachine و TestPostgresGereAndHallYarnAllocationSerializeOnSharedLock.
- مسیر حذف طاقه در stock_mutation_handlers.go اکنون برای PostgreSQL همان ردیف salon را با FOR UPDATE قفل می‌کند؛ فاکتور خروج و تأیید بارگیری نیز از helper tagheForUpdate استفاده می‌کنند. پس از قفل، dependencyهای f_khor, loading_session_items, loading_reservations بازبینی می‌شوند.
- تست جدید TestPostgresInvoiceAndRollDeleteSerializeOnSameRowLock دو pool/API مستقل را در رقابت ثبت فاکتور و حذف طاقه اجرا می‌کند؛ invariant پذیرش: فاکتور/طاقه هرگز از هم جدا نشوند.
- CI run 48972762777 برای HEAD abcb825: مرحله Operational tests = SUCCESS؛ شامل تست‌های PostgreSQL تازه. Financial tests/migrations، Portal، UI builds قبلاً در همان job success شده‌اند. مراحل Telegram relay، Telegram proxy، Compose و Kustomize هنوز در زمان Snapshot تکمیل نشده بودند.
- Firewall run مربوط به همان SHA 48972762782 در صف/در انتظار اجرا بود؛ نتیجه نهایی PENDING.
- CI قبلی شکست خورد: در HEAD 9a2e772 تست قدیمی برای وضعیت چله غیرفعال 400 انتظار داشت، درحالی‌که قرارداد جدید 409 است؛ همچنین فایل main.go از سقف 6538 خط عبور کرده بود. تست با 409 هماهنگ شد، gere handlers به فایل مستقل منتقل شدند و import بلااستفاده strings حذف شد. آخرین Operational tests step موفق است.
- یافته‌های جدید D-OPS-008 (race تخصیص چله/ماشین در برابر نخ سالن) و D-OPS-009 (race فاکتور خروج در برابر حذف طاقه) در Defect Register ثبت شدند.
- Merge/Deployment/Production/DB زنده همچنان انجام نشده‌اند.


## 11. قفل تراکنشی چرخه بارگیری (2026-12-12)

- HEAD کد: `776c3dfd43b4a1205ad5fd119d75b05cb113078d` در PR #144.
- helper جدید `operational_cycle_go/cmd/server/loading_session_tx.go`: خواندن جلسه با `SELECT ... FOR UPDATE` بر اساس ID یا Token، فقط با کلیدهای مجاز.
- `confirmLoadingTaghe`: جلسه داخل transaction و پیش از قفل طاقه خوانده می‌شود؛ وضعیت/انقضا مجدداً بررسی می‌شود؛ تأیید برای جلسه لغوشده/تکمیل‌شده با 410 رد می‌شود.
- `cancelLoadingSession`: خواندن و مجوز مالک/مدیر داخل transaction و تحت قفل جلسه؛ وضعیت فعال کنترل می‌شود؛ RowsAffected باید دقیقاً 1 باشد؛ رزروها فقط پس از انتقال موفق active→cancelled پاک می‌شوند.
- `outInvoice`: اگر توکن بارگیری دارد، داخل transaction ابتدا ردیف جلسه را قفل و status/invoice/customer/kala را مجدداً اعتبارسنجی می‌کند، سپس طاقه‌ها را قفل می‌کند؛ انتقال active→completed هم RowsAffected=1 را الزام می‌کند.
- `removeLoadingTaghe`: جلسه را قفل و active/expiry را بررسی می‌کند؛ پس از بسته‌شدن جلسه حذف قلم/رزرو ممنوع است.
- Lock order همسان برای confirm و invoice: loading session row → salon roll row. مسیر cancel/session cleanup ردیف طاقه را قفل نمی‌کند.
- تست PostgreSQL جدید `TestPostgresLoadingSessionRowLockSerializesConfirmCancelAndInvoice` سه حالت را بازتولید می‌کند: تأیید پس از لغو؛ صدور فاکتور با snapshot لغوشده؛ و درخواست لغو روی جلسه‌ای که به completed تغییر کرده است. تست از قفل واقعی ردیف PostgreSQL در یک pool و handler در pool دوم استفاده می‌کند.
- CI run `48973561054` برای HEAD `776c3df...`: مرحله Financial tests/PostgreSQL migration = SUCCESS؛ Operational tests = SUCCESS؛ Portal tests = SUCCESS؛ مراحل UI/Telegram/Compose/Kustomize هنوز در زمان Snapshot تکمیل نشده‌اند.
- Firewall run `48973561020` برای HEAD `776c3df...`: SUCCESS؛ guard self-tests، guards و Portal auth smoke پاس شدند.
- یافته جدید `D-OPS-010` ثبت شد؛ evidence تست عملیاتی PASS است، اما full CI برای HEAD فعلی هنوز PENDING.
- هیچ Merge/Deployment/Production/DB زنده‌ای انجام نشده است.


## 12. تأیید نقص نقش PostgreSQL در Compose (2026-12-12)

- `deploy/docker-compose.vps.yml:10`: `POSTGRES_USER=${DB_USER}`.
- `deploy/docker-compose.vps.yml:71` و `:134`: هر دو API همان `DB_USER` را برای اتصال runtime می‌گیرند.
- `deploy/.env.vps.example:6-7` متغیرهای `DB_APP_USER` و `DB_APP_PASSWORD` دارد، اما Compose آن‌ها را در service env وارد نمی‌کند.
- `deploy/postgres-init/01-create-app-role.sh` وجود دارد اما در Compose به `/docker-entrypoint-initdb.d` متصل نشده و مسیر اجرای دیگری در این deployment تعریف نشده است. Workflow `publish-images.yml` تصویر `postgres:16-alpine` upstream را mirror می‌کند؛ script به آن image bake نشده است.
- براساس مستندات رسمی PostgreSQL image، `POSTGRES_USER` نام superuser bootstrap است؛ PostgreSQL RLS برای superuser و BYPASSRLS bypass می‌شود. در نتیجه **Compose ثبت‌شده** API runtime را با superuser راه‌اندازی می‌کند. این نقص در source/deployment config CONFIRMED است؛ وضعیت role روی VPS زنده همچنان UNVERIFIED است.
- Migration 012 فقط `ENABLE ROW LEVEL SECURITY` دارد و `FORCE ROW LEVEL SECURITY` در SQL فعال نشده؛ comment ابتدای migration هم این کار را برای production لازم می‌داند.
- Defect `D-SEC-001` با severity HIGH به‌روزرسانی شد: `OPEN_BLOCKED_RUNTIME_ROLE_VERIFICATION_AND_MIGRATION_DESIGN`.
- اصلاح مستقیم Compose یا rotation credentials انجام نشد؛ هر دو API migration را در startup با همان DB connection اجرا می‌کنند. راهکار ایمن نیازمند DB_MIGRATION_USER/owner مستقل، DB_APP_USER runtime، grants روی جداول/sequenceهای موجود و آینده، تصمیم FORCE RLS/ownership، تست tenant context، Stage clone، backup/restore/rollback است.
- Release Readiness همچنان BLOCKED / NOT READY؛ Production/VPS/DB واقعی تغییر نکرده است.


## 13. اصلاح راه‌اندازی مالی و بررسی احراز هویت API key (2026-12-12)

- یافته `D-FIN-001` از حالت OPEN به `FIXED_IN_PR_150_CI_FIREWALL_SUCCESS_REVIEW_PENDING` منتقل شد.
- PR #150 روی branch مستقل `fix/financial-startup-fail-fast-20261212`، stacked بر PR #146 ساخته شد. خطای Migration یا `EnsureFinancialUsers` اکنون مانع شروع workerها و HTTP listener می‌شود.
- چهار تست startup اضافه شد: ترتیب Migration قبل از bootstrap؛ توقف bootstrap در خطای Migration؛ بازگرداندن خطای bootstrap؛ و رد callbackهای nil.
- CI run `48980738414` برای HEAD `715aeee5e4a526aed31bda36525b9b2bf1d4dc79`: **SUCCESS**. مراحل Financial tests/PostgreSQL migration، Operational tests، Portal، UI regression، buildها، Telegram، Docker Compose و Kustomize همگی موفق.
- Firewall run `48980738442`: **SUCCESS**؛ guards، Portal firewall smoke و commit-lint موفق.
- PR #150 هنوز Draft/Open است؛ review مستقل و ترتیب ادغام زنجیره #146 هنوز باز است. هیچ Merge یا Production deploy انجام نشده است.
- در PR #143 تست قدیمی ویرایش هزینه پس از mitigation با تست ثبت اولیه جایگزین شد؛ تست جداگانه fail-closed برای edit/delete حفظ شد. HEAD جدید `05307aa078e60266714630a33ecbaf41bee3276a`؛ CI run `48980993842` و Firewall run `48980993883` در زمان این ثبت هنوز در جریان‌اند؛ Operational tests و همه Firewall guardها تا این لحظه موفق‌اند.
- یافته `D-SEC-002` ثبت شد: شاخه `FINANCIAL_API_KEY` در `resolveIdentity`، tenant/user/role را از headerهای درخواست می‌گیرد و برای company/user و role fallbackهای 1/admin دارد. این مسیر در صورت فعال بودن، به کلید و tenant ثابت محدود نیست. پیکربندی زنده Production **UNVERIFIED** است و این میان‌بُر در manifestهای استقرار بررسی‌شده نمونه/فعال‌سازی نشده است؛ بنابراین بهره‌برداری فعلی یا نشت واقعی tenant ادعا نمی‌شود.
- اقدام امن: use-case این مسیر و متغیرهای runtime باید احراز شود؛ در صورت نیاز، API key به tenant و role ثابت map شود. حذف فوری بدون شناسایی مصرف‌کننده انجام نشد.
- D-SEC-001 همچنان Release Gate blocker است: نقش واقعی PostgreSQL روی VPS، backup/restore Stage و rollout کم‌دسترسی احراز نشده‌اند.
- Reviewer A/B مستقل هنوز PENDING است. Production E2E، backup restore و reconciliation داده واقعی BLOCKED باقی مانده‌اند.


## 14. بررسی مجدد معنای مالک در مانده چله‌پیچی — 2026-12-12

- در بازبینی اولیه شرط SQL در `warperYarnAmountsTx`، احتمال جمع‌شدن خروج مالکان مختلف مطرح شد؛ اما بررسی دقیق truth table نشان داد مالکان صریح با شاخه اول شرط جدا می‌مانند.
- شاخه OR دوم فقط ردیف‌هایی را نیز شامل می‌کند که مالک مؤثرشان با مقصد/چله‌پیچ یکی است؛ این وضعیت می‌تواند شامل رکوردهای قدیمی با فیلد مالک خالی و رکوردهای backfillشده باشد.
- تست دو مالک با مالک صریح، نقص ادعاشده را بازتولید نمی‌کرد؛ بنابراین patch و تست موقت از شاخه حذف شدند و هیچ D-OPS-011 ثبت نشد.
- رفتار legacy هنوز **BUSINESS_RULE_UNVERIFIED** است و باید با تاریخچه نسخه قدیمی و تطبیق ردیف‌های واقعیِ مالک‌خالی/مالک‌برابر-مقصد روشن شود. تا آن زمان شرط fallback تغییر داده نمی‌شود.
- این بررسی فقط روی سورس و داده آزمایشی است؛ هیچ query یا تغییری روی Production انجام نشده است.


## 15. کنترل هم‌زمانی ثبت ضایعات در برابر انتقال چله — 2026-12-12

- بازبینی `productionWaste` نشان داد چله/ماشین پیش از تراکنش و قفل مشترک خوانده می‌شود؛ بعد از انتظار برای قفل، این رابطه دوباره کنترل نمی‌شد.
- یافته `D-OPS-011` با شدت HIGH و وضعیت `FIXED_IN_PR_CI_PENDING` ثبت شد. تا اجرای تست، آن را به‌عنوان نقص بازتولیدشده در Production یا فساد داده زنده گزارش نمی‌کنیم.
- اصلاح در PR #151: بلافاصله بعد از `lockSalonMaterials` و پیش از محاسبه موجودی/ثبت ضایعات، رابطه چله با ماشین در همان تراکنش دوباره بررسی می‌شود؛ اگر تخصیص در فاصله انتظار تغییر کرده باشد، API با HTTP 409 متوقف می‌شود.
- تست PostgreSQL `TestPostgresWasteRevalidatesBeamAfterWaitingForStockLock` از دو pool مستقل، قفل advisory واقعی، انتقال چله M-1 به M-2 درحالی‌که درخواست ضایعات منتظر است، و الزام عدم درج رکورد ضایعات قدیمی استفاده می‌کند.
- نتیجه تست هنوز `CI_PENDING` است؛ تا پایان CI، PASS اعلام نمی‌شود.
- هیچ Production/DB/customer data تغییری نکرده است.

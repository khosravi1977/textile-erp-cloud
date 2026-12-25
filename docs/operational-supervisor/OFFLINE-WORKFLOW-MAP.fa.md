# نقشهٔ گردش کار آفلاین — فاز صفر

> Baseline: `2358cc1fd0a047301fa12b32226f8b43306317d2`؛ ۱۴۰۵/۱۰/۰۴.
> این سند آنچه را که **واقعاً در کد** پیاده شده از آنچه فقط در backlog/طراحی آمده جدا می‌کند. شواهد ثابت می‌کند PWA آفلاین فقط برای «ثبت طاقهٔ تولید» است؛ نه ثبت ورود نخ، خروج نخ، چله، گره، تخصیص نخ سالن، ضایعات، بارگیری یا فاکتور خروج.

## 1. دامنهٔ فعلی

`operational_cycle_go/offline_salon_web` یک PWA مستقل با Vite است که از مسیر `/offline-salon/` سرور عملیاتی و از درگاه پرتال در `/operational/offline-salon/` ارائه می‌شود. سرویس‌ورکر، manifest، SQLite WASM و اپ در همان دامنه‌اند (`docs/OFFLINE_SALON_PHASE1.md:3-13`؛ `offline_salon_static.go:23-32`).

**آنچه آفلاین هست:** دیدن snapshot مرجع، ثبت طاقهٔ `production_roll` با کد lease، دیدن صف/ردشده‌ها/وضعیت، ذخیرهٔ محلی، تلاش مجدد idempotent.

**آنچه آفلاین نیست:** گره، چله، ورود/خروج نخ، ورود نخ سالن، ضایعات، فاکتور خروج/بارگیری؛ endpointهای آنلاین آنها نیاز به نشست و ارتباط دارند. `OFFLINE_SALON_PHASE1.md:7-9` صریحاً exit invoice/loading را خارج از فاز ۱ می‌داند.

## 2. معماری واقعی آفلاین

```mermaid
flowchart LR
  UI["فرم PWA / فرم‌های ui"] --> DB["Worker SQLite WASM<br/>OPFS، یا fallback حافظه + IndexedDB"]
  UI --> SYNC["SyncEngine<br/>single-flight Web Lock"]
  SYNC --> API["API سرور<br/>bootstrap، code-lease، sync، presence"]
  DB --> LEASE["code_leases / outbox / rolls / refs"]
  DB --> IDB["IndexedDB: snapshot کامل DB در fallback"]
  SYNC --> OUT["Outbox"]
  OUT --> API
  API --> SRV["Go API + PostgreSQL/SQLite tenant"]
  SRV --> RCPT["offline_sync_receipts<br/>idempotency"]
  SRV --> SALON["salon + machine_consumption<br/>سند پذیرفته‌شده"]
```

- اجرای SQLite به‌صورت WASM در Web Worker است، نه main thread؛ همهٔ عملیات DB در `requestQueue` سریال می‌شوند (`offline_salon_web/src/db/db.worker.js:90-105,475-490`).
- ماندگاری اولویت‌دار **OPFS** (`/offline-salon-v1.sqlite3`) است؛ اگر OpfsDb در دسترس نباشد، fallback «حافظه + ذخیره/بازخوانی snapshot در IndexedDB» است؛ اگر IndexedDB هم نباشد، `storageMode=memory` و برنامه بدون ماندگاری است (`db.worker.js:48-152,173-199`). بنابراین ادعای «همه‌جا SQLite پایدار» قابل اثبات نیست؛ fallback باید در UX با هشدار روشن شود.
- tab owner/lock: یک تب مالک DB است و تب دیگر کارت مسدودی می‌بیند (`src/main.js:142-166,252-266`)؛ sync با `navigator.locks` و single-flight `ifAvailable` از ارسال هم‌زمان چند تب جلوگیری می‌کند (`syncEngine.js:396-442`). اگر browser lock نباشد، اطلاع «فقط یک تب باز باشد» و skip می‌شود.
- **منبع حقیقت**: سرور. snapshot مرجع و برآورد موجودی محلی فقط تخمین‌اند؛ هر نوشتن نهایی در سرور با handler همان `salon` و همان قواعد دوباره اعتبارسنجی می‌شود (`offline_salon_production.go:33-37`؛ `domain/stock.js:1-9`).

### 2.1 جدول‌های محلی مهم (`src/db/schema.js`, SCHEMA_VERSION=3)

| جدول | نقش |
|---|---|
| `ref_chelles` (PK مرکب `chelle_id, machine`) | snapshot چله/ماشین/موازنهٔ تار و پود در زمان دریافت |
| `ref_machines`, `ref_machine_last_roll`, `ref_pod_options`, `ref_products`, `ref_chelle_formulas`, `ref_machine_formulas`, `ref_label`, `ref_label_headers` | snapshot مرجع مورد نیاز فرم و انتخاب پود/فرمول/برچسب |
| `code_leases` | lease محلی؛ `lease_id`, device/user, start/end/next code, status, timestamps |
| `rolls` | طاقهٔ محلی با `roll_code` یکتا، `client_uuid` یکتا، payload، status/error/server_id/lease_id |
| `outbox` | صف پایدار با UUID یکتا، payload/hash، status CHECK (`pending`,`sending`,`synced`,`rejected`)، attempts، `resubmit_of`، `superseded_by`، server_id |
| `sync_log` | تاریخچهٔ مختصر ارسال‌ها/خطاها |
| `sync_meta` | `device_id`, `snapshot_version`, `snapshot_loaded_at`, `last_sync_at`, `backoff_until`, `schema_version`, ... |

مهاجرت محلی افزایشی است: schema نسخه ۳، جدول `ref_chelles` در صورت نبود `machine` در PK ساخته/بازنویسی می‌شود؛ ستون `username` به `code_leases` اضافه می‌شود (`schema.js:73-99`).

## 3. توالی واقعی ثبت آفلاین

1. **ورود/آماده‌سازی کاربر** — کاربر باید یک بار آنلاین وارد شود. در حالت offline مرورگر، اگر کاربر ذخیره‌شدهٔ قبلی وجود داشته باشد UI با برچسب offline کاربر را می‌پذیرد؛ در غیر این صورت بلوک می‌شود (`src/ui/app.js:188-231`). این «trust محلی» برای نمایش/صف است، نه احراز هویت سرور؛ sync بعدی نشست را دوباره می‌سنجد.
2. **snapshot و رزرو پود** — `GET /api/offline-salon/bootstrap?device_id=...` با menu `salon`. ماشین‌ها، چله‌ها/فرمول‌ها، دو چلهٔ اخیر، آخرین طاقه، محصولات و گزینه‌های پود برمی‌گردد؛ سرور در همان tx `offline_weft_reservations` دستگاه را جایگزین می‌کند (`offline_salon_bootstrap.go:148-...`؛ `offline_salon_weft_reservations.go:113-215`). snapshot نسخه/زمان دارد؛ در sync، `snapshot_version` تغییر یافته با `replaceRefSnapshot` ذخیره می‌شود (`db.worker.js:224-231`, `syncEngine.js:220-263`).
3. **lease کد** — `POST /api/offline-salon/code-lease` با `need=ensure|more`، `count` بین ۱..۱۰۰، `device_id` و شناسه/next کد قبلی. `offlineRemainingLeaseTx` ابتدا بازهٔ active متعلق به همین کاربر/دستگاه/entity را نگه می‌دارد (`offline_salon_coordinator.go:154-186`)؛ بنابراین retry پس از گم‌شدن پاسخ بازهٔ تکراری نمی‌سازد.
4. **capture محلی** — `allocateCodeAndEnqueue`:

   - draft را با `validateRollDraft` اعتبارسنجی می‌کند؛
   - `buildRollPayload` و hash canonical JSON را می‌سازد؛
   - در یک `BEGIN IMMEDIATE` (transaction): code از lease فعال allocate می‌کند، `rolls` را با status `pending` درج می‌کند و ردیف `outbox` با همان `client_uuid`/`payload_hash` را می‌نویسد؛
   - پیش از allocate، `checkLocalStock` را با snapshot/پولک/rollهای محلی می‌سنجد؛
   - در خطای ذخیره/commit، snapshot قبلی DB در fallback بازگردانده می‌شود تا کد و صف از هم جدا نشوند (`db.worker.js:255-326,138-152`).

   payload دقیق در `src/sync/protocol.js:266-285` و envelope در `:287-319` تعریف شده است. RFC / ISO date conversion: `tarikh` جلالی معتبر نگه داشته می‌شود؛ server `offlineJalaliDateRe` آن را می‌پذیرد.
5. **نمایش پس از capture** — رکورد با status pending و کد تخصیصی نمایش داده می‌شود. این کد از lease است؛ کد «پیش‌نمایش» `next-salon-id` آنلاین نیست. یک هشدار مهم: ردیف pending به‌معنای پذیرش سرور نیست.
6. **claim و ارسال** — `claimBatch` FIFO حداکثر 25 (سقف 50) ردیف از pending مالک username lease را به sending می‌برد؛ `syncEngine` حداکثر `MAX_BATCHES_PER_RUN` (پیش‌فرض ۴) دسته را می‌فرستد؛ هر batch envelope با device_id/app_version/batch_id/records تشکیل می‌شود (`offline_salon_web/src/sync/syncEngine.js:265-394`؛ `db/outbox.js:47-73`؛ `protocol.js:311-319`).
7. **پاسخ per-record** — سرور `offlineProcessSyncRecord` هر ردیف را جدا پردازش و نتیجهٔ `synced`/`rejected` برمی‌گرداند؛ کلاینت فقط results متعلق به submitted set و non-duplicate را اعمال می‌کند (`syncEngine.js:335-352`). ردیف‌های claimed بی‌پاسخ به pending برمی‌گردند؛ رکوردهای `synced` از صف منطقاً بسته می‌شوند اما ردیف تاریخچه باقی می‌ماند.
8. **بعد از پذیرش** — سرور در یک tx: اعتبارسنجی نهایی، درج `salon` با `id_salon=roll_code`، `rebuildConsumptionTx`، کاهش رزرو پود همان دستگاه، به‌روزرسانی `next_code`/status lease، درج receipt synced. اگر پاسخ پس از commit گم شود، retry با همان UUID receipt قبلی را می‌بیند و اثر دوم نمی‌گذارد (`offline_salon_production.go:133-225`؛ `offline_salon_sync.go:176-245`).

## 4. idempotency، پذیرش/رد و تعارض واقعی

| موضوع | رفتار کد | نتیجه برای جوجو |
|---|---|---|
| کلید idempotency | `client_uuid` ۸..۶۴ کاراکتر `[A-Za-z0-9-]`؛ `payload_hash` SHA-256 ۶۴ رقم hex. receipt با همان UUID+hash پاسخ تکراری می‌دهد (`offline_salon_sync.go:15-18,151-203,225-245`). | نتیجهٔ قبلی را دوباره اعمال کن؛ اثر جدید نساز. اگر hash متفاوت بود `IDEMPOTENCY_KEY_REUSED` = تعارض قطعی، نه retry. |
| تکرار در همان batch | `DUPLICATE_IN_BATCH` برای occurrence دوم؛ records بیش از 50 → 400. | پیام و رد: داده را اصلاح/شفاف کن. |
| خطای گذرا | handler خطای غیرقطعی برمی‌گرداند → `offlineSyncAbort` 500؛ tx همان رکورد rollback؛ کل batch در پاسخ 500 تمام می‌شود و receiptی برای رکوردهای بعدی ساخته نمی‌شود؛ رکوردهای قبلی ممکن است commit شده باشند. | «همه یا هیچ» نیست. صف را pending/retry نگه دار؛ با همان UUID بی‌خطر retry کن. |
| رد قطعی کسب‌وکار | نتیجه `rejected` و receipt با errorCode/message ذخیره می‌شود؛ ردیف محلی `rejected` می‌ماند (`offline_salon_sync.go:269-284`؛ `outbox.js:110-125`). | نمایش دلیل، حفظ داده، اصلاح آگاهانه؛ هیچ auto-delete/auto-resubmit نیست. |
| اصلاح ردشده | `resubmitRejected`: UUID جدید، همان `roll_code`/`lease_id`، payload جدید، `resubmit_of`؛ ردیف قدیم `superseded_by` می‌گیرد؛ اگر roll قبلاً synced باشد `ALREADY_SYNCED` (`db.worker.js:328-397`). | این یک سند جدید در تاریخچه/آودیت است؛ کد را دوباره تخصیص نده. |
| lease/user/device mismatch | `LEASE_OWNER_MISMATCH`, `CODE_NOT_LEASED`, `CODE_LEASE_REVOKED`؛ اعتبار مالک/بازه در همان handler (`offline_salon_production.go:60-84`). | راهنمای ورود با همان کاربر؛ موتور نباید خودکار از lease دیگری استفاده کند. |
| کد تکراری/رزرو‌شده | `DUPLICATE_CODE` اگر `salon` همان کد را داشته باشد؛ قبل از tx و داخل tx هم چک می‌شود (خط 86-92,146-151). | BLOCK با کد/پیام؛ نیاز بررسی مدیر. |
| کهنگی snapshot | `STALE_REFERENCE` اگر چله دیگر eligible نباشد؛ `FORMULA_STALE` اگر فرمول از snapshot تغییر کرده و `formula_source` != manual؛ چک موجودی و فرمول دوباره سمت سرور. | GUIDE به بازخوانی snapshot/فرمول یا کنترل گره؛ نتیجهٔ قبلی UI را به‌عنوان حقیقت نگه ندار. |
| تغییر فرمول در حین ارسال | `known.Configured` و مقادیر متفاوت → رد؛ مقادیر جدید با `formula_source=manual` می‌توانند مجوز تأیید جدید باشند (خط 122-125). | فرم را نگه دار؛ پیشنهاد بازبینی و ثبت/تأیید مجدد؛ خودکار از copy قدیمی استفاده نکن. |
| رزرو هم‌زمان پود | سرور رزرو دیگران را کم می‌کند؛ پذیرش فقط در محدودهٔ سهم دستگاه/مانده؛ کمبود → `STOCK_INSUFFICIENT`. | WARN/BLOCK با مقدار need/available؛ آزادکردن رزرو دیگران کاری نیست که JoJo انجام دهد. |
| کاربر ناشناخته/نشست | 401/403 → `authRequired` و توقف sync؛ ورود مجدد دسترسی را برمی‌گرداند؛ outbox حفظ می‌شود. | UNKNOWN تا نشست معتبر؛ صف را پاک نکن. |
| مشکل ذخیرهٔ محلی | نوشتن DB/IndexedDB خطا → ردیف sending باقی می‌ماند و `recoverStaleSending` در boot آن را pending می‌کند (`db.worker.js:463-489`؛ `outbox.js:177-191`)؛ در fallback نوشتن پس از COMMIT با خطای ذخیره، snapshot قبلی بازگردانده می‌شود. | بازیابی محلی و تلاش دوباره؛ نه فرض موفقیت. |

## 5. retry، زمان‌بندی و بازیابی پس از خاموشی

- Triggers: boot، `online`، `visibilitychange` visible، دکمهٔ manual، هر ۵ دقیقه در صورت pending یا snapshot کهنه، و بعد از enqueue (`syncEngine.js:1-8,444-482`).
- Backoff: `5s * 2^(attempt-1)` با jitter 0.75..1.25، سقف 300s؛ manual از backoff عبور می‌کند (`sync/backoff.js:1-49`؛ `syncEngine.js:396-441`). `attempts/backoff_until` در `sync_meta` ذخیره می‌شود.
- crash/close: در boot و ابتدای `runSync`، رکوردهای `sending` به `pending` برمی‌گردند؛ UUID/hash ثابت است؛ `recoverStaleSending` در `main.js:277-281` و `db.worker.js:412-414` صدا زده می‌شود.
- SQLite محلی در OPFS است، پس reload/restart مرورگر داده را حفظ می‌کند (با فرض در دسترس بودن OPFS). در fallback حافظه+IndexedDB هم snapshot ذخیره می‌شود؛ در `storageMode=memory` ماندگاری تضمین نیست (`db.worker.js:173-199`؛ `schema.js`).
- snapshot stale: `SNAPSHOT_STALE_MS` پیش‌فرض 10 دقیقه در `syncEngine.js:213-217`؛ interval sync با pending >0 یا snapshot کهنه اجرا می‌شود. هیچ‌کدام مجوز قطعی موجودی نیستند.

## 6. نشست آفلاین، lease، رزرو و پایان شیفت

- `sessionLifecycle`: هر session شناسهٔ تصادفی دارد، هر ۳۰ ثانیه heartbeat (اگر آنلاین) و گزارش شمارش صف `pending/sending/rejected` می‌فرستد (`sessionLifecycle.js:34-69`). APIهای `requestCodeLease`, `fetchBootstrap`, `postSync` فقط بعد از تأیید session/حضور عبور می‌کنند (`:94-104`). اگر پاسخ pause بود، `sync.stop()` و کارت توقف نمایش داده می‌شود؛ `reopen` باید صریح باشد (`main.js:283-292`).
- نشست سرور: `open` با heartbeat ساخته می‌شود؛ `pause/pause_all` توسط مدیر/کاربر مجاز به scope خودش؛ `close_all` در پایان شیفت با شرط نبودن صف حل‌نشده/ردشده در گزارش‌های هر دستگاه؛ `close_stale` فقط برای نشست open >100s؛ `close` صرفاً هم‌مالک/هم‌دستگاه. حالت‌ها و اثرها در `OPERATIONAL-STATES.fa.md:2.2` کامل‌اند (`offline_salon_presence.go:14-253`).
- **توقف شیفت ≠ آزادسازی رزرو:** `pause`, `close_all`, `close_stale` تغییر `offline_code_leases`، `offline_weft_reservations` یا هیچ رکورد ورودی سالن/تولید دیگری ایجاد نمی‌کنند؛ تست `offline_salon_presence_test.go:136-166` آن را assert می‌کند و doc `offline-salon-code-coordinator-2026-12-20.md:5-9` نیز صریح است. باز شدن دوباره با همان session_id ممکن نیست؛ heartbeat پس از paused/closed پاسخ pause می‌دهد. بنابراین `reopen` عملاً sessionLifecycle جدید/شناسهٔ تازه می‌سازد.
- **تسویهٔ پایان شیفت در کد مدل مستقل ندارد:** `close_all` فقط سند present/session را می‌بندد؛ سند مالی/انبار/lease تسویه نمی‌شود. تا زمان طراحی آینده، جوجو نباید «شیفت بسته شد پس رزروها آزاد/مصرف شد» بگوید.
- **کنترل کد و شکاف:** شماره‌گذاری فقط از بازه‌های lease/شماره‌های تاریخی/`salon_code_history` عبور می‌کند؛ شکاف آزاد بدون `salon_code_gap_approvals` تأییدشده واگذار نمی‌شود (`offline_salon_coordinator.go:11-43,73-90`؛ `offline_salon_schema.go:16-25`). مدیر در `GET/POST /api/offline-salon/coordination` گزارش می‌بیند و با `approve_gap` (بررسی دو بار در tx) تأیید ثبت می‌کند.
- **رزرو پود/کد و تسویه:** lease `active` تا `exhausted`/`revoked`؛ رزرو پود با هر bootstrap دستگاه جایگزین و با هر sync موفق مصرف می‌شود. هیچ API «settle reservation per shift» پیدا نشد. `salon_discrepancies` و `reconciliation` فقط گزارش می‌خوانند، نه تصحیح.

## 7. APIها و permission

همهٔ routes آفلاین در `offline_salon_static.go:23-32` پشت `requireMenu("salon", ...)` هستند:

| API | handler | کار |
|---|---|---|
| `GET /api/offline-salon/bootstrap` | `offlineSalonBootstrap` | snapshot، رزرو پود دستگاه |
| `POST /api/offline-salon/code-lease` | `offlineSalonCodeLease` | lease/تمدید/بازگردانی بازهٔ باز |
| `POST /api/offline-salon/sync` | `offlineSalonSync` | حداکثر 50 رکورد در batch؛ receipt/idempotency |
| `POST /api/offline-salon/presence` | `offlineSalonPresence` | heartbeat/close؛ ثبت شمارش صف |
| `GET/POST /api/offline-salon/sessions` | `offlineSalonSessions` | فهرست؛ pause، close_all، close_stale، resolve_queue |
| `GET/POST /api/offline-salon/coordination` | `offlineSalonCoordination` | گزارش مدیر/تأیید gap |
| `GET /api/offline-salon/reconciliation` | `salonReconciliation` | گزارش ledger مشتق؛ مدیر/ادمین |
| `GET /api/offline-salon/discrepancies` | `salonDiscrepancies` | گزارش ردشده/صف/کمبود/lease لغوشده؛ مدیر |

باشگاه امنیتی: static assets در handler عملیاتی auth دوم ندارند؛ ولی portal مسیر `/operational/*` را پس از `requireModuleAccess("operational")` proxy می‌کند (`portal_server/main.go:544`). APIها requireMenu salon دارند؛ کاربر عادی به همه نشست‌ها دسترسی ندارد. جزئیات نقش/tenant در `PHASE-0-AUDIT-REPORT.fa.md`.

## 8. موارد NOT_VERIFIED/محدودیت آفلاین

1. **آفلاین‌شدن خروج/بارگیری یا ورود/خروج نخ/گره/چله/ضایعات:** پیاده‌سازی نشده؛ فقط Outbox با entity_type عمومی‌اش زمینه را دارد (اختصاص `offlineEntityHandlers` فقط `production_roll`، `offline_salon_sync.go:79-83`).
2. **چند مرورگر/چند دستگاه واقعی:** مقایسه/آزمون واقعی پایان‌به‌پایان چهار نشست در Production اثبات نشده؛ آزمون‌ها و docs به محدودهٔ SQLite/مرورگر مصنوعی/برخی مشاهده‌های قبلی اشاره دارند و در این فاز ما دوباره مرورگر واقعی اجرا نکردیم. `docs/offline-salon-audit-2026-12-18.md:9-11` نیز می‌گوید ادعای «بدون باگ» یا چهار مرورگر واقعی معتبر نیست.
3. **تضمین freshness snapshot:** interval 5 دقیقه/10 دقیقه؛ دریافت periodic با real-time یکسان نیست. تصمیم موجودی بر اساس snapshot می‌تواند «تخمین کهنه» باشد؛ باید `snapshot_loaded_at` نشان شود.
4. **revoked lease:** مسیر تغییر به revoked در handlerها پیدا نشد؛ مقدار status در مدل/گزارش وجود دارد ولی چرخهٔ لغو رسمی **NOT_VERIFIED** است.
5. **گروه/هم‌باف چندگانه در آفلاین:** رزرو پود به تفکیک `hambaft` و ماشین/چله انجام می‌شود؛ اما تعارض‌های پیچیدهٔ چند مالک/چند هم‌باف و مالکیت/shift مدل روشنی ندارند. `coordination` کسری هر هم‌بافت را گزارش می‌کند اما خودکار حل نمی‌کند.
6. **audit trail محلی/سرور برای اصلاحات ردشده:** resubmit با UUID جدید و receipt ثبت می‌شود، اما مقایسهٔ همهٔ payload نسخه‌ها و دلیل کاربر در این فاز کامل بررسی نشد.

## 9. شواهد آزمون مرتبط (فهرست، نه حکم PASS)

`offline_salon_auth_test.go`, `offline_salon_bootstrap_test.go`, `offline_salon_stock_parity_test.go`, `offline_salon_weft_reservations_test.go`, `offline_salon_coordinator_test.go`, `offline_salon_presence_test.go`, `offline_salon_static_test.go`, `offline_salon_coordinator_postgres_test.go`.
آزمون‌های PWA: `offline_salon_web/tests/*` شامل `stock-estimate`, `outbox`, `sync-outcome`, `session-lifecycle`, `user-*`, `db-concurrency`, `sw-cache-isolation`. نتیجهٔ اجرای واقعی که انجام دادیم فقط در گزارش ممیزی ثبت شده؛ نبود node_modules مانع اجرای PWA در این محیط بود.

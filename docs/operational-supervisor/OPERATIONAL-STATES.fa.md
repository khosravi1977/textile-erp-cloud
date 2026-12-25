# وضعیت‌های واقعی اسناد عملیاتی — فاز صفر

> Baseline: `2358cc1fd0a047301fa12b32226f8b43306317d2` (۱۴۰۵/۱۰/۰۴).
> در این سند «وضعیت» فقط چیزی است که در کد/DB ذخیره یا با قاعدهٔ deterministic مشتق می‌شود. وضعیت آرمانی مثل DRAFT/APPROVED/COMPLETED که به آن ارجاع شده اما در مدل داده فعلی وجود ندارد، به‌عنوان واقعیت ثبت نشده است.

## 1. نتیجهٔ اصلی

- در مدل دادهٔ عملیاتی، **بیشتر اسناد enum وضعیت ندارند.** `nakh_vor`, `nakh_khor`, `chelle`, `gere`, `nakh_salon`, `salon`, `production_waste`, `h_rozmare`, `f_khor` فقط رکوردند و با نوشتن/ویرایش/حذف تغییر می‌کنند.
- enumهای ذخیره‌شده‌ای که یافت شدند:
  - `loading_sessions.status`: `active`, `completed`, `cancelled`, `expired`.
  - `offline_salon_sessions.state`: `open`, `paused`, `closed`.
  - `offline_code_leases.status`: `active`, `exhausted`, `revoked` (مسیر revoke در کد یافت نشد).
  - outbox محلی مرورگر: `pending`, `sending`, `synced`, `rejected`؛ علاوه بر آن `superseded_by` برای جایگزینی/آرشیو.
  - `offline_sync_receipts.status`: `synced` / `rejected` (رسید idempotency).
- «برگشته» نورد، «فعال» بودن چله، «قابل گره» بودن چله، «مصرف‌شده/مسدود» بودن طاقه برای حذف و «کمبود موجودی» وضعیت‌های **محاسباتی**اند.

## 2. وضعیت‌های ذخیره‌شده

### 2.1 جلسهٔ بارگیری/فاکتور خروج — `loading_sessions`

منبع DDL: `operational_cycle_go/cmd/server/main.go:757-761`. کد تغییرها: `main.go:3084-3520` و `main.go:2853-3025`.

| از | رویداد/عملیات | چه کسی / شرط | به | اثر رزرو/موجودی | شاهد |
|---|---|---|---|---|---|
| — | `POST /api/out-invoice/loading` | دارندهٔ menu `out-invoice` (requireMenu روی handler) و نشست کارمند | `active` | رزرو طاقه‌های `items` در `loading_reservations`؛ ابتدا جلسات `active` قبلی همان `created_by` لغو و رزروهایشان آزاد می‌شود. | `main.go:3132-3174` |
| `active` | `cleanupExpiredLoadingSessions` وقتی `expires_at <= now` | هر فراخوانی این cleanup (create/loadingMobile/...) | `expired` | رزروهای جلسات غیر active/منقضی حذف می‌شود. | `main.go:3084-3088` |
| `active` | `DELETE /api/out-invoice/loading/{token}` | ایجادکننده یا `admin`؛ با `employee.UserID == CreatedBy` کنترل می‌شود | `cancelled` | رزروهای همان session حذف می‌شود؛ تأییدهای داخل جلسه باقی می‌مانند. | `main.go:3192-3229` |
| `active` | ایجاد جلسهٔ جدید همان کاربر | همان `created_by` | `cancelled` (قدیمی) | رزروهای sessionهای قبلی همان کاربر حذف می‌شود. | `main.go:3139-3142` |
| `active` | `POST /api/out-invoice` با `loading_session_token` معتبر | handler `requireMenu("out-invoice")`؛ تطابق فاکتور/مشتری/کالا؛ رزرو متعلق به همین session؛ | `completed` | رزروهای همان session حذف می‌شوند، `completed_at` ثبت؛ فاکتور/ردیف‌های `f_khor` در همان tx نوشته می‌شوند. | `main.go:2889-2901,2966-2971` |
| `completed/cancelled/expired` | هر تلاش جدید برای use/confirm/scan همان session | `loadingSessionIsActive` فقط `active` و منقضی‌نشده را می‌پذیرد | بدون تغییر | 410 برای جلسه نامعتبر/منقضی؛ داده مصرف می‌شود. | `main.go:3240-3246,3284-3297` |

جزئیات: `loading_session_items` با UNIQUE(session_id, taghe_code) از تکرار آیتم در همان جلسه جلوگیری می‌کند (`main.go:758`). `confirmLoadingTaghe` پیش از ثبت، کد/کالا/فاکتور/رزرو را دوباره با قفل بررسی می‌کند (`main.go:3397-3472`). حذف آیتم (`removeLoadingTaghe`) فقط item و reservation را حذف می‌کند (`main.go:3474-3495`). لغو جلسه در UI از راه `SalonCoordinator`/`OutInvoice` اتفاق می‌افتد؛ وضعیت `completed` فاکتور فقط با `loading_session_token` وارد مسیر outInvoice می‌شود.

**حالت `loading_sessions` ماشین مالی/انبار نیست:** طبق handlerها از `active` تا `completed` هیچ تغییری در `nakh_vor`, `nakh_khor`, `nakh_salon`, `salon`, `machine_consumption` نوشته نمی‌شود؛ فقط `loading_*` و سپس `f_khor`. به‌همین دلیل خروج محصول در این سند به‌عنوان workflow بدون کسر مستقیم موجودی ثبت شده است.

### 2.2 نشست دستگاه/برنامهٔ آفلاین — `offline_salon_sessions`

DDL: `offline_salon_schema.go:29-33`. کد: `offline_salon_presence.go:14-253`.

| از | رویداد | مجاز برای | به | اثر | شاهد |
|---|---|---|---|---|---|
| — | heartbeat (`action=heartbeat`) با session_id/device_id جدید و کاربر نشست | نشست معتبر با menu `salon` | `open` | `last_seen_at` و گزارش صف ذخیره می‌شود. | `presence:54-72` |
| `open` | heartbeat/`close` از همان session | همان کاربر/دستگاه | `open` یا `closed` | heartbeat فقط زمان را تازه می‌کند؛ `close` → `closed`. | `presence:49-58` |
| `open` | `action=pause` (یک session) یا `pause_all` | در scope کاربر خود؛ admin/manager scope همه؛ مدیر می‌تواند همه را انتخاب کند | `paused` | هیچ رزرو/کد/صفت را تغییر نمی‌دهد؛ در ارتباط بعدی کلاینت pause می‌گیرد. | `presence:169-185` |
| `open` | `action=close_all` | `admin`/`manager` برای همه؛ کاربر عادی فقط نشست‌های خودش | `closed` | اگر دستگاه صف حل‌نشده/ردشدهٔ ثبت‌شده داشته باشد قبل از هر تغییر 409؛ کد/نخ/رزرو را **تغییر نمی‌دهد**. | `presence:124-151` |
| `paused` | `close_all` | همان بالا | `closed` | بدون آزادسازی رزرو | `presence:124-151` |
| `open` | `close_stale` | فقط `admin`/`manager`؛ `last_seen_at` قدیمی‌تر از 100 ثانیه | `closed` | قطع ارتباط با دستور close یکی نیست؛ رزروها دست‌نخورده. | `presence:153-168` |
| `paused/closed` | heartbeat دوباره | — | `closed` | عبارت SQL عمداً `paused`/`closed` را باز نمی‌کند؛ پاسخ `pause=true` است. برای ادامه باید کلاینت یک session جدید بسازد. | `presence:54-59,72`; `sessionLifecycle.js:61-76` |

**توجه به نقش «شیفت»:** در کل کد `cmd/server` هیچ جدول/route `shift` پیدا نشد؛ `close_all` فقط یک برچسب عملیاتی «بستن نشست‌ها با پایان شیفت» روی مجموعهٔ نشست‌های اپ آفلاین دارد. `offline_salon_sessions` سند شیفت کارخانه یا تسویه نیست.

### 2.3 رزرو بازهٔ کد طاقه — `offline_code_leases`

DDL: `offline_salon_schema.go:67-81`. کد: `offline_salon_lease.go:89-204`, `offline_salon_production.go:60-84,204-211`, `offline_salon_coordinator.go:154-186`.

| از | رویداد | به | توضیح |
|---|---|---|---|
| — | `POST /api/offline-salon/code-lease` (`need=ensure`/`more`) | `active` | بازهٔ جدید `start_code..end_code`؛ `next_code=start_code`؛ owner `username` و `device_id` ثبت می‌شود. اگر lease active موجود همین کاربر/دستگاه باشد، lease تکراری ساخته نمی‌شود. |
| `active` | `client_next_code` در بازه (در reuse) | `active` یا `exhausted` اگر `client_next_code>end_code` | `next_code` فقط monotonic جلو می‌رود (کلاینت می‌تواند ارسال کد جدید را تأیید کند). |
| `active` | پذیرش sync کد `roll_code`: `next_code < roll_code+1` → بالا؛ اگر `end_code < roll_code+1` → `exhausted` | `active`/`exhausted` | `roll_code+1` باعث می‌شود کدهای قبلی دیگر قابل استفاده نباشند. حالت exhausted هم برای همان بازه مجاز به sync کدهای درون بازه است (handler status را active/exhausted می‌پذیرد). |
| `exhausted` | کد تکراری یا sync کد > end | rejected | `CODE_NOT_LEASED` / `DUPLICATE_CODE`؛ lease جدید بازهٔ دیگری می‌گیرد. |
| `revoked` | هیچ handler برای تغییر به revoked در baseline پیدا نشد | خوانده می‌شود؛ sync کد آن با `CODE_LEASE_REVOKED` رد می‌شود | `offline_salon_production.go:76-77`؛ گزارش `salon_discrepancies` رکوردهای revoked را برای بررسی برمی‌گرداند. **انتقال به revoked و سیاست آن NOT_VERIFIED است.** |

`offline_code_leases` مبدأ شماره‌گذاری امن است؛ شماره‌های `revoked`/`exhausted` هرگز به بازهٔ دیگری دوباره داده نمی‌شوند (`nextSalonCode` watermarks در `offline_salon_schema.go:16-25`, `offline_salon_coordinator.go:73-90`). `client_next_code` به‌معنای پذیرش سرور برای همهٔ کدها نیست؛ هر کد به تأیید sync خودش نیاز دارد.

### 2.4 رزرو پود آفلاین — `offline_weft_reservations`

وضعیت enum ندارد. رکورد با `(device_id, machine, chelle_id, shom_chelle, hambaft, locked_kg)` ذخیره می‌شود (`offline_salon_schema.go:98-112`).

- **ایجاد/جایگزینی:** هر bootstrap موفق برای دستگاه، رزروهای قبلی همان `device_id` را پاک و بر اساس مانده و رزرو دیگران دوباره تخصیص می‌دهد (`offline_salon_weft_reservations.go:113-215`).
- **کاهش:** پس از پذیرش یک roll، به اندازهٔ `round(weight * pod_percent/100)` از رزرو همان دستگاه کم или در صورت اتمام حذف می‌شود (`offline_salon_production.go:200-203`, `offline_salon_weft_reservations.go:217-257`).
- **آزادسازی ناخواسته:** `close_all`/`close_stale`/`pause` هیچ رزروی را آزاد نمی‌کنند (آزمون `offline_salon_presence_test.go:136-166`). در UI/docs نیز صریح است.
- **آیا رزرو مصرف است؟** نه؛ در `readSalonMaterialStock` به‌عنوان ماندهٔ فیزیکی نمی‌آید؛ تنها در محاسبهٔ `available`/قفل برای پیش‌گیری از تعارض استفاده می‌شود. بنابراین در وضعیت جوجو باید «رزرو» از «مصرف‌شده» جدا نشان داده شود.

### 2.5 صف Outbox آفلاین (در SQLite مرورگر)

مسیر: `operational_cycle_go/offline_salon_web/src/domain/outboxState.js`، `src/db/outbox.js`، `src/sync/syncEngine.js`. این وضعیت فقط محلی است و پیش از receipt سرور باید ناقص/نامعلوم تلقی شود.

| از | رویداد | به | اثر/شاهد |
|---|---|---|---|
| — | ثبت آفلاین معتبر در فرم | `pending` | ردیف `outbox` و `rolls` با UUID و payload_hash ذخیره می‌شود؛ کد از lease محلی مصرف می‌شود (`db.worker.js:263-320`). |
| `pending` | `claimBatch` حداکثر 25/50 ردیف FIFO | `sending` | `outbox.js:47-73`؛ فقط مالک username lease. |
| `sending` | پاسخ 200 با نتیجهٔ `synced` برای همان UUID | `synced` | `outbox.js:92-109`؛ `rolls.status` هم synced؛ `server_id`/`synced_at`. |
| `sending` | پاسخ 200 با نتیجهٔ `rejected` | `rejected` | دلیل فارسی، کد خطا و پیام در `outbox` و `rolls`؛ ردیف برای بررسی می‌ماند، حذف نمی‌شود. |
| `sending` | نبود نتیجه برای همان UUID، خطای network/5xx/auth، یا restart | `pending` | `outbox.js:128-192`؛ same UUID و payload_hash دوباره ارسال می‌شود؛ `attempts` افزایش می‌یابد. |
| `rejected` | `resubmitRow` با ویرایش و UUID جدید | ردیف جدید `pending`؛ ردیف قدیم `superseded_by` | کد و lease قبلی نگه داشته می‌شود (`db.worker.js:340-396`؛ `outboxState.js:176-209`). |
| `rejected` | `archiveRejected` | rejected با `superseded_by='archived'` | ردیف از فهرست ردشدهٔ قابل‌بررسی پنهان می‌شود، نه از تاریخچه (`outbox.js:244-251`). |

**idempotency سمت سرور:** پاسخ تکراری برای همان `client_uuid` و همان `payload_hash` از `offline_sync_receipts` بازخوانی می‌شود؛ اگر همان UUID با hash دیگری بیاید `IDEMPOTENCY_KEY_REUSED` رد می‌شود (`offline_salon_sync.go:176-245`). در یک درخواست، UUID تکراری دوم `DUPLICATE_IN_BATCH` می‌گیرد (`offline_salon_sync.go:161-166`). سقف هر درخواست 50 رکورد است (`offline_salon_sync.go:13,103-106`).

### 2.6 receipt سرور — `offline_sync_receipts`

DDL: `offline_salon_schema.go:82-97`. برای `production_roll`:

- receipt `synced` با `server_id=roll_code`؛ receipt `rejected` با code/message. در هر دو، payload_hash ثبت می‌شود.
- rejection برگرفته از خطای قطعی کسب‌وکار در همان handler است؛ خطای گذرا (500/شبکه) نباید receipt قطعی تولید کند و کل batch abort می‌شود (`offline_salon_sync.go:73-77,121-124`).
- receiptها و سند `salon` در یک tx نوشته می‌شوند (`offline_salon_production.go:212-225`)؛ پس commit سند + receipt atomic است. برای `rejected` در `offlinePersistRejected` جدا نوشته می‌شود.

## 3. وضعیت‌های مشتق (غیرذخیره‌شده) — نباید با enum اشتباه شوند

| سند/موجودیت | وضعیت مشتق | قاعدهٔ دقیق (کد) | اثر موجودی | چگونه برگشت می‌خورد |
|---|---|---|---|---|
| `empty_beam_out` | «نزد چله‌پیچ» / «برگشته» | اگر چله‌ای با `codnavard_chelle = kod_navard`, `pich_chelle = chellepich_name`, `tarikh_chelle >= tarikh_empty_beam_out`, `id_chelle > chelle_id_at_exit` وجود داشته باشد، برگشته؛ در GET همین `status` ساخته می‌شود. | ندارد؛ سند فیزیکی نورد. | حذف چله/تغییر تاریخ می‌تواند محاسبه را برگرداند؛ `status` ذخیره نمی‌شود. |
| `chelle` | ثبت‌شده، متصل به ماشین، دارای سابقهٔ گره، قابل‌گره، دارای مصرف | `machin_chelle` به‌عنوان نتیجهٔ گره ذخیره می‌شود؛ `gereAvailableQuery` `machin_chelle=''` و نبود رکورد `gere` را می‌خواهد؛ مصرف با `readSalonMaterialStock` محاسبه می‌شود. | وزن چله مرجع تار؛ ثبت چله مقدار تار را وارد محاسبه می‌کند، نه انبار را. | حذف گره آخر می‌تواند `machin_chelle` را تغییر دهد؛ حذف چله فقط اگر ارجاع سالن/گره/تولید/ضایعات نباشد. |
| `nakh_vor`/`nakh_khor` | ثبت‌شده، قابل‌استفاده، مصرف‌شده در ابعاد aggregate، حذف‌پذیر/غیرقابل‌حذف | هیچ state ذخیره‌شده نیست؛ فقط guard محاسبه‌ای پس از delete/update. `nakh_khor` با وزن منفی نشانهٔ خروج است. | ورود/خروج وزن؛ محاسبه در `warehouseYarnBalance`. | حذف فیزیکی سند؛ حذف اگر موازنه منفی شود 409. ویرایش می‌تواند اثر را جابه‌جا کند (ریسک). |
| `nakh_salon` | تخصیص/مرجوعی مثبت/منفی؛ مانده به تفکیک هم‌بافت | `vor_khor` = `vorud`/`khoroj`؛ `w_nakh_salon` مثبت/منفی. موجودی بر اساس ماشین، چله، هم‌بافت، مالک و نخ جمع می‌شود. | +/− ارجاع پود؛ قفل آفلاین جدا. | ویرایش/حذف با `hallChangeConflict`؛ مرجوعی ردیف منفی. |
| `salon` | ثبت‌شده/در فاکتور/رزرو بارگیری/تاریخی/در پنجرهٔ آخرین چله‌ها | هیچ status ذخیره‌شده ندارد؛ `f_khor`/`loading_reservations` مصرف خروج را نشان می‌دهند؛ `productionChelleInfo` فعال یا ۲ چلهٔ اخیر را eligible تولید می‌داند. | بلافاصله از تاریخ ثبت در موازنهٔ تار/پود می‌آید؛ rebuild snapshot مصرف. | ویرایش یا حذف فیزیکی اگر ارجاع فاکتور/بارگیری نباشد. |
| `f_khor` | فاکتورشده/ردیف حذف‌شده | جدول ردیف‌های فاکتور؛ وضعیت ذخیره‌شده ندارد؛ DELETE/جایگزین؛ ارجاع `taghe_cod_f_khor` استخدام می‌شود. | خروج از نظر عملیاتی ثبت شده اما موجودی نخ/تار را تغییر نمی‌دهد. | `DELETE` فاکتور بدون چک وضعیت/ارجاع؛ جایگزینی با `old_invoice_no`؛ ردیف‌ها فیزیکی بازنویسی می‌شوند. |
| `gere` | اتصال جاری/تاریخی؛ چله دارای سابقه | هیچ status نیست؛ `machin_chelle` نتیجهٔ آخرین گره/فعال‌سازی مجدد است؛ رکورد قبلی ماشین بازمی‌گردد. | ندارد. | ویرایش/حذف رکورد؛ تاریخ همیشه روز ثبت (در ویرایش تاریخ بازنویسی می‌شود!). |
| ماشین | «چلهٔ فعال/سابقه‌دار» | جدول machines پیدا نشد؛ `activeMachineStatus` از `chelle.machin_chelle` نمی‌سازد و reads/aggregates می‌کند؛ `machine_formul` فقط فرمول دارد. | ندارد. | تغییر با گره/فرمول/تولید؛ state مستقل قابل اعتماد نیست. |

### 3.1 نکتهٔ `machine_consumption`

`machine_consumption` ذخیره می‌شود اما snapshot مشتق است: `rebuildConsumptionTx` آن را برای `(machine,shom_chelle)` بازنویسی می‌کند؛ تار/پود مصرفی، total_weight، remaining و تاریخ آخرین rebuild را دارد (`main.go:4996-5027`). `rebuildConsumptionTx` در production-create/edit/delete، waste create/edit/delete، formula save/apply/delete، offline roll sync و delete فراخوانی می‌شود؛ اما در `nakhSalon` create/edit/delete و `podCarryover` فراخوانی نمی‌شود. بنابراین این جدول یک snapshot است، نه منبع حقیقت و نباید برای تصمیم «مانده واقعی» بدون rebuild/خواندن از اسناد استفاده شود. (`consumptionMachines` از `activeMachineStatus` زنده استفاده می‌کند: `main.go:1701-1707`).

## 4. چه کسی می‌تواند تغییر دهد؟

| عملیات | route/permission واقعی | نکته |
|---|---|---|
| ورود نخ / خروج نخ | menu `nakh-vor` / `yarn-out` | `requireMenu` روی هر دو handler. |
| چله / گره / نخ سالن / تولید / فرمول / ضایعات | menu `chelle` / `gere` / `nakh-salon` / `salon` / `formulas` / `consumption` | در نشست محلی، admin از همه عبور می‌کند؛ در نشست Portal مجموعه MenuKeys تعیین‌کننده است (admin نیز اگر منو در MenuKeys نباشد، عبور نمی‌کند). |
| خروج محصول و بارگیری | menu `out-invoice` | `loadingEmployee` برای بارگیری مجدداً این menu را چک می‌کند (`main.go:3248-3270`). |
| گزارش مغایرت/تطبیق/هماهنگی مدیر | menu `salon` **و** نقش admin/manager در handler | کاربر عادی با menu salon نمی‌تواند گزارش مدیر را بخواند؛ در کد به `session.Role` چک می‌شود. |
| بستن/توقف نشست‌های آفلاین | `salon` + عضویت در نشست خود؛ `admin`/`manager` برای همه | `offline_salon_presence.go:82-88,100-103,124-185`. |
| `resetCycle` | `requireAdmin`؛ body باید دقیقاً `confirm:"پاک شود"` باشد | `main.go:561-564, 4972-4994`؛ `DELETE` مستقیم از مجموعه‌ای از جداول اصلی؛ هیچ‌یک از `f_khor`, `production_waste`, `loading_*`, `offline_code_leases`, `offline_sync_receipts` را پاک نمی‌کند. «کنترل پرخطر، نه مسیر روزمره». |
| تغییر نقش/دسترسی | admin؛ در Portal نقش توسط menu keys | `main.go:584-625,4537-4809`؛ شرح کامل‌تر در Audit Report. |

## 5. انتقال‌های غیرمجاز/محافظت‌شده (نمونه‌های اثبات‌شده)

- ثبت طاقه برای چله‌ای که نه فعال است نه در دو چلهٔ اخیر → 400 (`main.go:2688-2702`).
- تخصیص پود مثبت به چله‌ای که روی ماشین فعال نیست → 400 (`main.go:2077-2086`).
- گره زدن چله‌ای که روی ماشین دیگری فعال است → 400 (`gere_assignment.go:57-59`).
- حذف چله با هر ارجاع تولید/ضایعات/نخ سالن/گره → 409 (`main.go:1902-1915`).
- حذف طاقه در فاکتور یا رزرو بارگیری → 409 (`main.go:4850-4855`).
- پذیرش sync با UUID قبلی و payload متفاوت → rejected با `IDEMPOTENCY_KEY_REUSED` (`offline_salon_sync.go:225-244`).
- خروج استفاده از کد lease کاربر دیگر یا دستگاه دیگر → rejected (`offline_salon_production.go:60-84`).
- `close_all` هنگام صف حل‌نشده/ردشدهٔ ثبت‌شده → 409 (`offline_salon_presence.go:124-139`).

«مجاز نبودن» در این فهرست فقط یعنی در همان handler رد می‌شود؛ این یک ممیزی نفوذ یا اثبات نبود bypassهای دیگر نیست. هر rule جوجو باید همین شاهدها و محدودیت‌ها را حمل کند.

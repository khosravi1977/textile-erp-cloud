# نقشه روابط داده عملیاتی — Textile ERP v4.1

**Commit مبنای Schema:** `51cf88e6d93a66930abc124033304fc311d970a0`  
**محدوده:** Schema و queryهای Operational در `operational_cycle_go/cmd/server/main.go` و فایل‌های همراه.

## 1. تفکیک نوع رابطه

این سند بین سه سطح تمایز قائل است:

1. **Declared column:** ستون/شناسه در جدول دیده می‌شود.
2. **Application-level relation:** queryها یا handlerها با این ستون‌ها ارتباط برقرار می‌کنند.
3. **Database-enforced FK:** فقط وقتی constraint واقعی در DDL/migration وجود داشته باشد می‌توان آن را FK اعلام کرد.

وجود ستون‌هایی مانند `chelle_id_salon` یا join در کد به‌تنهایی اثبات وجود FK نیست. در جداول عملیاتی زیادی، ارتباط‌ها از طریق query و کنترل برنامه اجرا می‌شوند.

## 2. روابط چله و تولید

| مبدأ | ستون شناسه | مقصد | ستون مقصد | نوع رابطه مشاهده‌شده |
|---|---|---|---|---|
| `gere` | `chelle_id_gere` | `chelle` | `id_chelle` | شناسه عددی؛ fallback legacy بر اساس `shom_chelle_gere` |
| `nakh_salon` | `chelle_id_nakh_salon` | `chelle` | `id_chelle` | شناسه عددی؛ fallback بر اساس شماره چله و ماشین |
| `salon` | `chelle_id_salon` | `chelle` | `id_chelle` | شناسه عددی؛ fallback legacy بر اساس شماره چله/ماشین/گره |
| `production_waste` | `chelle_id_waste` | `chelle` | `id_chelle` | شناسه عددی؛ fallback بر اساس شماره چله و ماشین |
| `chelle_formul` | `chelle_id` | `chelle` | `id_chelle` | شناسه عددی؛ unique همراه کالا و هم‌بافت‌ها |
| `empty_beam_out` | `chelle_id_at_exit` | `chelle` | `id_chelle` | شناسه عددی در مرحله خروج/چرخه نورد |

در `migrate()` ستون‌های شناسه‌ای برای بعضی جداول با `ensureColumn` اضافه می‌شوند. داده‌های قدیمی با `UPDATE ... SELECT MAX(id_chelle)` و شروط شماره چله/ماشین به این شناسه‌ها وصل می‌شوند. اگر چند چله legacy با شماره/ماشین تکراری وجود داشته باشند، انتخاب `MAX(id_chelle)` ممکن است ابهام داشته باشد؛ باید با داده واقعی و uniqueness policy بررسی شود.

## 3. روابط طاقه، فاکتور خروج و بارگیری

| مبدأ | کلید | مقصد | کلید | نوع |
|---|---|---|---|---|
| `f_khor` | `taghe_cod_f_khor` (TEXT) | `salon` | `id_salon` | Application join با تبدیل CAST به عدد/متن |
| `loading_session_items` | `taghe_code` (TEXT) | `salon` | `id_salon` | Application join با CAST متنی |
| `loading_reservations` | `taghe_code` (TEXT) | `salon` | `id_salon` | رزرو براساس کد متنی؛ check قبل از حذف |
| `loading_session_items` | `session_id` | `loading_sessions` | `id` | logical relation؛ unique(session_id, taghe_code) |

در PR #144 چک‌های حذف طاقه برای مقایسه کدهای عددی با/بدون صفر پیشرو نیز اضافه شده‌اند. این محافظت، نیاز به canonical roll-code policy و FK واقعی/مهاجرت سازگار را از بین نمی‌برد.

## 4. روابط موجودی نخ

### `nakh_vor` — ورودی انبار
- `moshname_nakh_vor`: مالک
- `hambaft_nakh_vor`: هم‌بافت
- `nakh_name_nakh_vor`: نوع نخ
- `w_vor_nakh_vor`: وزن

### `nakh_khor` — خروج از انبار
- `moshname_nakh_khor`: گیرنده/چله‌پیچ مقصد در ساختار اولیه
- `owner_mosh_nakh_khor`: مالک نخ، افزوده‌شده با migration
- `destination_type_nakh_khor`: نوع مقصد، افزوده‌شده با migration؛ default قدیمی `warper`
- `hambaft_nakh_khor`, `nakh_name_nakh_khor`, `w_vor_nakh_khor`: هویت و وزن

### `nakh_salon` — ورود/خروج نخ سالن
- `shom_machin_nakh_salon`: ماشین
- `ham_nakh_salon`: هم‌بافت
- `nakh_name_nakh_salon`: نوع نخ، افزوده‌شده با migration
- `mosh_name_nakh_salon`: مالک
- `chelle_id_nakh_salon`: چله مرتبط، افزوده‌شده با migration
- `vor_khor_nakh_salon`: جهت حرکت
- `w_nakh_salon`: وزن با علامت جهت حرکت

Balance queryهای سورس، کلید ترکیبی Owner + Hambaft + Yarn را استفاده می‌کنند؛ در سطح ماشین، Machine + Chelle ID نیز به آن افزوده می‌شود. در ساختار این سه جدول، Lot/Batch ID مستقل مشاهده نشده است؛ granular lot traceability به‌عنوان شکاف بررسی ثبت می‌شود، نه فرضیه قطعی درباره تمام زیرسیستم‌ها.

## 5. محاسبات مصرف

- `machine_formul`: نسبت تار/پود پیش‌فرض ماشین.
- `chelle_formul`: نسبت/فرمول متصل به `chelle_id`، کالا و هم‌بافت‌ها.
- `salon`: نسبت‌های `tar_percent_salon` و `pod_percent_salon` را برای حفظ سابقه تولید نگهداری می‌کند.
- `machine_consumption`: خلاصه محاسباتی براساس ماشین و شماره چله (tar_used، pod_used، total_weight، remaining_weight).
- `production_waste`: وزن ضایعات و نوع آن را برای ماشین/چله نگهداری می‌کند؛ بازسازی مصرف بعد از حذف/ویرایش باید تراکنشی بماند.

## 6. Migration/legacy observations

- ستون‌های `chelle_id_gere`، `chelle_id_nakh_salon`، `chelle_id_salon` و `chelle_id_waste` به‌صورت تدریجی اضافه شده‌اند.
- برخی joinها هنوز به fallbackهای متنی نیاز دارند.
- `normalizeMachineNumbers` مقدارهای ماشینی مانند `7.0` را canonical می‌کند و در `machine_number_normalization_audit` ثبت می‌کند.
- در startup بعضی relationها با `MAX(id_chelle)` backfill می‌شوند؛ این رفتار باید با رکوردهای واقعی duplicate و اختلاف ماشین آزمایش شود.
- عملیات startup/migration روی DB اجرا می‌شود؛ نباید روی Production برای ممیزی دستی trigger شود.

## 7. شکاف‌های دیتامدل برای بررسی بعدی

1. آیا برای هر دریافت نخ Lot/Batch/Package identifier لازم است؟
2. کد طاقه TEXT و `id_salon` عددی است؛ آیا canonical identifier مشترک و constraint واقعی مناسب وجود دارد؟
3. شماره چله به‌تنهایی در بعضی مسیرهای legacy استفاده می‌شود؛ چه uniqueness scope باید اعمال شود: global، per warper یا per machine؟
4. Machine number در برخی queryها به شکل متن canonical و در برخی به شکل numeric CAST مقایسه می‌شود؛ policy یکتا و ایمن لازم است.
5. Owner و destination در `nakh_khor` مفاهیم جدا هستند؛ تمام legacy rows باید تطبیق داده شوند.
6. واحد و تلرانس وزن، متر و ضایعات باید از قرارداد فرایند/محصول تأیید شوند.

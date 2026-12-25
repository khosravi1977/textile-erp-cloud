# فاز ۳ — تکمیل مربی زنده به هفت سطح (خواندنی)

> **شاخه:** `feat/jojo-complete-coach` از `origin/main = 824ec8af6cfb5251d71e51f73a002777ff1d65e2`
> **گراف:** `0.3.0` (۶۵۰ گره / ۱٬۱۷۳ یال)؛ **وضعیت:** کد + UI + تست؛ **خط سرخ:** فقط‌خواندنی، بدون BLOCK/نوشتن/migration/LLM.

## 1. افزوده‌های این فاز

### ۱.۱ سه ارزیاب زندهٔ جدید

| surface | ارزیاب | workflow | گام‌های گراف | قاعده‌های فعال |
|---|---|---|---|---|
| `waste` (صفحهٔ `consumption`) | `evaluator:coach-waste` | `W-E02` | ۴ | `E-002`, `E-011`, `D-004`, `G-002`, `PILOT-EDIT-001` |
| `formulas` | `evaluator:coach-formula` | `W-E03` | ۴ | `E-002`, `E-003`, `E-008`, `G-002` |
| `out-invoice` | `evaluator:coach-outbound` | `W-I01` | ۵ | `E-002`, `G-002`, `I-001..I-004`, `PILOT-EDIT-001` |

- **ضایعات:** اطلاعات کامل، سازگاری ماشین/چله، ماندهٔ تار/پود/ضایعات ترکیبی با محاسبهٔ درون‌حافظه‌ای هم‌معنی `readSalonMaterialStock`، و تعارض رزرو آفلاین؛ ویرایش `UNKNOWN`.
- **فرمول:** ماشین و درصدهای معتبر، جمع ۱۰۰ با epsilon کد، دامنهٔ معتبر `none/matching/all/chelle:N`؛ اگر دامنه روی سوابق اعمال شود `WARN E-008` با شمارش فقط‌خواندنی چله‌ها/طاقه‌ها/رزرو آفلاین. ویرایش فرمول نیز پشتیبانی می‌شود (قاعدهٔ درصد/scope، بدون `PILOT-EDIT-001`).
- **فاکتور خروج:** فیلدهای اصلی، یافت‌شدن همهٔ طاقه‌ها، هم‌کالایی، قبلاً در `f_khor` یا رزرو بارگیری نبودن، و اعتبار/تطابق جلسهٔ بارگیری؛ ویرایش `UNKNOWN`. فقط پیش‌نویس فاکتور جدید؛ بارگیری/اسکن زنده نیست.
- در همهٔ سه ارزیاب هیچ `INSERT/UPDATE/DELETE` وجود ندارد؛ بررسی‌ها SELECT/read-only هستند، DB error → `G-002 UNKNOWN`، خطای کسب‌وکار → `GUIDE` یا `WARN`، و `ALLOW` فقط بعد از عبور کامل از فاحش‌ترین بررسی‌ها.

### ۱.۲ UI و API

- `POST /api/operational-supervisor/evaluate` حالا هفت surface را از گراف می‌پذیرد: چهار قبلی + `waste`, `formulas`, `out-invoice`. سطح `waste` به منوی `consumption` نگاشت شده است.
- `JoJoPilot` هفت عنوان/گام زنده را می‌شناسد؛ `CrudPage` پیش‌نویس فرمول را، `ConsumptionPro` پیش‌نویس ضایعات و `OutInvoicePro` پیش‌نویس فاکتور را با helperهای `jojoBridge.js` می‌فرستند.
- `App.jsx` دقیقاً روی سقف firewall (۴٬۶۲۳ خط) نگه داشته شد؛ BOM/CRLF حفظ شد و firewall محلی PASS است.
- راهنمای صفحهٔ فرمول/ضایعات/فاکتور خروج توضیح کوتاه مربی زنده گرفت.

### ۱.۳ گراف `0.3.0`

- ۸ ارزیاب: ۷ ارزیاب زنده + `evaluator:page-guide`.
- ۳۱ گام: سالن ۵، چله ۴، گره ۴، نخ سالن ۵، ضایعات ۴، فرمول ۴، فاکتور خروج ۵.
- ۲۵ شناسهٔ قاعدهٔ فعال، ۴۴ یال `active_in_pilot` و ۳۹ کد دلیل.
- `evaluator:coach-waste` با `page_id = page:consumption` گره خورده تا `explain_path` به صفحهٔ واقعی منو اشاره کند.

## 2. مرزهای باقی‌مانده

- ۱۴ تب دیگر (از جمله ورود نخ، خروج نخ، ورود نورد خالی، اطلاعات اولیه، هزینه‌ها، گزارش‌ها، آفلاین/Outbox و پشتیبان) ارزیاب زنده ندارند؛ راهنمای ثابت یا `UNKNOWN`.
- ویرایش/حذف در چله/گره/نخ سالن/سالن/ضایعات/فاکتور خروج پشتیبانی نمی‌شود و صریحاً `UNKNOWN` است؛ فقط فرمول ویرایش را ارزیابی می‌کند.
- حافظهٔ پایدار/outcome، مربی‌گری فعال after_save، پرس‌وجوی فارسی/LLM و Controller/BLOCK پیاده‌سازی نشده‌اند.
- این endpoint نوشتن انجام نمی‌دهد؛ `ALLOW` مجوز ثبت نیست. Gate واقعی همان handlerها هستند.

## 3. تست و اعتبارسنجی

- کل `go test ./... -count=1` و `go vet ./...` در `operational_cycle_go`: PASS. تست‌های جدید شامل ضایعات، فرمول، فاکتور خروج، wiring سه surface و دسترسی `waste`→`consumption` هستند.
- `npm run build` عملیاتی: PASS (۵۱۷ ماژول).
- Graph validator: PASS روی ۶۵۰ گره، ۱٬۱۷۳ یال، ۱۱۲ فایل/۳۵٬۲۷۴ خط manifest.
- JSON Schema، بررسی جدول‌های Markdown/لینک‌ها و `bash fw.sh verify`: PASS.
- CI نهایی GitHub (quality/guards/offline-salon-web/commit-lint)، publish-images و deploy-vps: باید پس از بازبینی همین PR تأیید شود.

## 4. همکاری ایجنت‌های متخصص

این گسترش با چهار ایجنت موازی از طریق workflow انجام شد:

1. **بک‌اند ضایعات** — `supervisor_waste_coach.go` + تست‌ها؛ شبیه‌سازی فقط‌خواندنی موازنه و رزرو.
2. **بک‌اند فرمول** — `supervisor_formula_coach.go` + تست‌ها؛ درصد/scope/پیامد.
3. **بک‌اند فاکتور خروج** — `supervisor_outbound_coach.go` + تست‌ها؛ یافته‌های طاقه/کالا/فاکتور/جلسه.
4. **فرانت‌اند** — `App.jsx`, `JoJoPilot.jsx`, `jojoBridge.js`؛ اتصال سه سطح به UI و حفظ سقف فایل.

Lead integration سپس switch مرکزی، گراف/مستندات/manifest را به‌روزرسانی و تست کامل/CI/deploy را اجرا کرد.

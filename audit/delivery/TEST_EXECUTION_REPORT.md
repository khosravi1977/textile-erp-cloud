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

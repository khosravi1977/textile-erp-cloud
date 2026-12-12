# محدودیت‌ها و Gateهای مسدود — Textile ERP v4.1

## دسترسی‌ها

| مورد | وضعیت | دلیل |
|---|---|---|
| GitHub source/tree/branches/PR/Actions | CONFIRMED ACCESS | از GitHub connector قابل خواندن است. |
| GitHub file writes روی شاخه feature | CONFIRMED ACCESS | تغییرات PR #144 از طریق branch مستقل ثبت شده‌اند. |
| Local clone / working tree | UNVERIFIED | clone محلی در این نشست در دسترس نیست؛ working tree ادعا نمی‌شود. |
| Production PostgreSQL | BLOCKED | اتصال read-only احراز‌شده در دسترس نیست. |
| Production role attributes | UNVERIFIED | نقش زنده DB قابل query نبود. |
| Production VPS / containers | BLOCKED | SSH/runtime access احراز نشده است. |
| Production backup | BLOCKED | فایل backup معتبر به این نشست ارائه/قابل خواندن نشده است. |
| Restore to staging | BLOCKED | محیط Stage مستقل در دسترس نیست. |
| Authenticated production browser/E2E | BLOCKED | session احراز‌شده Production در دسترس نیست. |

## محدودیت‌های شواهد

- سورس و pipeline نشان می‌دهند چه چیزی پیاده‌سازی شده یا چه تستی تعریف شده؛ این شواهد جای مشاهده داده واقعی مشتری را نمی‌گیرند.
- موفقیت deploy workflow در Dec 8، فقط موفقیت آن run و commit را اثبات می‌کند.
- تست SQLite به‌تنهایی رفتار PostgreSQL/lock/concurrency را ثابت نمی‌کند.
- موفقیت CI برای commit قبلی را به HEAD جدید تعمیم ندهید.
- هیچ دستکاری داده واقعی، export مشتری، query عملیاتی Production یا write روی Production انجام نشده است.

## محدودیت‌های فرایند نساجی

- واحد و دقت فیلدهای داده باید برای هر جریان از schema/API/مستندات مالک فرایند استخراج شود.
- Ne/Nm/Denier، وزن/طول، تعداد بوبین و Lot فقط با ضرایب/تعاریف تأییدشده قابل تبدیل یا تجمیع هستند.
- owner fallback در داده‌های legacy باید با نمونه‌های واقعی و سیاست کسب‌وکار تأیید شود.
- هیچ مقدار منفی/مثبت یا برگشتی به‌تنهایی بدون ردیابی سند مبدأ و مقصد به‌عنوان خطای قطعی حسابداری تلقی نشود.

## محدودیت بازبین مستقل

- نقش‌های متعدد در ممیزی به‌صورت Workstreamهای تخصصی داخل همین جریان اجرا شده‌اند.
- وجود 20 عنوان Agent به معنی 20 عامل مستقل واقعی نیست.
- Reviewer A/B مستقل هنوز به‌صورت مستقل انسانی/سامانه‌ای ثبت نشده‌اند؛ وضعیت بازبینی مستقل PENDING است.

## نقص تأییدشده در Compose و محدودیت runtime role

- در `deploy/docker-compose.vps.yml`، نقش `DB_USER` هم برای `POSTGRES_USER` و هم برای Financial/Operational API runtime استفاده شده است.
- Docker Compose فایل `deploy/postgres-init/01-create-app-role.sh` را به `/docker-entrypoint-initdb.d` متصل نمی‌کند و `DB_APP_USER` / `DB_APP_PASSWORD` را به کانتینرها تحویل نمی‌دهد.
- بنابراین Compose ثبت‌شده API runtime را با نقش bootstrap superuser اجرا می‌کند و PostgreSQL RLS برای آن نقش enforce نمی‌شود. این نتیجه از source/config می‌آید؛ current runtime روی VPS هنوز query نشده و نباید درباره role زنده حکم قطعی داد.
- هر دو API migration را هنگام startup اجرا می‌کنند؛ تغییر یک‌طرفه به runtime user کم‌دسترسی ممکن است migration را از کار بیندازد. جداسازی owner/migration/runtime نیازمند طراحی و تست Stage است.
- RLS migration 012 `ENABLE` دارد، اما `FORCE ROW LEVEL SECURITY` را اعمال نمی‌کند.

## Gateهای لازم پیش از Release

1. دریافت نتیجه نهایی CI و Firewall برای آخرین HEAD.
2. بازبینی مستقل diff و تست‌ها.
3. PostgreSQL concurrency، tenant-switch، RLS و search_path failure tests.
4. backup واقعی، restore در Stage و اندازه‌گیری زمان بازیابی.
5. migration/role rollout با least privilege، rollback و compatibility نسخه قبلی.
6. Production E2E و reconciliation فقط با مجوز و داده‌های نام‌گذاری‌شده تست و کنترل مستقل.
7. تأیید صریح مالک برای merge/release/production.

تا زمان رفع موارد بالا، وضعیت Release Readiness برابر **BLOCKED / NOT READY** است.

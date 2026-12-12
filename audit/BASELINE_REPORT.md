# گزارش خط مبنا — Textile ERP v4.1

## مشخصات

- Repository: `khosravi1977/textile-erp-cloud`
- Base branch: `main`
- Base commit: `51cf88e6d93a66930abc124033304fc311d970a0`
- Commit date: 2026-12-08 (طبق GitHub metadata)
- Audit date: 2026-12-12
- Scope: source-level review، GitHub Actions، deployment manifests و تست‌های قابل مشاهده.
- Production DB inspection: **NOT AVAILABLE**
- Local working tree state: **UNVERIFIED**

## ساختار مخزن

Git tree از GitHub API بدون truncation خوانده شد:
- 442 فایل (blob)
- 92 پوشه
- 192 فایل Go
- 37 فایل SQL
- سه ماژول اصلی Go: `financial`، `operational_cycle_go`، `portal_server`
- React/Vite frontend برای بخش مالی و عملیاتی
- PostgreSQL 16 و Redis 7 در Docker Compose VPS
- SQLite در بخش عملیاتی برای پشتیبانی داده قدیمی/انتقال

## محیط و ابزار

| موضوع | مشاهده | وضعیت |
|---|---|---|
| Repository read access | GitHub connector توانست tree، branch، file و Actions را بخواند. | CONFIRMED |
| Branch main | SHA مبنا ثبت شد. | CONFIRMED |
| Branch protection | API حفاظت شاخه با 403 پاسخ داد؛ Branch snapshot مقدار protected=false داشت. | PARTIAL / UNVERIFIED |
| Local working tree | در این نشست clone محلی وجود ندارد. | UNVERIFIED |
| Production DB credentials/connectivity | موجود/احراز نشد. | BLOCKED |
| VPS SSH/runtime access | موجود/احراز نشد. | BLOCKED |
| Production backup/restore | فایل/فرایند قابل آزمون در این نشست در دسترس نبود. | BLOCKED |
| Isolated restore staging | در دسترس نبود. | BLOCKED |

## Deployment topology observed in source

فایل `deploy/docker-compose.vps.yml` موارد زیر را تعریف می‌کند:
- PostgreSQL، Redis
- Financial API/Web
- Operational API
- Portal
- optional Prometheus/Grafana profiles

پورت‌های bind شده عمدتاً روی loopback تعریف شده‌اند. Compose سرویس‌های مالی و عملیاتی را به PostgreSQL متصل می‌کند. متغیر `DB_USER` برای نقش اولیه PostgreSQL و اتصال APIها استفاده شده است؛ این موضوع در گزارش Tenant Isolation به‌عنوان ریسک بررسی می‌شود.

## CI / workflow evidence

برای commit مبنا، GitHub Actions شامل workflowهای CI، Firewall، publish-images و deploy-vps مشاهده شد.
- CI baseline برای build/testهای تعریف‌شده سابقه اجرا دارد.
- Firewall baseline guardهای کد را اجرا می‌کند.
- deploy-vps برای همان commit با نتیجه success ثبت شده بود؛ این شاهد فقط وضعیت Pipeline همان زمان است، نه مشاهده مستقیم همه سرویس‌ها/tenantهای فعلی.
- CI در PR #144 باید جداگانه برای HEAD فعلی خوانده شود؛ نتیجه commit قدیمی قابل تعمیم به head جدید نیست.

## معماری و مرزهای ماژول

### Operational

- Backend: Go، فایل‌های `operational_cycle_go/cmd/server`
- Frontend: `operational_cycle_go/web/src/App.jsx`
- PostgreSQL multi-tenant با registry در `public.operational_tenants` و Schema مجزا برای tenantها
- SQLite برای تست و import/migration قدیمی
- مسیرهای عملیاتی مهم:
  - `nakh_vor`: ورود نخ به انبار
  - `nakh_khor`: خروج نخ، از جمله ارسال به چله‌پیچ
  - `chelle`: ثبت چله برگشتی از چله‌پیچ
  - `gere`: تخصیص چله به ماشین
  - `nakh_salon`: ورود/خروج نخ به سالن ماشین
  - `salon`: تولید و ثبت طاقه
  - `production_waste`: ضایعات
  - `f_khor`: فاکتور خروج پارچه
  - `empty_beam_out`: خروج نورد خالی و چرخه بازگشت

### Financial

- Backend: Go، سه لایه domain/application/presentation و persistence PostgreSQL
- Frontend: React/Vite
- Tenant scope مالی با `company_id`، request context و RLS policies پیاده شده است.
- نقش Runtime دیتابیس و نحوه فعال‌سازی مؤثر RLS نیازمند رفع ابهام و تست با همان نقش واقعی است.

### Portal

- سرویس Go برای ورود/احراز هویت مرکزی و reverse proxy
- bridgeهای Portal → Financial/Operational API و provision/deprovision مشتریان باید در فاز Tenant Isolation کامل trace شوند.

## تست‌های مبنا و تفسیر صحیح

- فقط نتیجه Actions با run ID، commit SHA و conclusion مشخص قابل اعلام PASS است.
- تست‌های SQLite برای رفتارهای واحد/acceptance، جایگزین Postgres integration نیستند.
- تست‌های CI برای محیط اجرای pipeline است؛ Production E2E یا تطبیق دفاتر مشتری را ثابت نمی‌کند.
- در این Snapshot هیچ تست زنده Production اجرا نشده است.

## محدودیت پوشش در این گزارش

Coverage درصدی اعلام نمی‌شود؛ مخرج/صورت رسمی جریان‌ها و APIهای بررسی‌شده طبق PART 1.3 پرامپت v4.1 هنوز کامل استخراج نشده‌اند. در این مرحله:
- Repository and module inventory: MEASURED
- Production runtime/DB/restore: BLOCKED
- Complete DB/API relation coverage: NOT_VERIFIED
- Complete business-process F01–F11 coverage: IN_PROGRESS

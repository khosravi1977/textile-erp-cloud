# فهرست سامانه — بررسی منبع v4.1

**مبنا:** `51cf88e6d93a66930abc124033304fc311d970a0`  
**بازبینی اصلاحات:** شاخه `fix/operational-stock-and-delete-safety`

## 1. ساختار ریشه مخزن

Tree کامل مخزن از GitHub API خوانده شد (بدون truncation): 442 فایل و 92 دایرکتوری.

| مسیر | مسئولیت مشاهده‌شده | وضعیت بررسی |
|---|---|---|
| `financial/` | سامانه مالی، API، دامنه، persistence، migrations و frontend | ساختار و تعدادی جریان مالی بازبینی شده؛ پوشش کامل نیست. |
| `operational_cycle_go/` | عملیات نساجی، API و frontend عملیاتی | مسیرهای اصلی گردش نخ/چله/ماشین/طاقه بازبینی شده؛ پوشش کامل نیست. |
| `portal_server/` | ورود/Portal، reverse proxy و اتصال سرویس‌ها | ساختار و تست‌های Firewall/Portal بررسی شده؛ تمام edge caseها نه. |
| `.github/workflows/` | CI، Firewall، publish و deployment workflowها | فایل‌ها و چند run واقعی بررسی شده‌اند. |
| `deploy/` | VPS Compose، Nginx، اسکریپت‌های deployment و Postgres init | پیکربندی‌های اصلی خوانده شده؛ runtime Production تأیید نشده است. |
| `contracts/` | قراردادهای طلایی UI/route/ساختار | Guardها آن‌ها را در CI بررسی می‌کنند. |
| `scripts/fw/` | Guardهای مکانیکی و meta-guard | اجرای Firewall در HEAD اخیر موفق ثبت شده است. |
| `audit/` | اسناد ممیزی و handoff | اسناد موجود و اسناد جدید این شاخه. |

## 2. فناوری‌های احراز‌شده

### Backend
- سه ماژول مستقل Go: Financial API، Operational API و Portal server.
- Operational DB package از PostgreSQL driver و SQLite driver پشتیبانی می‌کند.
- Financial persistence از PostgreSQL driver استفاده می‌کند.
- ساخت Operational container در `operational_cycle_go/Dockerfile` از imageهای build Go و Node بهره می‌برد.

### Frontend
- Frontend عملیاتی در `operational_cycle_go/web` و نقطه اصلی UI در `src/App.jsx`.
- Frontend مالی در `financial/web`.
- هر دو frontend در workflowهای CI build می‌شوند.

### Infrastructure
- PostgreSQL 16 در VPS Compose.
- Redis 7.
- Portal، API مالی و API عملیاتی به‌صورت سرویس‌های مجزا.
- Prometheus/Grafana در profile اختیاری monitoring.
- پورت‌های سرویس‌ها در compose روی loopback bind شده‌اند؛ نشر عمومی از مسیر Portal/Nginx انجام می‌شود.

## 3. ماژول عملیاتی — قابلیت‌ها و endpointها

Routes اصلی در `operational_cycle_go/cmd/server/main.go`:

| گروه | API | مفهوم عملیاتی |
|---|---|---|
| احراز هویت | `/api/login`, `/api/logout`, `/api/session` | نشست و نقش کاربر |
| اطلاعات پایه | `/api/basic/`, `/api/lookups` | مشتری/مالک، نخ، کالا، چله‌پیچ، نورد، اپراتور و ... |
| ورود نخ | `/api/nakh-vor` | دریافت نخ به انبار |
| چله | `/api/chelle` | چله برگشتی از چله‌پیچ |
| گره/تخصیص ماشین | `/api/gere` | ثبت انتساب چله به ماشین |
| ورود نخ سالن | `/api/nakh-salon` | تخصیص/مرجوعی نخ به ماشین |
| خروج نخ | `/api/nakh-khor` | خروج از انبار به چله‌پیچ یا مقصد دیگر |
| خروج/بازگشت نورد خالی | `/api/empty-beam-out` | چرخه گردش نورد |
| تولید طاقه | `/api/salon` | ثبت متراژ/وزن تولید |
| فاکتور خروج | `/api/out-invoice` | صدور/حذف فاکتور خروج پارچه |
| بارگیری | `/api/loading/` | session، reservation و تأیید بارگیری |
| مصرف/ضایعات | `/api/consumption/machines`, `/api/production-waste` | مصرف محاسباتی و ضایعات |
| فرمول تولید | `/api/formulas`, `/api/salon/formula` | نسبت تار/پود |
| گزارش | `/api/management-report`, `/api/management-lineage` | گزارش مدیریتی و ردیابی |
| مدیریت DB | `/api/database/` | summary/backup/restore/import/export |
| reset | `/api/reset-cycle` | endpoint احراز هویت می‌خواهد؛ برای admin با HTTP 410 غیرفعال است، زیرا reset قبلی فقط بخشی از dependency graph را حذف می‌کرد. UI فقط پیام توضیحی نشان می‌دهد. |

فهرست routeها کامل‌تر از این جدول در `main.go → routes` قابل مشاهده است؛ این جدول گروه‌بندی عملیاتی است، نه شمارش نهایی API coverage.

### تفکیک فایل‌های handler پس از اصلاحات PR #144

- `operational_cycle_go/cmd/server/main.go`: راه‌اندازی، route registration و handlerهای عمومی/مالی عملیاتی.
- `operational_cycle_go/cmd/server/gere_handlers.go`: ایجاد/ویرایش و حذف تخصیص گره و اتصال چله به ماشین؛ mutation با قفل مشترک مواد.
- `operational_cycle_go/cmd/server/stock_mutation_handlers.go`: ورود/خروج نخ، تخصیص نخ به سالن، حذف طاقه و کنترل فاکتور/بارگیری/رزرو قبل از حذف.
- `operational_cycle_go/cmd/server/postgres_tenant_integration_test.go`: تست‌های PostgreSQL چندنمونه‌ای برای رقابت موجودی، تخصیص چله/ماشین، حذف طاقه/فاکتور و fault injection مربوط به search_path.

## 4. جداول کلیدی Operational

- موجودی/حرکت نخ: `nakh_vor`, `nakh_khor`, `nakh_salon`
- چله/چله‌پیچ: `chelle`, `chellepich`, `empty_beam_out`
- تخصیص ماشین: `gere`, `machine_formul`, `chelle_formul`
- تولید: `salon`, `machine_consumption`, `production_waste`
- خروج/بارگیری: `f_khor`, `loading_sessions`, `loading_session_items`, `loading_reservations`
- اطلاعات پایه: `mosh_name`, `nakh_name`, `kala_name`, `kod_navard`, `gerezan`, `hazine`, `operator_name`, `weaver_name` و موارد مشابه.

## 5. ماژول مالی — دامنه‌های اصلی مشاهده‌شده

طبق `audit/AUDIT_PLAN.md` و ساختار سورس، حوزه‌های مهم:
- inventory lots / inventory transactions
- purchase/sales و settlement
- bank & cash movements
- receivable/payable checks
- journal vouchers و journal lines
- accounts، parties، branches، warehouses و production orders
- tax invoices، reporting، credit scoring و financial health
- Telegram/HesabYar integrations و portal bridge

فهرست 20 ماژول گزارش‌شده در `audit/AUDIT_PLAN.md` قرار دارد؛ این سند جایگزین ممیزی کامل financial API و repositoryها نیست.

## 6. تست‌ها و Guardها

- Workflow اصلی CI: Go tests، PostgreSQL integration/migration tests، UI regression/build، Telegram، Compose و Kustomize.
- Firewall: self-test برای Guardها، Guardهای اصلی و Portal authentication smoke.
- `AGENTS.md` و `docs/FIREWALL.md` قراردادهای تغییر و شواهد را توضیح می‌دهند.
- در PR #144 فایل‌های Operational تغییر کرده‌اند؛ نتیجه هر HEAD باید جداگانه بررسی شود.

## 7. خلأهای Inventory

- تعداد دقیق route × handler × role combinations هنوز استخراج نشده است.
- همه queryها/repositoryهای financial و tenant boundaries کامل trace نشده‌اند.
- Data dictionary کامل و واحدهای تمام ستون‌ها استخراج نشده‌اند.
- هیچ runtime inventory از DB Production در دسترس نبوده است.

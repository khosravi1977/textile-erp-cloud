# نمای ۳۶۰ درجهٔ بخش مالی ERP نساجی

> **Baseline:** `khosravi1977/textile-erp-cloud`، `main` در commit `824ec8af6cfb5251d71e51f73a002777ff1d65e2`.
> **منبع:** ممیزی شش‌ایجنتی مستقل (UI، API/دسترسی، هستهٔ حسابداری، گردش‌های مالی، مرز/ایزوله‌سازی، تست/ریسک) + بازخوانی مستقیم source. هیچ تست/DB/درخواست Production در ممیزی اجرا نشد؛ PASSهای CI فقط از شواهد workflow ثبت‌شده نقل شده‌اند.
> **قرارداد:** این سند نقشهٔ دانش است. همهٔ جریان‌های کسب‌وکار همچنان `REVIEW_REQUIRED` هستند و این ممیزی مجوز تغییر، تصویب حسابداری یا BLOCK نیست.

این سند و [FINANCE-KNOWLEDGE-GRAPH.json](FINANCE-KNOWLEDGE-GRAPH.json) مکمل هم‌اند: اینجا روایت ۳۶۰ درجه و ریسک‌ها؛ در گراف، ۲۸۶ گره و ۶۷۲ یال قابل پرس‌وجو با شاهد فایل/خط.

## 1. کارت یک‌صفحه‌ای

| شاخص | مقدار |
|---|---:|
| تب‌های مالی visible در سایدبار | ۲۱ (flat) |
| زیرتب‌های «داده‌های عملیاتی» | ۹ |
| الگوهای route در router.go | ۸۱ |
| جدول‌های migration | ۵۲ |
| جدول‌های مرزی عملیاتی/پلتفرم در گراف | ۴ |
| گردش‌های مدل‌شده | ۲۸ |
| قواعد/کنترل/شکاف‌های طراحی | ۴۵ |
| وضعیت‌ها | ۱۰ |
| ریسک‌ها | ۲۳ |
| شکاف‌های نامعلوم | ۱۰ |
| فایل‌های تولیدی manifest | ۱۷۲ |
| خطوط متن manifest | ۳۰٬۲۵۲ |
| گره / یال گراف | ۲۸۶ / ۶۷۲ |

**مانیفست پوشش:** [SOURCE-REVIEW-MANIFEST.csv](SOURCE-REVIEW-MANIFEST.csv) — شامل Go سرور، React وب، اسکریپت effective build، migrations و فایل‌های build.

## 2. تصحیح مهم: «مالی» دو منبع متفاوت دارد

بخش مالی فقط یک صفحه یا یک دفتر کل نیست. سه لایهٔ اثرگذار وجود دارد:

1. **دفتر مالی (workspace):** `financial_workspace_states` که در SPA با `/api/workspace` خوانده و با revision ذخیره می‌شود؛ اکثر اسناد UI (هزینه، فاکتور ورود/خروج، چک‌ها، حساب‌ها، برنامه پرداخت و...) در همین state هستند و با `deriveWorkspaceLedger` به دفاتر/ روزنامه مشتق می‌شوند.
2. **هستهٔ مالی تایپ‌دار (HesabYar/financecore):** `bank_transactions`، `journal_vouchers`، `journal_voucher_lines`، `ar_ap_balances`، `transaction_allocations` و... با endpointهای `/api/v1/financial/*` و مسیر موبایل/backfill.
3. **مرز عملیاتی/پلتفرم:** `h_rozmare` (هزینهٔ عملیاتی)، `financial_mismatch_reports` (مغایرت) و `operational_tenants` (نگاشت شرکت به schema عملیاتی)؛ برای مشاهدهٔ درست باید این مرز را جدا از دفتر مالی دید.

در نتیجه یک عدد «مانده» یا «سود» ممکن است از workspace، از typed core، از گزارش supervisor یا از عملیات بیاید. جوجوی مالی باید منبع و زمان هر ادعا را بگوید، نه اینکه همهٔ اعداد را یک دفتر واحد فرض کند.

## 3. سطح UI: ۲۱ تب

ترتیب pages در `financial/web/src/App.jsx:66-88` و رندر در 1742-1762 است. `currentPage` فقط از query اولیه یا کلیک تغییر می‌کند؛ URL sync ندارد. تغییر تب، کامپوننت صفحهٔ قبلی را unmount می‌کند ولی `finance`/session/workspaceStatus در App باقی می‌ماند.

| # | Tab | Component / نقش | جریان اصلی |
|---:|---|---|---|
| ۱ | داشبورد | `Dashboard` — خواندنی | نمای کلی از workspace و هشدارهای مالی |
| ۲ | سلامت مالی | `FinancialHealthPage` — خواندنی، نسخهٔ مؤثر `buildFinancialHealthAccurate` | نقدینگی، سود محاسباتی، DSO/DIO/DPO/CCC، عمر مطالبات، پارتو هزینه |
| ۳ | ناظر مالی | `FinancialSupervisorPage` — گزارش قاعده‌محور سمت سرور | `GET /api/supervisor/report`؛ کامل/تازه/بدون خطا بودن مهم است |
| ۴ | اطلاعات اولیه | `InitialDataPage` — نوشتن مستقیم | accounts/openings/inventory/cost groups + پاک‌سازی‌های پرخطر |
| ۵ | داده‌های عملیاتی | `OperationalPage` — فقط GET، ۹ زیرتب | فاکتور خروج/مشتری/کالا/نخ/ورود/خروج/قطعات/هزینه‌های عملیاتی |
| ۶ | فاکتور ورود | `IncomingInvoicePage` — preview سپس commit | خرید/ورود؛ تنها مسیر دانش مالی با تأیید server-bound |
| ۷ | ورود چله | `IncomingInvoicePage onlySource="chelle"` | نمای مخصوص ورودی‌های چله؛ state مستقل از تب فاکتور ورود |
| ۸ | خروج نخ | `YarnOutInvoicePage` — نوشتن مستقیم | مرجوعی امانی/تهاتر/فروش و اثر موجودی |
| ۹ | فاکتور مالی | `InvoicePage` — نوشتن مستقیم و پرخطر | فروش/اجرت، مطالبات، چک، نقد، اثر موجودی مالکی |
| ۱۰ | انبار و نخ | `InventoryPage` — خواندنی | نمای موجودی/فاکتور ورود/خروج/قطعات |
| ۱۱ | هزینه‌ها | `CostsPage` — نوشتن مستقیم | هزینه مالی + حرکت بانکی وابسته + هزینه عملیاتی در انتظار |
| ۱۲ | اسناد دریافتی | `DocsPage kind="receivable"` | چک دریافتنی، وصول/برگشت/واگذاری |
| ۱۳ | اسناد پرداختی | `DocsPage kind="payable"` | دسته‌چک، چک پرداختی، صیاد ۱۶رقمی، پرداخت/برگشت |
| ۱۴ | بانک و صندوق | `ProfessionalBankCashPage` | حساب‌ها، گردش دستی/انتقال/تطبیق و دفتر typed فقط‌خواندنی |
| ۱۵ | دفاتر و تراز | `AccountingPage` | trial balance/ژورنال/مانده اشخاص + دوره مالی + سند دستی + VAT |
| ۱۶ | گزارشات | `ReportsPage` | ریز اسناد/صورت‌حساب + قرار پرداخت (این بخش می‌نویسد) |
| ۱۷ | گزارش مالیاتی | `TaxReportPage` — خواندنی | جمع فروش/خرید/هزینه و financial VAT؛ گزارش کنترلی نه ارسال رسمی |
| ۱۸ | اعتبارسنجی | `CreditPage` — خواندنی | امتیاز heuristic ۰..۱۰۰ و ریسک خالص داخلی |
| ۱۹ | تحلیل و مشاور | `AdvisorPage` | تحلیل محلی + دکمهٔ اختیاری `POST /api/intelligence/ai-advisor` |
| ۲۰ | گزارش‌های تلگرام | `TelegramReportsPage` | تنظیم زمان‌بندی/گیرنده/جفت‌سازی/ارسال آزمایشی واقعی |
| ۲۱ | اتصال به اپ حسابیار | `MobileAppPage` | دانلود APK، ساخت QR و `POST /api/mobile/pairing` |

`TeamAccessPage` (خطوط 2094-2547) و `BankCashPage` قدیمی (5701-5752) در کد تعریف شده‌اند ولی در pages/render نیستند؛ UI مدیریت تیم در این مسیر قابل‌دسترس نیست. `financialSupervisor` (ناظر مالی) با جوجوی مالی یکی نیست: ناظر، گزارش قاعده‌محور سرور است؛ جوجو لایهٔ توضیح/آموزش GUIDE است.

## 4. نقش‌ها، مجوزها و مرز دسترسی

### ۴.۱ چه کسی وارد می‌شود؟

- صفحهٔ `/financial/` در Portal با `requireModuleAccess("financial")` و cookie HMAC/expiry/allow_financial محافظت می‌شود؛ `/api/portal/financial-session` توکن HS256 کوتاه‌عمر (حداکثر ۱۵ دقیقه) با company_id/user_id/permissions صادر می‌کند (`portal_server/main.go:2495-2528,4432-4470`).
- UI مجوز تب‌ها را با `normalizeAccessListStrict` می‌سازد؛ در build واقعی، `vite-financial-integrity-v2.js` تابع خام App را با نسخهٔ سخت‌گیرانه جایگزین می‌کند. `owner/admin` با permissions خالی همه را می‌گیرد؛ نقش دیگر با خالی/[] هیچ‌یک؛ فرزندان مجوز: `incomingInvoices→chelleIncomingInvoices`، `reports→telegramReports`، `financialHealth|advisor→financialSupervisor`.
- Backend برای هویت Portal از `requiredPermissions(path)` و OR مجوزها استفاده می‌کند؛ نقش viewer فقط GET/HEAD. `non-portal` (legacy login/API key/dev) از این گیت‌ها معاف است.

### ۴.۲ چهار مرز قرمز که جوجو نباید از آن‌ها عبور کند

1. **`GET /api/workspace` خواندن خالص نیست:** `WorkspaceRootAutomated` پیش از پاسخ، `syncOperationalExpenses` و backfill HesabYar را اجرا می‌کند و می‌تواند در workspace/typed core بنویسد (`operational_expense_auto_sync.go:23-42`؛ `hesabyar_workspace_backfill.go`). حتی viewer دارای مجوز dashboard می‌تواند این نوشتن را القا کند. پس جوجو نباید با GET /workspace «مشاهدهٔ بی‌اثر» بسازد.
2. **ورود داخلی legacy:** `POST /api/auth/login` برای `financial_users` توکنی می‌دهد که project_key/permissions ندارد؛ `resolveIdentity` آن را non-portal می‌کند و `authorizeRequest` برای non-portal مستقیماً true برمی‌گرداند. این مسیر مجوزهای تب/نقش/ماژول را دور می‌زند. ممیزی فقط وجود مسیر را اثبات کرد، نه بهره‌برداری.
3. **متد ≠ نوشتن:** چند handler نویسنده متد را چک نمی‌کنند؛ viewer guard فقط متد غیر GET/HEAD را می‌گیرد. `/api/expenses` عملیاتی هم با `requireMenu("reports")` محافظت می‌شود و نقش viewer را در session Portal متوقف نمی‌کند. مرز نوشتن باید در Backend و هر endpoint جدا اعمال شود، نه با نام «گزارش».
4. **RLS تنها لایهٔ کافی نیست:** چند جدول typed/core/supervisor/telegram فقط ENABLE RLS هستند و `026` RLS ندارد؛ در SQLite bridge فیلتر tenant در `ForCompany` وجود ندارد (شرط: driver/sqlite و نقش DB). شرکت باید در کد با `company_id` فیلتر شود و RLS واقعی در محیط تأیید شود.

## 5. هستهٔ داده و جریان اثر

### 5.1 workspace مالی

- State مالی در `financial_workspace_states` (به ازای company) با `financial_workspace_history` نگه داشته می‌شود. UI با revision و 409 merge سه‌طرفه کار می‌کند؛ PUT بدون revision گارد تعارض را خاموش می‌کند.
- نوشتن‌های مستقیم UI (بیشتر صفحات) `setFinance → autosave (debounce ۱۲۰ms) → PUT /api/workspace` هستند. تنها فاکتور ورود/ورود چله مسیر preview/commit با approval سرور دارد. تغییر تب stateهای فرم را از دست می‌دهد و autosave ممکن است همچنان ذخیره کند.
- `financial_supervisor_approvals` و `financial_supervisor_snapshots` نتیجهٔ تأیید/پایش را نگه می‌دارند؛ report worker هر پنج دقیقه snapshot می‌سازد. این جدول‌ها در مسیر RLS کامل نیستند.

### 5.2 هستهٔ تایپ‌دار (HesabYar/financecore)

- تراکنش‌های `bank_transactions` و دفتر `journal_vouchers/journal_voucher_lines`، `ar_ap_balances` و `transaction_allocations` با `withGL` تولید می‌شوند؛ reverse فقط ACTIVE را باطل می‌کند.
- ظرفیت‌ها و گاردها: idempotency واقعی روی `(company_id, external_transaction_id)` است و فقط amount/currency مقایسه می‌شود؛ `idempotency_key` قفل یکتا نیست. تلورانس نسبی/حداقل ۱ ریال و گردکردن اعشاری در مسیر workspace وجود دارد؛ ورودی ریال اعشاری کاملاً رد نمی‌شود. گارد `fiscal_periods` فقط در مسیر workspace هست، نه typed/reverse.
- ناسازگاری‌های اثبات‌شده: backfill تراکنش typed می‌تواند یک رویداد را هم در FC و هم در WS بیاورد (ووچر دوتایی)؛ transfer فقط یک طرف GL را می‌زند؛ reverse برای متنوعی از تراکنش‌ها projection/interest را کامل برنمی‌گرداند؛ گزارش مانده تفصیلی اشخاص از جمع یک‌سویهٔ همهٔ حساب‌ها AR/AP واقعی نمی‌دهد.

### 5.3 جریان‌های اصلی و مرزها

```mermaid
flowchart RL
  W["workspace مالی — revision/autoSave"] --> L["deriveWorkspaceLedger"]
  IN["فاکتور ورود: preview → commit"] --> W
  YO["خروج نخ"] --> W
  SI["فاکتور فروش/اجرت"] --> W
  C["هزینه"] --> W
  R["چک دریافتنی"] --> W
  P["چک پرداختی/دسته‌چک"] --> W
  B["بانک/صندوق"] --> W
  A["دفاتر: دوره/سند/گزارش"] --> L
  RE["گزارشات + قرار پرداخت"] --> W
  T["گزارش مالیاتی/اعتبار/مشاور"] --> W
  M["موبایل HesabYar"] --> TC["هستهٔ تایپ‌دار: bank_transactions/journal"]
  TC --> L
  O["عملیات: h_rozmare"] --> W
  O --> S["گزارش ناظر مالی"]
  W --> S
  TC --> S
```

## 6. تفکیک حقیقت: چه چیزی را می‌توان ادعا کرد؟

| ادعا | حکم |
|---|---|
| «گزارش ناظر کامل، تازه، بدون خطا و هم‌نسخه است» | فقط وقتی `complete=true`، `revision` برابر، بدون error و در بازهٔ تازه باشد |
| «سلامت مالی سالم است» | شاخص محاسباتی است؛ دادهٔ ناقص هم می‌تواند سالم‌نما باشد؛ حسابرسی/تأمین نیست |
| «چک وصول شد» | فقط وضعیت دفتری در همین SPA؛ تأیید بانکی/حقوقی نیست |
| «چک در صیاد ثبت شد» | فقط regex قالب ۱۶ رقمی؛ سامانه بیرونی تأیید نشده |
| «هزینه شامل تأیید تک‌ردیفی است» | نه؛ GET /workspace هزینهٔ عملیاتی جدید را می‌تواند بدون approval بنویسد؛ default اولین حساب نیز fallback است |
| «قرار پرداخت قسط واقعی است» | نه؛ فقط درصد پیش‌بینی نقد/چک/ماه است و نوشتن آن فوری روی workspace است |
| «گزارش مالیاتی رسمی ارسال شد» | نه؛ UI خودش می‌گوید کنترلی است و شناسه/الگو/امضا ندارد |
| «فاکتور مالی و بیشتر نوشتن‌ها preview ناظر دارند» | نه؛ فقط فاکتور ورود/چله مسیر preview/commit دارد؛ بقیه مستقیم autosave هستند |
| «APIهای legacy invoices/costs/inventory داده دائمی دارند» | نه؛ حافظه فرایند و داده نمونه، بدون اتصال به workspace/typed ledger |
| «عملیات و مالی یک دفتر واحدند» | نه؛ h_rozmare/mismatch/wspace/core چند منبع با sync ناقص‌اند |

## 7. ریسک‌های کلیدی (فهرست کامل در گراف)

| Risk ID | خلاصه | اثر بر جوجو |
|---|---|---|
| `risk:R-FIN-AUTH-BYPASS` | login داخلی legacy گیت مجوز را دور می‌زند | جوجو نباید بر نام نقش/UI به‌تنهایی برای مجوز واقعی تکیه کند |
| `risk:R-FIN-GET-WRITES` | GET /workspace می‌نویسد | استفاده از آن برای «فقط مشاهده» ممنوع |
| `risk:R-FIN-PERM-WRITE` | OR مجوزها/نبود چک متد | ارزیابی خواندنی نباید assume کند viewer بی‌اثر است |
| `risk:R-FIN-APPROVAL-BYPASS` | PUT مستقیم/revision اختیاری | «ذخیرهٔ موفق» تأیید ناظر نیست |
| `risk:R-FIN-UI-FAIL-OPEN` | کاربر بدون مجوز هنوز Dashboard می‌بیند | رندر راهنما باید به allowlist واقعی مقید باشد، نه `activePage` fallback |
| `risk:R-FIN-DOUBLE-VOUCHER` | رویداد typed می‌تواند دو دفتر بسازد | گزارش‌های مشتق ممکن است دوبار بشمارند |
| `risk:R-FIN-REVERSAL-GAPS` | برگشت در projection/interest/period | نگو «برگشت کامل/برابر اصل» بدون تأیید |
| `risk:R-FIN-PARTY-BALANCE` | مانده تفصیلی اشخاص AR/AP نیست | عدد بدهی/طلب را از آن به‌عنوان حقیقت نقل نکن |
| `risk:R-FIN-REPORT-SCOPE` | گزارش تجمعی/سقف ۱۰۰۰/۱۰۰ | جمع‌گیری از خروجی محدود نکن |
| `risk:R-FIN-TEST-SKIP` | ۱۵ تست DB typed در CI skip است | سبز بودن CI را اثبات همهٔ مسیرهای core ندان |
| `risk:R-FIN-INTEGRATION-SIDE-EFFECT` | telegram/mobile/LLM/direct writer اثر واقعی دارد | عملیات این صفحات را «گزارش بی‌خطر» معرفی نکن |
| `risk:R-FIN-OPERATIONAL-DRIFT` | sync هزینهٔ عملیاتی ناقص/رفتاری | حذف/ویرایش عملیاتی را همگام قطعی با دفتر مالی فرض نکن |

## 8. شکاف‌های `NOT_VERIFIED`

`FIN-GAP-01` وصول واقعی بانکی، `FIN-GAP-02` ثبت رسمی چک/صیاد، `FIN-GAP-03` ارسال رسمی مالیاتی، `FIN-GAP-04` موجودی فیزیکی/مالکیت، `FIN-GAP-05` بکاپ/PITR، `FIN-GAP-06` سلامت داده زنده بدون گزارش کامل، `FIN-GAP-07` مصرف‌کنندگان بیرونی APIهای legacy، `FIN-GAP-08` سیاست دفتری موجودی افتتاحیه، `FIN-GAP-09` قیمت بازار/کیفیت LLM، `FIN-GAP-10` نقش DB/RLS/env واقعی.

## 9. پوشش و قابلیت بازتولید

- [SOURCE-REVIEW-MANIFEST.csv](SOURCE-REVIEW-MANIFEST.csv): ۱۷۲ فایل، ۳۰٬۲۵۲ خط، SHA-256 و تعداد خطوط.
- `python docs/finance-supervisor/graph/build_finance_graph.py` گراف را از ۲۱ صفحه، ۸۱ route، ۵۲ جدول migration + ۴ جدول مرزی می‌سازد؛ `validate_finance_graph.py` انسجام را بررسی می‌کند.
- CI baseline `824ec8a` در run `51851619161` financial tests/PostgreSQL migration integration/build/Playwright را موفق ثبت کرده (۵۴ تست Node، ۵ Playwright). اما `FINCORE_TEST_DB` در workflow ست نیست؛ ۱۵ سناریوی DB هسته typed skip می‌شوند و سبز CI پوشش آن‌ها نیست.
- ریسک‌های اصلی از جمله GET side-effect، login legacy، عدم FORCE RLS و ناسازگاری دفترها با کد و خط/فایل شاهد در گراف ثبت شده‌اند؛ ادعاهای runtime (driver/env/نقش DB) صریحاً `NOT_VERIFIED` مانده‌اند.

## 10. نتیجه برای جوجوی مالی

با این baseline، عاقلانه‌ترین نسخهٔ اول جوجو **راهنمای صفحه‌ای GUIDE فقط‌خواندنی و بدون fetch داده** است. این نسخه می‌تواند در همهٔ ۲۱ تب، هدف/گام/پیش‌نیاز/هشدار را توضیح دهد و کاربر را به صفحه یا ناظر مالی درست بفرستد؛ اما نباید بگوید «سلامت تأیید شد»، «چک وصول شد» یا «سند نهایی است». ارزیابی زندهٔ مالی فقط پس از ساخت یک API مستقل، صریحاً خواندنی، با permission جدید و بدون تماس با `/api/workspace` یا agent/telegram/mobile مجاز خواهد بود. طراحی در [JOJO-FINANCE-SUPERVISOR-DESIGN.fa.md](JOJO-FINANCE-SUPERVISOR-DESIGN.fa.md) است.

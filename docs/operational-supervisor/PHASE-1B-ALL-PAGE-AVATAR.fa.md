# جوجو در همهٔ صفحات + آواتار تصویری + پنل مرکزی انیمیشنی

> شاخه: `jojo/page-guide-avatar` از commit پایلوت قبلی `83b9f1f`؛ پیش از استقرار روی `origin/main` در `2afb2b8` (فقط تغییر ظاهری نوار کد طاقه) rebase شد.
> تاریخ: ۱۴۰۵/۱۰/۰۴ — ۲۵ دسامبر ۲۰۲۶
> دامنه: تمام **۲۱ تب منوی اصلی عملیات**؛ حالت GUIDE فقط‌خواندنی. بدون Controller، بدون نوشتن خودکار، بدون migration.

## 1. درخواست جدید چه چیزی را تغییر داد؟

مالک کار تصویر ربات را به‌عنوان آواتار جوجو ارائه کرد و خواست:

- تصویر در صفحه دیده شود؛
- جوجو در هر صفحه‌ای که کاربر هست، دربارهٔ همان صفحه، کار لازم، پیش‌نیازها و راهنمایی‌ها توضیح دهد؛
- با انتخاب آواتار، حالت انیمیشنی داشته باشد و برای توضیح به وسط صفحه حرکت کند و توضیحات را نشان دهد.

این درخواست پیاده‌سازی شد، ولی **مرز قبلی تغییر نکرد**: جوجو هنوز حق نوشتن، اصلاح، حذف، تایید خودکار یا BLOCK جدید ندارد. همهٔ توضیحات راهنمای‌اند و برای «سالن تولید» یک ارزیابی زندهٔ مستند اضافه می‌شود؛ سایر صفحات فقط راهنمای صفحه دارند و وضعیت زندهٔ آن‌ها را ادعا نمی‌کنند.

## 2. آواتار تصویری

- تصویر دقیقاً همان فایل ارسال‌شده است: `operational_cycle_go/web/src/assets/jojo-avatar.png`؛ SHA-256 آن با پیوست ورودی یکسان است:
  `207360be08e585089b3851483f1a3029b9a86636bec5af86b8372e0ef72bd69d`.
- ابعاد فایل ارسالی ۷۴۰×۷۳۶ و PNG است؛ تغییر محتوایی/بازسازی روی تصویر انجام نشد.
- در دکمهٔ شناور کوچک (`.jojo-avatar-chip`) و در مرکز پنل (`.jojo-avatar-hero`) همان تصویر در قاب دایره‌ای استفاده شده است.
- آواتار با `import` از Vite bundle می‌شود، نه از CDN؛所以就‌همراه دارایی‌های frontend منتشر می‌شود.

## 3. راهنمای هر صفحه

### 3.1 API جدید

```text
GET /api/operational-supervisor/page-guide?tab=<sidebar-tab-id>
```

- پشت `requireAuth` قرار دارد؛ دسترسی هر تب نیز جداگانه با `supervisorCanAccessTab` بررسی می‌شود (401 بدون نشست، 403 برای تب غیرمجاز، 404 برای tab ناشناخته، 405 برای روش دیگر).
- کاربر Portal فقط اگر menu key همان تب را در `MenuKeys` داشته باشد راهنما می‌گیرد. برای `offline-salon`، منوی `salon` یا خود `offline-salon` پذیرفته می‌شود همان‌طور که UI همان شرط را دارد. `users` برای Portal مسدود است؛ مانند `requireMenu`.
- پاسخ یک `guide` دارد: `title_fa`, `purpose_fa`, `steps_fa`, `prerequisites_fa`, `tips_fa`, `warnings_fa`, `next_action` اختیاری و `sources`.
- همهٔ ۲۱ تب منوی واقعی پوشش دارند: dashboard، advisor، initial، nakh-vor، chelle، gere، nakh-salon، formulas، offline-salon، salon، consumption، yarn-out، empty-beam-out، out-invoice، expenses، reports، v-kh-moto، database، machinery-services، spare-parts، users.
- راهنمای هر صفحه از شواهد فاز صفر/کد ساخته شده است؛ **راهنمای ثابت صفحه** است و پرس‌وجوی زنده برای تکمیل‌شدن مرحله ندارد، مگر صفحهٔ سالن با API مستقل زیر.
- `next_action` برای صفحه‌هایی که مسیر بعدی روشن است (مثلاً dashboard→salon، chelle→gere) ارائه می‌شود؛ UI آن را فقط وقتی نشان می‌دهد که کاربر اجازهٔ آن تب را داشته باشد.

### 3.2 منابع و وضعیت‌ها

- `supervisor_pages.go` — کاتالوگ راهنمای صفحه و دسترسی‌سنجی.
- `supervisor_pages_test.go` — ۴ تست پوشش/قابلیت دسترسی/محتوا/Portal.
- `supervisor.go` (از پایلوت قبل) — ارزیابی زندهٔ فرم «ثبت طاقهٔ جدید سالن» و helperهای قبلی.
- صفحهٔ «سالن تولید» هنگام بازکردن جوجو هم راهنمای صفحه و هم وضعیت زندهٔ همان فرم را نمایش می‌دهد؛ وضعیت زنده همان `GUIDE/WARN/UNKNOWN/ALLOW` موجود است و هیچ `BLOCK` جدیدی تولید نمی‌کند.
- صفحه‌های دیگر فقط راهنمای صفحه‌اند؛ جوجو نمی‌گوید «وضعیت این صفحه سالم است» یا «کار تمام شده» چون فقط یک راهنمای جهت‌دهی دارد.

## 4. تجربهٔ آواتار و حرکت به مرکز صفحه

فایل `operational_cycle_go/web/src/JoJoPilot.jsx` بازنویسی شد تا روی **همهٔ تب‌های داخل App** رندر شود:

1. دکمهٔ شناور آواتار در گوشهٔ پایین چپ همهٔ صفحات اصلی دیده می‌شود (نه فقط سالن).
2. با کلیک، یک stage تمام‌صفحه با پس‌زمینهٔ تیره/Blur باز می‌شود و دیالوگ در **مرکز viewport** قرار می‌گیرد. آواتار داخل دیالوگ بزرگ‌تر است.
3. حرکت ورود با `@keyframes jojo-arrive` از سمت پایین-چپ به مرکز (translate از `-36vw, 34vh` و scale ۰٫۲۵ به مرکز و scale ۱) در ۰٫۵۲ ثانیه انجام می‌شود.
4. آواتار در حالت بسته حرکت آرام شناور (`jojo-bob`) و در دیالوگ حرکت خوش‌آمد/تکان (`jojo-greeting`) دارد.
5. بستن: دکمهٔ ×، `Escape`، کلیک بیرون dialog. پس از بستن، focus به دکمهٔ آواتار برمی‌گردد. دیالوگ `role="dialog"` و `aria-modal="true"` دارد.
6. `prefers-reduced-motion` انیمیشن‌ها را خاموش می‌کند؛ رنگ یا حرکت تنها حامل معنا نیست: برچسب وضعیت متنی هم هست.
7. محتوای پنل: عنوان صفحه، هدف صفحه، «چه کاری انجام بدهم؟» (گام‌ها)، «پیش‌نیازها»، «راهنمایی‌ها»، «هشدارها»، بخش تازه‌شدن/منبع و در سالن بخش «وضعیت زندهٔ ثبت طاقه».
8. اگر راهنمای صفحه خطا بدهد: متن صریح «نامعلوم»، دکمهٔ «تلاش دوباره»؛ ادعای سالم بودن صفحه نمی‌شود.
9. انتخاب آواتار خودش هیچ سند/موجودی را تغییر نمی‌دهد. تنها action ممکن، دکمهٔ راهنمای «رفتن به ...» است که فقط tab موجود و مجاز را از طریق `setTab` تغییر می‌دهد.

## 5. فایل‌های تغییرکرده

| فایل | تغییر |
|---|---|
| `operational_cycle_go/cmd/server/supervisor_pages.go` | جدید: ۲۱ راهنمای صفحه، API خواندنی، بررسی دسترسی همان کاربر |
| `operational_cycle_go/cmd/server/supervisor_pages_test.go` | جدید: ۴ تست کاتالوگ/دسترسی/محتوا/Portal |
| `operational_cycle_go/cmd/server/main.go` | یک route جدید `page-guide` با `requireAuth` (بعد از مجوز صفحه در handler) |
| `operational_cycle_go/web/src/JoJoPilot.jsx` | بازنویسی: آواتار تصویری، همهٔ صفحات، پنل مرکزی، انیمیشن و راهنمای صفحه |
| `operational_cycle_go/web/src/JoJoHost.jsx` | جدید: پل کوچک بین App و JoJoPilot برای `onNavigate`/`visibleTabs` |
| `operational_cycle_go/web/src/jojoBridge.js` | جدید: hookهای state/context/draft و `salonEmpty` برای کاهش حجم `App.jsx` |
| `operational_cycle_go/web/src/assets/jojo-avatar.png` | جدید: تصویر دقیق ارسالی کاربر |
| `operational_cycle_go/web/src/App.jsx` | اتصال state/context/draft و `JoJoHost`؛ منطق hooks به `jojoBridge.js` منتقل شد |
| `operational_cycle_go/web/src/style.css` | استایل پنل مرکزی، انیمیشن‌ها، آواتار و responsive/reduced-motion |
| `docs/operational-supervisor/PHASE-1B-ALL-PAGE-AVATAR.fa.md` | همین مستند |
| `docs/operational-supervisor/PROJECT-STATUS.fa.md` | وضعیت ادامه به‌روزرسانی شد |

**تغییرنکرده:** `supervisor.go` و `supervisor_test.go` از پایلوت قبلی؛ هیچ migration، جدول، داده Production، f_lock، deploy، CI workflow یا manifest وابستگی تغییر نکرد. وابستگی‌های Node فقط از lock قبلی برای build استفاده شدند؛ هیچ package جدید اضافه نشد.

## 6. اعتبارسنجی

- `go test ./cmd/server -run '^TestSupervisor' -count=1`: **PASS**، ۱۰ تست (۶ زندهٔ سالن + ۴ راهنمای صفحه/دسترسی).
- `go test ./... -count=1` در `operational_cycle_go`: **PASS (exit 0)**؛ `cmd/legacysync` 1.458s، `cmd/server` 45.155s، `internal/factorylease` 0.958s؛ `cmd/importdb` بدون فایل تست.
- `go vet ./cmd/server`: خروجی خطا نداشت؛ `gofmt -l` برای فایل‌های Go تغییرکرده خروجی نداشت.
- `npm run build`: **موفق (exit 0)**؛ ۵۱۷ ماژول transform شد؛ خروجی `dist/assets/jojo-avatar-B6p3VZN_.png` (۲۸۶٫۵۲kB) نشان می‌دهد تصویر در bundle قرار گرفته؛ مدت build 6.52s. هشدارهای chunk بزرگ‌تر از 500kB و اسکریپت قدیمی `pwa/install.js` همچنان از پیش‌موجودند.
- `bash fw.sh verify`: **PASS، exit 0**.
- `git diff --check`: **PASS**.
- آزمون مرورگر واقعی/کلیک و اسکرین‌شات هنوز انجام نشده؛ build و تست API فقط شاهد فعلی‌اند.
- CI اول در GitHub گارد `file-size` را شکست چون `App.jsx` با افزودن این اتصال به ۴٬۶۹۸ خط رسیده بود (سقف ۴٬۶۲۳). گارد را تغییر ندادم؛ hooks و اتصال React به `jojoBridge.js`/`JoJoHost.jsx` منتقل شد و `App.jsx` به ۴٬۶۱۷ خط رسید. پس از این اصلاح، build محلی با ۵۱۷ ماژول و تست‌ها دوباره PASS شدند.

## 7. محدودیت‌های صریح

- راهنمای ۲۱ صفحه ثابت/خواندنی است و وضعیت داده‌های زنده صفحه‌های غیرسالن را نمی‌خواند.
- فقط «ثبت طاقهٔ جدید سالن» ارزیابی زندهٔ مستند دارد؛ ویرایش آن و بقیهٔ گردش‌ها در این گام پوشش داده نشده‌اند.
- صفحهٔ بارگیری موبایل (`/operational/loading/{token}`) و صفحهٔ ورود جزو ۲۱ تب منو نیستند و آواتار روی آن‌ها اضافه نشده؛ دامنهٔ «همهٔ صفحات» = تب‌های منوی عملیات پس از ورود.
- آواتار تصویری با تصویر کاربر یکسان است؛ ویدئو/Lottie/مدل سه‌بعدی اضافه نشده؛ انیمیشن با CSS است.
- راهنماها بین «کد تأییدشده» و «پیشنهاد» تفاوتی در UI ندارند جز متن؛ هیچ‌کدام مجوز یا Block جدید ایجاد نمی‌کنند.
- هیچ تست تعاملی مرورگر/Playwright در این محیط اجرا نشد (node_modules موجود نبود؛ npm ci قبلی فقط build را ممکن کرد و runner تست تعاملی موجود نیست).

## 8. Rollback

- این تغییر schema/داده ندارد؛ با `git revert` یا برگشت فایل‌های فوق قابل بازگشت است.
- حذف سریع UI: برداشتن `<JoJoPilot ...>` از App؛ endpointهای خواندنی باقی می‌مانند و هیچ side effect ندارند.
- حذف/تغییر تصویر آواتار فقط ظاهر را عوض می‌کند و روی هیچ سند/محاسبه‌ای اثر ندارد.

## 9. بررسی گزارش دیده‌نشدن آواتار در Production (۲۵ دسامبر ۲۰۲۶)

- گزارش کاربر: «آواتار جوجو را نمی‌بینم».
- بررسی زندهٔ پنجرهٔ Chrome کاربر (صفحهٔ `textileerp.ir/operational/`) نشان داد دکمهٔ جوجو در DOM وجود دارد؛ با فعال‌کردن دکمه از طریق accessibility، پنل مرکزی و راهنمای زندهٔ سالن درست باز شد. پس کد و asset جدید بارگذاری شده بود.
- در برخورد اول موقتاً `bottom` دکمهٔ `.jojo-fab` به `calc(96px + env(safe-area-inset-bottom))` تغییر کرد تا از دکمهٔ «نصب این بخش روی دستگاه» فاصله بگیرد؛ ولی این راه‌حل ریشه‌ای نبود.
- بررسی بعدی نشان داد آن دکمه **خودِ برنامه** است، نه UI مرورگر: اسکریپت `portal_server/pwa.go` (`/pwa/install.js`) دکمه‌ای با `position:fixed`، `left:18px;bottom:18px` و `z-index:2147483647` تزریق می‌کرد. پس با بالابردن z-index نمی‌شد رویش آمد؛ باید محل دکمه در خود برنامه اصلاح می‌شد.

## 10. انتقال دکمهٔ نصب به انتهای سایدبار (۲۵ دسامبر ۲۰۲۶)

- در `operational_cycle_go/web/src/App.jsx` و `financial/web/src/App.jsx` یک جایگاه پایدار `id="viora-pwa-install-slot"` به‌عنوان آخرین فرزند `<aside>` اضافه شد.
- `modulePWAInstallScript` دیگر دکمه را با `position:fixed` روی محتوا نمی‌گذارد؛ آن را فقط داخل این جایگاه با عرض ۱۰۰٪ و استایل هم‌خوان با سایدبار mount می‌کند. `MutationObserver` منتظر ساخته‌شدن جایگاه React (و جایگزینی سایدبار پس از logout/login) می‌ماند.
- در صفحاتی که سایدبار ندارند (مثل `/module-login`) دکمه دیگر به‌صورت شناور تزریق نمی‌شود؛ خود مرورگر همچنان امکان نصب PWA را دارد. با `appinstalled` دکمه و observer حذف می‌شوند.
- چون تداخل پایین-چپ از بین رفته، استثنای `bottom: calc(96px + env(safe-area-inset-bottom))` از `.jojo-fab` هم حذف شد و آواتار به جای عادی خود (`bottom: max(18px, env(safe-area-inset-bottom))`) برگشت.
- تست `TestModulePWAInstallScriptProvidesPersianInstallAction` نبودن `position:fixed` و وجود جایگاه سایدبار را بررسی می‌کند؛ تست جدید `TestModuleAppsExposeInstallSlotInsideSidebar` وجود جایگاه در هر دو برنامهٔ عملیاتی و مالی را می‌سنجد.
- این تغییر هنوز Controller/نوشتن/داده‌ای اضافه نکرده است؛ فقط دکمهٔ نصب PWA و جای‌گذاری آواتار تغییر کرده‌اند.
- اعتبارسنجی محلی: `go test ./...` و `go vet ./...` در `portal_server` PASS؛ استخراج اسکریپت با `node --check` معتبر؛ build عملیاتی (517 modules) و build مالی (120 modules + 54 تست) موفق؛ `bash fw.sh verify` با exit 0.

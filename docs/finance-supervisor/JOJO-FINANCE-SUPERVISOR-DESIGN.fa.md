# طراحی جوجوی مالی — GUIDE ایمن، سپس ناظر گراف‌مدار

> **وضعیت:** طراحی + فاز GUIDE ثابت. هیچ ارزیابی زندهٔ مالی، نوشتن، BLOCK یا تغییر Controller در این ابزار نیست.
> **Baseline:** `824ec8af6cfb5251d71e51f73a002777ff1d65e2`؛ **مبنا:** [FINANCE-360-VIEW.fa.md](FINANCE-360-VIEW.fa.md) و [FINANCE-KNOWLEDGE-GRAPH.json](FINANCE-KNOWLEDGE-GRAPH.json).
> **مرز:** جوجوی مالی با تب موجود «ناظر مالی» (`financialSupervisor`، گزارش قاعده‌محور سرور) یکی نیست. جوجو مربی توضیح‌دهنده است؛ گزارش ناظر شاهد تشخیصی جداگانه است.

## 1. تصمیم طراحی

برای مالی، «هوشمند» باید بیش از هر چیز **محتاط** باشد. در ممیزی ۳۶۰ مالی چند مسیر مستقل برای گمراه‌شدن پیدا شد: `GET /api/workspace` خودش نوشتن القا می‌کند، ورود legacy گیت ماژول/مجوز را دور می‌زند، چند مسیر نوشتن متد را چک نمی‌کنند، دفتر typed و workspace می‌توانند دوبار بشمارند و گزارش‌هایی مثل مانده اشخاص لزوماً AR/AP واقعی نیستند. پس نسخهٔ اول جوجوی مالی **فقط راهنمای صفحه‌ای GUIDE، ثابت و بدون fetch دادهٔ مالی** است. این نسخه به کاربر می‌گوید در صفحه چه کاری انجام دهد، چه چیزی را باور نکند و کجا سند/حسابدار/ناظر مالی را ببیند.

هوش اصلی آینده از گراف + factهای تأییدشده + قواعد قطعی می‌آید؛ LLM فقط در صورت تصویب جداگانه مترجم متن است. جوجو نه سند می‌سازد، نه تأیید می‌کند، نه از خطای سرور عبور می‌دهد و نه «سلامت مالی» را از دادهٔ ناقص اعلام می‌کند.

## 2. آنچه در فاز GUIDE فعلی پیاده شد

- یک آواتار/دکمهٔ شناور **جوجو** در همهٔ ۲۱ تب مالیِ **مجاز** (نه Login و نه صفحه‌های غیرمجاز؛ استفاده از `null` برای صفحهٔ نامجاز).
- پنل مرکزی انیمیشنی با راهنمای همان صفحه: هدف، گام‌ها، پیش‌نیازها، راهنمایی‌ها، هشدارها، CTA اختیاری فقط به صفحهٔ مجاز.
- راهنمای ثابت از ۲۱ مدخل `financeJojoGuides.js`؛ بدون فراخوانی هیچ API مالی، بدون خواندن workspace، بدون ذخیره‌سازی داده.
- هشدارهای صریح در هر راهنما: مثلاً فاکتور مالی preview ناظر ندارد؛ قرار پرداخت بلافاصله می‌نویسد؛ Telegram/Mobile واقعاً side effect دارند؛ «وصول شد»/صیاد تأیید بیرونی نیست؛ مالیات کنترلی است.
- تصویر آواتار همان فایل ارسالی کاربر با SHA-256 یکسان است؛ CSS مستقل مالی با احترام به `prefers-reduced-motion`.
- رابط با propهای `page`, `allowedPageIds`, `onNavigate` کار می‌کند و navigation را در App با چک allowlist می‌بندد.

این فاز «ناظر زندهٔ مالی» نیست. در پنل صریحاً می‌گوید هیچ مانده/سند/وضعیت زندهٔ حسابداری را نمی‌خواند. بنابراین وجود آواتار نباید به‌عنوان تأیید سلامت مالی تفسیر شود.

## 3. چرا ارزیابی زنده در فاز اول پیاده نشد؟

`GET /api/workspace` برای «خواندن» امن نیست؛ مسیرهای نوشتن وجود دارند که فقط متد را می‌سنجند یا نقش/مجوز را کامل چک نمی‌کنند؛ `non-portal` از گیت مجوز معاف است؛ خروجی گزارش‌های نجات‌بخش هم ممکن است تجمعی/سقف‌دار یا محاسبات ناقص باشد. اگر جوجو یک گزارش را «زنده» نامید ولی پشت آن sync نوشت یا داده کهنه/محدود را کامل جا زد، اعتماد کاربر را بیشتر از نبودن آن گزارش خراب می‌کند. بنابراین ابتدا باید API مشاهدهٔ pure با permission جدا ساخته و تست شود.

## 4. معماری فاز بعد: Financial Observation Snapshot

```mermaid
flowchart RL
  U["UI: page / intent / revision قابل مشاهده"] --> A["GET یا POST محاسباتی مجاز"]
  A --> O["Finance ObservationSnapshotBuilder"]
  O --> F["Fact Providers فقط‌خواندنی — whitelist"]
  F --> S["Summary/Alerts یا Supervisor Report خالص"]
  F --> G["Finance Knowledge Graph"]
  O --> E["RuleEvaluator قطعی"]
  E --> C["Explanation Composer فارسی"]
  C --> P["JoJo پنل مرکزی"]
  E --> M["Metrics/Trace بدون PII"]
```

### ۴.۱ اجزای لازم

1. **Endpoint مستقل:** ترجیحاً `GET /api/jojo-finance/status` یا `POST /api/jojo-finance/evaluate` که ذاتاً محاسبه است؛ هیچ‌کدام نباید به `WorkspaceRootAutomated`، `saveWorkspace`، `syncOperationalExpenses`، backfill Hesabyar، supervisor agent/LLM، Telegram، Mobile یا commit وصل شود. برای عبور از گیت فعلی باید یک case صریح در `requiredPermissions(path)` با permission مستقل `financeJojo` داشته باشد، نه fallback «هر permission غیرخالی». برای هویت non-portal legacy باید صریحاً 403 باشد.
2. **Company از claim:** `company_id` فقط از `requestctx.CompanyID(ctx)`/توکن تأییدشده؛ query فقط page id/whitelist؛ هیچ company_id/owner از client پذیرفته نشود. هر query باید فیلتر صریح company + RLS تأییدشده داشته باشد.
3. **Sources allowlist:** در حداقل اولیه فقط منابع خالص و کم‌خطر: `GET /api/supervisor/report` با کنترل `complete/revision/checkedAt/coverage`، `GET /api/workspace/summary` و `/api/workspace/alerts` (این دو باید در تست عدم نوشتن ثابت شوند). `GET /api/workspace` عمداً ممنوع است. `POST /api/supervisor/preview` نیز در فاز اول فقط اگر pure بودنش با تست اثبات و سیاست اجازه داد؛ پیش‌فرض: نه.
4. **Snapshot:** `as_of`, `graph_version`, `revision`, `completeness`, `sources`, `facts_version`, `freshness`. هر fact باید منبع و زمان داشته باشد؛ اگر یکی از factهای حیاتی نیامد، `completeness=partial/unavailable` و نتیجه `UNKNOWN`.
5. **RuleEvaluator قطعی:** قواعد مالی نباید حدسی باشند. مثال‌های ایمن برای فاز بعد:
   - اگر گزارش ناظر stale/incomplete/error است → «نامعلوم»، نه سالم.
   - اگر کاربر در گزارش‌ها درصد قرار پرداخت را تغییر می‌دهد → یادآوری کند این کار فوراً workspace را می‌نویسد و قسط واقعی نمی‌سازد.
   - در فاکتور مالی، هشدار preview/approval ندارد و حذف/ویرایش اثرهای وابسته را می‌برد.
   - در چک‌ها، «وصول/پرداخت» صرفاً دفتری است؛ صیاد فقط قالب است.
   - در telegram/mobile/advisor، side effect یا ارسال بیرونی را صریح بگوید.
   - برای «سلامت مالی» هرگز به‌جای ناظر مالی گزارش نسازد.
6. **Explanation Composer:** ابتدا متن فارسی قالبی از rule_id + اعداد/زمان/منبع. LLM اختیاری بعدی فقط بازنویسی، بدون اختیار تغییر تصمیم/عدد؛ هیچ ابزار نوشتن/DB/Telegram/Mobile/LLM-agent ندارد.
7. **Memory:** فاز GUIDE فعلی memory ندارد. در آینده فقط episode کوتاه‌عمر برای dedupe/تکرار خطا؛ persistent DB نیازمند migration و تصویب جدا. خروجی edge/hash/rule ID در لاگ بدون نام/یادداشت مشتری.

### ۴.۲ قرارداد پاسخ پیشنهادی

```json
{
  "mode": "finance-guide",
  "graph_version": "0.1.0",
  "page": "financialSupervisor",
  "as_of": "2026-12-26T00:00:00Z",
  "revision": 12,
  "completeness": "complete",
  "global_status": "GUIDE",
  "findings": [
    {
      "rule_id": "FIN-RULE-SUPERVISOR-STALE",
      "decision": "UNKNOWN",
      "reason_code": "REPORT_NOT_FRESH",
      "message_fa": "گزارش ناظر برای نسخهٔ فعلی تازه و کامل نیست؛ سلامت مالی را تأیید نمی‌کنم.",
      "source_refs": ["workflow:financial-supervisor-report", "state:supervisor-stale"],
      "next_action": {"page": "financialSupervisor", "label": "تازه‌سازی گزارش ناظر"}
    }
  ]
}
```

`ALLOW` هیچ‌گاه «سند معتبر است» نیست؛ حداکثر «از دید این قواعد محدود و این دادهٔ تازه، مانع مشخصی دیده نشد» است. یافته‌ها فقط مشورتی‌اند و حق نوشتن/جلوگیری ندارند.

## 5. نقشهٔ رفتاری در هر دامنه

| دامنه | رفتار GUIDE ایمن | ادعای ممنوع |
|---|---|---|
| workspace | «ذخیره revision دارد؛ تغییر تب draft فرم را از بین می‌برد؛ PUT بدون approval است» | «ذخیره شد» به‌معنی تأیید مالی/ناظر |
| incoming | توضیح preview→commit، هم‌نسخه‌بودن revision/form و انقضای توکن | «preview ثبت شد» یا commit بدون source |
| outgoing | قبل از فاکتور مالی/خروج نخ، هشدار پیامدهای چندسندی و نبود preview | «فاکتور فقط گزارش است» یا «حذف/ویرایش بی‌اثر است» |
| costs | حساب پرداخت/مبلغ و حرکت وابسته؛ هزینهٔ عملیاتی جدید ممکن است خودکار sync شود | «همهٔ هزینه‌ها منتظر تأییدند» یا «اولین حساب حتماً درست است» |
| cheques | وضعیت دفتری، فقط چک open قابل واگذاری، صیاد فقط قالب | «بانک تأیید کرد/چک رسمی ثبت شد» |
| cash/accounting | تفکیک گردش دستی workspace از typed ledger؛ دورهٔ بسته را بگوید | «تطبیق بانکی انجام شد» یا «دفترها کامل و بدون خطا هستند» |
| reports | صفحهٔ گزارش می‌تواند بنویسد (paymentPlans)؛ اعداد تجمعی/سقف‌دار را کامل جا نزن | «این صفحه فقط خواندنی است» (به‌طور مطلق) |
| reporting | سلامت/اعتبار/مالیات/مشاور = تصمیم‌یار/کنترلی | «حسابرسی/ارسال رسمی مالیاتی/رتبه اعتباری» |
| integration | Telegram/Mobile/advisor AI دارای side effect/ارسال بیرونی‌اند؛ جفت‌سازی نوشتن است | «فقط گزارش است» یا «جفت‌سازی QR ذخیره نمی‌کند» |
| supervisor | فقط گزارش کامل/تازه/بدون error می‌تواند مبنا باشد؛ هرگز خودش جای ناظر نیست | «سلامت تأیید شد» از report ناقص |

## 6. مسیر ارتقای ایمن (F0 تا F4)

| فاز | محتوا | شرط عبور |
|---|---|---|
| **F0 — اکنون** | GUIDE ثابت ۲۱ تب + آواتار؛ بدون fetch | build/test/Playwright؛ هیچ API مالی جدید/نوشتنی نیست |
| **F1 — مشاهدهٔ امن** | endpoint مستقل با permission `financeJojo`، فقط منابع خالص (supervisor report/summary/alerts)، `UNKNOWN` صریح | تست 401/403/non-portal/tenant A-B؛ شمارش DB/workspace/typed قبل/بعد برابر؛ بدون فراخوانی workspace GET |
| **F2 — مربی محدود** | یافته‌های قطعی برای freshness/revision/preview/چک/قرار پرداخت و هدایت؛ نه محاسبهٔ جدید سود/بدهی | هر rule مثبت/منفی/UNKNOWN/دسترسی؛ freshness test؛ هیچ تغییر سند |
| **F3 — مربی فعال** | trigger بعد از submit/sync، dedupe، step rail، حافظهٔ موقت، «چرا؟» | سنجش کاهش خطا/کاهش هشدار تکراری؛ عدم افزایش نویز |
| **F4 — زبان طبیعی** | Q&A محدود روی گراف/یافته‌های قطعی؛ LLM فقط مترجم | عدم توان تغییر تصمیم/عدد؛ تست injection/نشت؛ fallback قالبی |

کنترلر نوشتنی در نقشهٔ مالی **پیشنهاد نمی‌شود** تا زمانی که (۱) auth legacy/GET side-effect/متدها/RLS اصلاح و تأیید، (۲) دفتر typed و workspace یک منبع حقیقت تأییدشده پیدا کنند و (۳) مالک کسب‌وکار approval جدا دهد.

## 7. پیش‌نیازهای اصلاحی مستقل (نه بخشی از این فاز GUIDE)

این‌ها در گراف به‌عنوان risk ثبت شده‌اند و باید جداگانه اولویت‌بندی/تصویب شوند:

- بستن مسیر bypass هویت legacy/non-portal و روشن‌کردن policy قطعی؛
- جداکردن syncهای نوشتنی از `GET /api/workspace` یا حذف آن از مسیرهای JoJo؛
- enforcing permissionها و methodها در تمام routeهای نوشتنی؛
- تأیید RLS با نقش runtime و فیلتر company در bridge/SQLite؛
- یکسان‌سازی منبع حقیقت دفتر workspace/typed core، رفع double-voucher/transfer/reverse/party-balance؛
- فعال‌کردن تست‌های DB هستهٔ typed در CI (`FINCORE_TEST_DB`) یا ثبت صریح skip.

تا آن زمان جوجو دربارهٔ این مسائل فقط هشدار/ارجاع می‌دهد و هرگز از روی خروجی مشکوک توصیهٔ مالی قطعی نمی‌سازد.

## 8. اعتبارسنجی فاز GUIDE فعلی

- `npm test` در `financial/web`: ۵۷ تست PASS (۵۴ موجود + ۳ تست جدید پوشش ۲۱ راهنما).
- `npm run build`: PASS؛ ۱۲۴ ماژول؛ تصویر آواتار در bundle.
- Playwright: تست جدید نمایش آواتار در ۲۱ تب مالی و بازشدن راهنمای «فاکتور مالی»؛ اجرا/نتیجه در گزارش نهایی ثبت می‌شود.
- `bash fw.sh verify` و `git diff --check`: باید PASS باشند.

## 9. جمع‌بندی

جوجوی مالی فاز اول، یک راهنمای صادق و امن است: «اینجا چه کاری می‌کنم، چه چیزی را نباید باور کنم و به کدام صفحه/ناظر بروم». ناظر گراف‌مدار آینده باید اول یک مسیر مشاهدهٔ مستقل و اثبات‌شده بسازد؛ سپس می‌تواند از گراف دانش برای انتخاب گام/قاعده و توضیح استفاده کند. تا وقتی داده کامل/تازه/مجاز و دفتر واحد تأییدشده نداریم، بهترین جملهٔ جوجوی مالی «نمی‌دانم» است، نه یک عدد قاطع اما گمراه‌کننده.

# بنچمارک ۵۰ سامانهٔ ایجنتیک و استانداردهای قابل انتقال به جوجو

> تاریخ بررسی: ۲۵ دسامبر ۲۰۲۶. این سند بخش **طراحی** فاز صفر است و هیچ موتور یا آواتار جوجو را پیاده نمی‌کند.
> **مبنای انتخاب ۵۰:** عبارت «۵۰ ابر مگا اپ ایجنتیک» یک نام استاندارد یا رتبه‌بندی رسمی پیدا نشد. برای تبدیل آن به یک مبنای قابل ارجاع، ۵۰ سامانه از کاتالوگ عمومی [101 Real-World Agent Systems](https://github.com/montevive/agentic-ai-course/blob/main/101-real-world-agent-systems.md) به‌عنوان **نمونه‌گیری هدفمند** انتخاب شدند و در چند مورد پلتفرم‌های شاخص (از جمله Microsoft Copilot Studio) اضافه شدند. کاتالوگ، منبع ثانویه است نه تأییدیهٔ دست‌اول ما؛ ادعاهای هر محصول باید هنگام ساخت PoC با مستند رسمی همان محصول بازبینی شود. این جدول رتبه‌بندی، ادعای استفادهٔ Production یا اثبات نتایج عملیاتی محصولات نیست.
> **روش:** دیدن کاربرد، معماری گزارش‌شده و الگوی کنترل؛ نه ورود به حساب محصولات، نه تست عملکرد آن‌ها.

## 1. از ۵۰ نمونه به مشترکات

الگوهای اصلی که در این ۵۰ نمونه تکرار می‌شود:

1. **موفق‌ترین کاربردها یک مسئلهٔ مشخص، نتیجهٔ قابل‌سنجش و ابزار محدود دارند**؛ نه «همه‌کارهٔ خودمختار».
2. **پیش از اجرا، precondition را از منبع حقیقت می‌سنجند**؛ نتیجهٔ ناقص را شکست/نامعلوم می‌دانند، نه «صفر».
3. **عمل برگشت‌ناپذیر یا مالی/ایمنی‌محور در checkpoint انسانی متوقف می‌شود** یا در محیط ایزوله و با review انجام می‌شود.
4. **اجرا از خواندن جداست:** راغب‌ترین الگوها برای جوجو، investigator/advisor/execution plan هستند، نه ویرایش مستقیم دفتر؛ نوشتن نهایی از APIهای موجود و مجوز کاربر عبور می‌کند.
5. **قابلیت اصلی از شفافیت و ردپا می‌آید:** منشأ شاهد، توضیح کوتاه، خطای قابل فهم، حالت معلوم/نامعلوم، تلاش مجدد کنترل‌شده و امکان escalation.
6. **زنجیرهٔ ساخت ساده است:** workflow قطعی برای مسیرهای شناخته‌شده، LLM فقط برای زبان و خلاصه‌سازی/تشخیص ابهام؛ multi-agent تنها اگر تفکیک دانش/مسئولیت واقعی وجود داشته باشد.
7. **`Ask user` یک شکست نیست:** وقتی داده/اجازه کافی نیست، سؤال روشن و کم‌تعداد از «حدس زدن» بهتر است.
8. **ارزیابی بخشی از طراحی است:** تست سناریوهای واقعی، دقت، تداخل، رفتار در خطا و رضایت؛ نه فقط happy path.

## 2. جدول ۵۰ نمونه

ستون «الگوی قابل انتقال» یک تفسیر طراحی برای Textile ERP است، نه ادعای اینکه آن محصول دقیقاً همین قابلیت را دارد.

| # | سامانه | دسته | رفتار/معماری قابل مشاهده (منبع) | الگوی قابل انتقال به جوجو |
|---|---|---|---|---|
| ۱ | [Devin](https://devin.ai/) | کدنویسی | برنامه، ابزار shell/editor/browser و تست در loop | چرخهٔ observe→plan→act→verify در محیط محدود؛ نتیجهٔ تست ملاک است. |
| ۲ | [Claude Code](https://claude.com/product/claude-code) | کدنویسی | agent ترمینال با خواندن کد، اجرا و subagent | ورودی شفاف + ابزار کم‌امتیاز؛ دسترسی ابزار را محدود کن. |
| ۳ | [OpenAI Codex](https://openai.com/codex/) | کدنویسی | اجرای موازی taskها در sandbox ابری | جداسازی زمینهٔ هر tenant/کار؛ اجرای آزاد در Production ممنوع. |
| ۴ | [Jules](https://jules.google/) | کدنویسی | clone، برنامه، تست و ارائهٔ diff | پیش‌نمایش برنامه و شاهد قبل از اقدام؛ نتیجهٔ اجرا بازبینی شود. |
| ۵ | [GitHub Copilot coding agent](https://docs.github.com/en/copilot/concepts/agents/cloud-agent/about-cloud-agent) | کدنویسی | issue→checklist→test→PR | check points و review انسانی؛ برای JoJo سند/قاعدهٔ تصویب‌شده. |
| ۶ | [OpenHands](https://github.com/OpenHands/OpenHands) | کدنویسی | sandbox، edits و اجرای ابزار | امنیت با جداسازی محیط؛ JoJo در فاز ۱ فقط خواندن وضعیت. |
| ۷ | [SWE-agent](https://arxiv.org/abs/2405.15793) | کدنویسی | طراحی agent-computer interface | Rule Catalog باید API/پارامتر/مثال/شرط خطا صریح داشته باشد. |
| ۸ | [Replit Agent](https://replit.com/products/agent) | کدنویسی | ساخت برنامه، آزمون مرورگر، اصلاح | پذیرش با سناریوی واقعی؛ نه فقط متن پاسخ. |
| ۹ | [OpenAI Deep Research](https://openai.com/index/introducing-deep-research/) | پژوهش | برنامه‌ریزی، جست‌وجوی چرخه‌ای و cite | `UNKNOWN` + شاهد citation؛ نبود شاهد = ادعای قطعی نه. |
| ۱۰ | [Gemini Deep Research](https://gemini.google/overview/deep-research/) | پژوهش | جست‌وجوی عامل‌محور با گزارش مستند | شفافیت منشأ و محدودیت تاریخ داده. |
| ۱۱ | [Claude Research](https://www.anthropic.com/engineering/multi-agent-research-system) | پژوهش | orchestrator + subagentهای موازی | تقسیم دانش انبار/تولید در آینده؛ نه در نسخهٔ اول و نه به‌عنوان تصمیم‌گیر مالی. |
| ۱۲ | [Perplexity Deep Research](https://www.perplexity.ai/hub/blog/introducing-perplexity-deep-research) | پژوهش | جست‌وجوی چندمرحله‌ای و گزارش | بازبینی پرس‌وجو در برابر داده کهنه؛ کنارگذاشتن حدس. |
| ۱۳ | [Elicit Systematic Review](https://elicit.com/) | پژوهش | مراحل ثابت gather/screen/extract | workflow قطعیِ مرحله‌محور برای مسیر شناخته‌شده. |
| ۱۴ | [ChatGPT agent](https://openai.com/index/introducing-chatgpt-agent/) | رایانه | استفاده از مرورگر/ترمینال مجازی | interface ممکن است خطا کند؛ حقیقت از API و سند است نه اسکرین‌شات. |
| ۱۵ | [Browser Use](https://github.com/browser-use/browser-use) | رایانه | DOM/vision و کلیک/تایپ | تغییر UI را ثابت مرحله نکن؛ وضعیت از query واقعی خوانده شود. |
| ۱۶ | [Skyvern](https://github.com/skyvern-ai/skyvern) | رایانه | planner/vision در برابر تغییر layout | رباتیک UI فقط adapter؛ نه منبع قاعدهٔ کسب‌وکار. |
| ۱۷ | [Amazon Nova Act](https://github.com/aws/nova-act) | رایانه | زنجیرهٔ actionهای naturallanguage | پیش‌نیاز هر action جدا؛ stop در ابهام. |
| ۱۸ | [Fin AI Agent](https://fin.ai/) | پشتیبانی | حل چندمرحله‌ای با ابزار API | هدایت چندمرحله‌ای + ابزارهای تأییدشده؛ escalation به انسان. |
| ۱۹ | [Sierra Agent Platform](https://sierra.ai/) | پشتیبانی | planner/executor و supervisors | جدا کردن پیشنهاد از تأیید؛ سنجش صحت ابزار. |
| ۲۰ | [Decagon AI Agent](https://decagon.ai/) | پشتیبانی | «Agent Operating Procedures» | SOP دانش عملیاتی مدیر = منبع اصلی؛ نه استنتاج از نام تب. |
| ۲۱ | [Zendesk AI Agents](https://www.zendesk.com/ai-agents/) | پشتیبانی | گردش چندمرحله‌ای و اقدام در سیستم‌ها | قواعد قابل ردیابی و دسترسی حداقلی برای هر اقدام. |
| ۲۲ | [Ada](https://www.ada.cx/) | پشتیبانی | reasoning، safety check سپس execute | اعتبارسنجی قطعی در دو فاز قبل از اقدام؛ برای JoJo policy backend. |
| ۲۳ | [Gorgias AI Agent](https://www.gorgias.com/ai-agent) | پشتیبانی | confirmation-gated tool actions | `WARN` + تأیید صریح؛ همان الگوی مالک متفاوت پود. |
| ۲۴ | [Salesforce Agentforce](https://www.salesforce.com/agentforce/) | CRM | اقدام CRM و escalation انسانی | داده و مجوز شرکت؛ جوجو باید به همان tenant محدود شود. |
| ۲۵ | [ServiceNow AI Agents](https://www.servicenow.com/products/ai-agents.html) | ITSM/ERP | orchestrator میان‌بخشی | ابتدا یک عامل، بعد در صورت نیاز تخصص‌ها؛ governance و inventory ابزار. |
| ۲۶ | [Microsoft 365 Copilot Researcher/Analyst](https://www.microsoft.com/en-us/microsoft-365/blog/2025/03/25/introducing-researcher-and-analyst-in-microsoft-365-copilot/) | بهره‌وری | استدلال روی داده/فایل سازمانی | پاسخ باید به شاهد درون‌سیستمی متصل باشد. |
| ۲۷ | [UiPath Maestro](https://www.uipath.com/platform/agentic-automation) | RPA/جریان | orchestrator برای agent، robot و انسان در فرآیند طولانی | ماشین حالت/رکورد پایدار؛ نه حافظهٔ محاوره؛ مرجع آینده. |
| ۲۸ | [Moveworks](https://www.moveworks.com/) | عملیات کارکنان | اقدام چندسیستمی با سیاست‌ها و اقدام‌ها | permission-aware retrieval و commit عبر مجوز کاربر. |
| ۲۹ | [IBM watsonx Orchestrate](https://www.ibm.com/products/watsonx-orchestrate) | پلتفرم | supervisor + عامل‌های تخصصی | delegation محدود با contract؛ فقط بعضی domainها در فازهای بعد. |
| ۳۰ | [SAP Joule Agents](https://www.sap.com/products/artificial-intelligence/ai-agents.html) | ERP | agentهای تخصصی داخل کنترل‌های ERP | قواعد مالی/عملیاتی در Backend، نه در prompt؛ model فقط واسط. |
| ۳۱ | [Glean Agents](https://www.glean.com/product/ai-agents) | جست‌وجو/اقدام | reasoning با trust context سازمانی | شناخت صفحه/نقش از context واقعی؛ نه از کلیک. |
| ۳۲ | [Harvey Workflow Agents](https://www.harvey.ai/platform/workflow-agents) | حقوقی | workflow چندمرحله‌ای با checkpoint انسانی | checkpoint برای اصلاح حساس؛ `REVIEW_REQUIRED` یک وضعیت واقعی است. |
| ۳۳ | [Hebbia Matrix](https://www.hebbia.com/product) | مالی/حقوقی | تجزیه اسناد بزرگ بین subagentها | برای نسخهٔ اول over-engineered؛ اگر بعداً، با audit. |
| ۳۴ | [Rogo Felix](https://rogo.ai/felix) | مالی | دستیار تحلیلگر با ورودی ایمیل/خروجی memo | دستیار قابل‌فراخوانی از گردش‌کار؛ نه جایگزین حسابدار. |
| ۳۵ | [AlphaSense Deep Research](https://www.alpha-sense.com/) | مالی | پژوهش طولانی روی مجموعه اسناد | محدودهٔ شاهد و زمان را نشان بده؛ منبع بسته را ادعای «نیست» نکن. |
| ۳۶ | [Spellbook Associate](https://spellbook.com/associate) | حقوقی | plan, execute, self-check, adapt | بازبینی مستقل/تست؛ مدل نمی‌تواند صحت عدد را خودش تضمین کند. |
| ۳۷ | [Basis](https://www.getbasis.ai/) | حسابداری | agentهای ledger با نظارت انسانی | سند مالی append-only/reversal در Backend؛ JoJo بدون اختیار نوشتن مالی. |
| ۳۸ | [Abridge](https://www.abridge.com/ai) | سلامت | مراحل منظم ASR/استدلال/نوت | قواعد وابستگی صریح؛ پیش‌نیازها را مرحله‌ای جدا کن. |
| ۳۹ | [Hippocratic Polaris](https://hippocraticai.com/polaris/) | سلامت | agent اصلی + supervisor ایمنی | لایهٔ کنترل مستقل از مدل؛ همان `UNKNOWN`/fail-closed. |
| ۴۰ | [Microsoft Security Copilot Phishing Triage](https://learn.microsoft.com/en-us/defender-xdr/phishing-triage-agent) | امنیت | verdict با توضیح مبتنی بر شواهد | «چرا» باید از داده و rule بیاید؛ بدون شاهد، حکم قطعی نده. |
| ۴۱ | [XBOW](https://xbow.com/) | امنیت | کشف و اعتبارسنجی در sandbox | اثبات قبل از ادعا؛ آزمایش در محیط مصنوعی، هرگز روی Production. |
| ۴۲ | [Dropzone AI](https://www.dropzone.ai/) | امنیت | بررسی چندابزاری و گزارش تصمیم | diagnosis و هدایت؛ اقدام فقط از مسیر مجاز کاربر. |
| ۴۳ | [CrowdStrike Charlotte AI](https://www.crowdstrike.com/en-us/platform/charlotte-ai/) | امنیت | bounded autonomy برای triage | `ALLOW` فقط در محدودهٔ مجاز؛ نه autonomy نامحدود. |
| ۴۴ | [Resolve AI](https://resolve.ai/) | SRE | تحلیل ریشه‌ای، پیشنهاد اصلاح | «پیشنهاد» را از «تغییر» جدا نشان بده. |
| ۴۵ | [Aardvark (Codex Security)](https://openai.com/index/introducing-aardvark/) | امنیت | threat model→validate→patch proposal | پیشنهاد اصلاح با تأیید انسانی؛ نتیجهٔ ابزار ملاک است. |
| ۴۶ | [Zapier Agents](https://zapier.com/agents) | گردش‌کار | اتصال به سرویس‌های متعدد و action | adapterهای کم‌اختیار؛ هر ابزار scope/tenant/audit جدا. |
| ۴۷ | [Lindy](https://www.lindy.ai/) | دستیار | یادآوری/پیروی ایمیل‌محور | پیشنهاد فعال اما کنترل‌شده؛ rate-limit برای نویز. |
| ۴۸ | [Microsoft Dragon Copilot](https://www.microsoft.com/en-us/health-solutions/clinical-workflow/dragon-copilot) | سلامت | نوت ساختارمند از جریان کار فعلی | dock به صفحه/فرم فعلی؛ حفظ زمینه و عدم تکرار سؤال. |
| ۴۹ | [Microsoft Copilot Studio](https://learn.microsoft.com/en-us/microsoft-copilot-studio/) | پلتفرم | بلوک‌های trigger، tools، flows، channel، governance، evaluation | قالب رسمی ما: [Agent design framework](https://learn.microsoft.com/en-us/microsoft-copilot-studio/guidance/agent-design-canvas-framework). |
| ۵۰ | [Khanmigo](https://www.khanmigo.ai/) | آموزش | tutor + بازبین محاسباتی پس‌زمینه | بازبینی عددی مستقل از explainer؛ محاسبهٔ فرم‌ها را LLM انجام ندهد. |

## 3. استانداردهای استخراج‌شده و تصمیم‌های الزام‌آور برای جوجو

### 3.1 طراحی مبتنی بر نتیجه، نه دکمه

الگو: Copilot Studio «موفقیت/کاربر/خروجی» را اول تعیین می‌کند و بعد ابزار و جریان. برای جوجو نتیجه این است: «کاربر قبل از ثبت سند می‌داند چه چیزی کم است و با کمترین کلیک به اقدام صحیح می‌رسد». تعداد پیام یا بازدید صفحه معیار موفقیت نیست.

### 3.2 ساده‌ترین workflow قبل از agent

Anthropic میان workflow قطعی و agent خودمختار تفکیک می‌کند و توصیه می‌کند ساده‌ترین راه بسنده را انتخاب کنید. برای جوجو نسخهٔ اول:

- **نه** LLM آزاد برای تصمیم مجوز یا موجودی؛
- **بله** rule engine قطعی + Queryهای محدود + زبان فارسی طبیعی برای «توضیح»؛
- Model نمی‌تواند `ALLOW` بدهد اگر policy‌های backend قبول نکنند.

### 3.3 جداسازی تصمیم از پیام

الگوهای ServiceNow/Microsoft نشان می‌دهند policy، permissions، tools و approval باید بخش صریح معماری باشند. طراحی ما:

```text
Request user/session/page
  → normalize intent + page context (سؤالی/نظری/فرم فعلی)
  → deterministic facts from current tenant read model
  → policy engine: ALLOW/BLOCK/WARN/GUIDE/UNKNOWN
  → Persian message from templates (نه آزادانه)
  → existing user action on existing form with original authorization
  → observe actual saved document again
```

### 3.4 حداقل اختیار و ابزار

- ابزار جوجو در نسخهٔ اول فقط **خواندن** دامنهٔ لازم با همان نشست کاربر است؛ هیچ سرویس نوشتن اختصاصی ندارد.
- نه secret جدید، نه DB superuser، نه bypass، نه impersonation. هر access token/role از نشست فعلی می‌آید.
- «tool» نباید تابع دلخواه LLM باشد؛ endpointهای read-only مجاز با پارامتر محدود و tenant-scoped.

### 3.5 شاهد و محاسبه، نه حدس

- هر ادعای گردش به `document_id`/query/endpoint و timestamp متصل است.
- محاسبهٔ اعداد (موجودی/نیاز/کسری) در کد است، نه ذهن مدل.
- پاسخ ناتمام/تایم‌اوت = `UNKNOWN`؛ هیچ‌وقت `0`، «تمام شد» یا «قبلاً انجام شده» نتیجه نمی‌شود.
- صفحه‌ای که باز شده یا دکمه‌ای که زده شده، سند نیست.

### 3.6 نقطهٔ انسانی در جای درست

- کارهای برگشت‌ناپذیر/مالی/ایمنی‌محور checkpoint صریح دارند.
- `WARN` + تأیید برای استثناهای مجاز (مثل مالک نخ متفاوت)؛ نه confirm برای هر عمل بی‌خطر.
- کاربر می‌تواند dismiss کند و سؤال تکراری برای همان خطا/همان فرم تولید نشود.
- اگر policy طراحی هنوز تأیید نشده، جوجو فقط `GUIDE`/`REVIEW_REQUIRED` نشان می‌دهد، ادعای «غیرمجاز قطعی» نمی‌کند.

### 3.7 ارزیابی و پایش

الگوهای Microsoft و Research نشان می‌دهند evaluation و telemetry بخشی از طراحی‌اند. معیارهای پیشنهادی نسخهٔ اول:

- دقت تشخیص precondition روی golden scenarios و رد کردن false block.
- `UNKNOWN` صحیح در خطای شبکه و پاسخ نارسا.
- کلیک به صفحهٔ درست و حفظ مایعات فرم (مثل مقادیر واردشده).
- نبود پیام تکراری، نبود fallback به دستکاری داده، latency/rate limit.
- trace rule_id/code version/evidence snapshot؛ داده شخصی غیرضروری در لاگ نباشد.

### 3.8 امنیت زمینه و tenant

- retrieval و context به همان tenant/session محدود می‌شود؛ data مرجع از tenant schema خوانده می‌شود، نه از متن آزاد.
- متن گزارش/جعبه مشتری/صفحه ممکن است داده باشد نه دستور؛ prompt injection با مرز «fact vs instruction» و rule engine بی‌اثر می‌شود.
- داده حساس/credential در prompt/لاگ نیست؛ اگر LLM اختیاری اضافه شد، policy و قرارداد Viora فعلی حفظ شود (`docs/architecture/VIORA-INTELLIGENCE-CONTRACT.md:5-31`).
- در حالت آفلاین فقط قواعد محلی با timestamp/version معلوم؛ بدون ادعای تازه از سرور.

### 3.9 چه چیزی در نسخهٔ اول از این ۵۰ **کپی نمی‌کنیم**

- اجرای خودکار اصلاح/ویرایش/حذف داده؛
- multi-agent orchestration پیچیده یا agent خودتوسعه‌دهنده؛
- استنتاج وضعیت از صفحه/کلیک/متن آزاد؛
- اختیار مالی، دسترسی cross-tenant یا مخلوط‌کردن داده‌های یک شرکت با دیگری؛
- هرگونه «امتیاز سلامت» یا confidence ساختگی؛ امتیاز số باید computation مستند داشته باشد و اصلاً نباید جای شاهد را بگیرد.

## 4. نتیجه‌گیری

جوجو باید یک **سرپرست هدایتگر workflow-آگاه** باشد، نه یک agent «چت با ERP» یا operator خودکار. بهترین انتقال این ۵۰ نمونه به زمینهٔ نساجی، الگوی «مشاهدهٔ منبع حقیقت → ارزیابی قاعدهٔ صریح → توضیح کوتاه → هدایت به اقدام موجود → بازمشاهدهٔ سند» است. این الگو با اختیار مصوب `GUIDE + CONTROLLER` سازگار است: کنترل‌کننده در backend و فقط روی قواعد تأییدشده، بدون نوشتن خودکار سند/موجودی.

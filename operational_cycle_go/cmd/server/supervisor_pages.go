package main

import (
	"net/http"
	"strings"
	"time"

	"textile-operational-cycle/internal/supervisorgraph"
)

// JoJo page guides are static, source-backed orientation for the real menu
// pages. Live preconditions are evaluated separately for a graph-defined set
// of surfaces; this file must never imply that it has changed a record.
var supervisorPageGuides = map[string]supervisorPageGuide{
	"dashboard": {
		Tab: "dashboard", Title: "داشبورد",
		Purpose: "این صفحه تصویر کلی تولید، موجودی طاقه، فاکتور خروج و هزینه‌ها را نشان می‌دهد؛ برای اقدام، به تب تخصصی همان موضوع برو.",
		Steps: []string{
			"شاخص‌های تولید امروز/ماه، موجودی و مصرف ماشین‌ها را مرور کن.",
			"برای رفع هشدار یا ثبت تغییر، از تب تخصصی (سالن تولید، مصرف، خروج یا هزینه) اقدام کن.",
			"پیش از تصمیم، با دکمهٔ بروزرسانی داده را دوباره بخوان.",
		},
		Prerequisites: []string{"وجود ثبت‌های تأییدشده در تب‌های ورود نخ، چله، سالن تولید و خروج."},
		Tips:          []string{"این صفحه فقط خواندنی است و سند یا موجودی را تغییر نمی‌دهد."},
		Warnings:      []string{"خالی بودن یک شاخص به‌تنهایی خطای داده نیست؛ ممکن است هنوز سندی ثبت نشده باشد."},
		NextAction:    &supervisorNext{Tab: "salon", Label: "رفتن به سالن تولید"},
		Sources:       []string{"App.jsx:851-950", "main.go:516,1659"},
	},
	"advisor": {
		Tab: "advisor", Title: "تحلیل و مشاور هوشمند",
		Purpose: "این صفحه گزارش تحلیلی مبتنی بر داده‌های عملیاتی و پیشنهادهای اولویت‌دار را نشان می‌دهد؛ پیشنهادها تصمیم نهایی نیستند.",
		Steps: []string{
			"تحلیل را بازخوانی و اقدام‌های اولویت‌دار و دلیلشان را مرور کن.",
			"هر پیشنهاد را با سند و عدد واقعی در تب مربوط تطبیق بده.",
			"اقدام نهایی را با تأیید مدیر و از مسیر فرم موجود انجام بده.",
		},
		Prerequisites: []string{"داده‌های تولید، مصرف، ضایعات و خروج برای بازهٔ موردنظر کافی و تازه باشند."},
		Tips:          []string{"این بخش فقط پشتیبان تصمیم است؛ توقف ماشین یا سفارش مواد را خودکار اجرا نمی‌کند."},
		Warnings:      []string{"نتیجهٔ تحلیل با دادهٔ ناقص کامل نیست؛ به کیفیت داده و هشدارهای صفحه نگاه کن."},
		Sources:       []string{"App.jsx:3473-3600", "main.go:558-560,5593-5618"},
	},
	"initial": {
		Tab: "initial", Title: "اطلاعات اولیه",
		Purpose: "اینجا نام‌های پایه مثل مشتری، نوع نخ، کالا، چله‌پیچ، نورد، گره‌زن، اپراتور و هزینه تعریف یا ویرایش می‌شوند.",
		Steps: []string{
			"نوع اطلاعات را انتخاب کن و نام موردنیاز را اضافه یا اصلاح کن.",
			"نام‌های همانند/تکراری را با دقت بررسی کن؛ این نام‌ها در فرم‌ها و محاسبه‌ها به کار می‌روند.",
			"پس از تغییر، به تب فرم مبدأ برگرد و انتخاب‌گرها را تازه کن.",
		},
		Prerequisites: []string{"دسترسی منوی اطلاعات اولیه؛ نام درست برای هر مورد."},
		Tips:          []string{"اطلاعات پایه را پیش از ثبت رسیدها کامل کن تا فرم‌ها گزینهٔ درست نشان دهند."},
		Warnings:      []string{"تغییر نام‌ها ممکن است در سندهای تاریخی هم اثر بگذارد؛ قبل از تغییر، سوابق را بررسی کن."},
		Sources:       []string{"App.jsx:81-112,977-1020", "main.go:518"},
	},
	"nakh-vor": {
		Tab: "nakh-vor", Title: "ورود نخ",
		Purpose: "ثبت ورود نخ به انبار با مالک، هم‌بافت، نوع نخ و وزن؛ این سند مبنای موجودی انبار است.",
		Steps: []string{
			"هم‌بافت، وزن، مشتری (مالک) و نوع نخ را وارد کن.",
			"پس از ذخیره، رکورد را در جدول همان ضخامت/مالک ببین.",
			"برای اصلاح، ردیف را ویرایش یا حذف کن؛ اگر نخ مصرف شده، ابتدا همان خروج/تخصیص را اصلاح کن.",
		},
		Prerequisites: []string{"مشتری و نوع نخ در اطلاعات اولیه وجود داشته باشند.", "وزن باید بیشتر از صفر باشد.", "دسترسی منوی «ورود نخ»."},
		Tips:          []string{"موجودی به تفکیک مالک، هم‌بافت و نوع نخ محاسبه می‌شود."},
		Warnings:      []string{"حذف/کاهش ورود نخ اگر ماندهٔ همان کلید منفی شود، توسط سرور رد می‌شود."},
		Sources:       []string{"App.jsx:1012-1027", "main.go:1730-1818"},
	},
	"chelle": {
		Tab: "chelle", Title: "ورود چله",
		Purpose: "ثبت چلهٔ آماده از چله‌کشی: شناسنامهٔ چله، وزن، نخ، چله‌پیچ، مالک، هم‌بافت و نورد.",
		Steps: []string{
			"ابتدا خروج نخ به چله‌پیچ و خروج نورد خالی را ثبت کن.",
			"شمارهٔ یکتای چله، نخ، وزن، چله‌پیچ، مالک، هم‌بافت و نورد را وارد کن.",
			"اگر چله را ویرایش می‌کنی، وابستگی‌های نخ/تولید/گره را در نظر بگیر.",
		},
		Prerequisites: []string{"خروج باز نورد برای همان نورد و چله‌پیچ.", "نخ ارسالی کافی نزد همان چله‌پیچ/مالک/هم‌بافت/نخ.", "شماره چلهٔ تکراری نباشد."},
		Tips:          []string{"ثبت چله هم‌زمان برگشت نخ تبدیل‌شده و شناسنامهٔ تار است؛ نیازی به ورود دوبارهٔ نخ به انبار نیست.", "جوجو پیش‌نویس ثبت چلهٔ جدید را زنده بررسی می‌کند: اطلاعات پایه، شماره یکتا، خروج باز نورد و مانده نخ نزد چله‌پیچ؛ ویرایش را UNKNOWN می‌دهد."},
		Warnings:      []string{"برگشت نورد جداگانه ثبت نمی‌شود؛ از وجود چلهٔ برگشتی مشتق می‌شود."},
		NextAction:    &supervisorNext{Tab: "gere", Label: "رفتن به ثبت گره"},
		Sources:       []string{"App.jsx:1049-1084; chelle_return.go; empty_beam_return.go", "main.go:521-523,1845-1928"},
	},
	"gere": {
		Tab: "gere", Title: "گره",
		Purpose: "ثبت اتصال یک چلهٔ ثبت‌شده به ماشین؛ پس از این، چله برای تخصیص نخ و تولید روی همان ماشین در دسترس است.",
		Steps: []string{
			"از فهرست، چلهٔ قابل گره را انتخاب کن (شماره، هم‌بافت و وزن نمایش داده می‌شود).",
			"گره‌زن و شماره ماشین را وارد کن و ذخیره کن.",
			"پس از ثبت، وضعیت چلهٔ فعال روی ماشین را در تب‌های نخ سالن/سالن تولید بررسی کن.",
		},
		Prerequisites: []string{"چله وجود داشته باشد.", "چله روی ماشین دیگری فعال نباشد و سابقهٔ گره به ماشین متفاوت نداشته باشد.", "گره‌زن در اطلاعات اولیه باشد."},
		Tips:          []string{"فهرست گره فقط تعریف همان فهرست است: چلهٔ با ماشین خالی و بدون سابقهٔ گره. این به‌معنای تأیید کامل کیفی نیست.", "جوجو پیش‌نویس ثبت گرهٔ جدید را زنده بررسی می‌کند: گره‌زن، چله، ماشین، سابقه روی ماشین دیگر و تکرار همان ماشین؛ ویرایش را UNKNOWN می‌دهد."},
		Warnings:      []string{"ثبت دوباره روی همان چله/ماشین در کد فعلی جداگانه مسدود نشده؛ اگر تاریخچهٔ گره می‌خواهی، با مدیر بررسی کن."},
		NextAction:    &supervisorNext{Tab: "nakh-salon", Label: "ورود نخ سالن"},
		Sources:       []string{"App.jsx:1086-1127; gere_assignment.go", "main.go:524-525,1930-2037"},
	},
	"nakh-salon": {
		Tab: "nakh-salon", Title: "ورود نخ سالن",
		Purpose: "تخصیص نخ پود از انبار به چلهٔ فعال یک ماشین و ثبت مرجوعی آن؛ این صفحه مدیریت موجودی پود ماشین است.",
		Steps: []string{
			"چلهٔ فعال روی ماشین را انتخاب کن تا شمارهٔ ماشین پر شود.",
			"هم‌بافت پود، وزن، مالک نخ و نوع نخ را وارد کن و نوع «ورود» یا «خروج» را تعیین کن.",
			"ذخیره کن و در صورت نیاز در جدول، ردیف را اصلاح کن.",
		},
		Prerequisites: []string{"چله باید روی همان ماشین فعال باشد.", "برای ورود: موجودی انبار در ابعاد مالک/هم‌بافت/نخ کافی باشد.", "برای خروج: ماندهٔ همان پود روی ماشین/چله کافی باشد."},
		Tips:          []string{"هم‌بافت پود مستقل از هم‌بافت تار است؛ لازم نیست برابر هم‌بافت چله باشد.", "اختلاف مالک نخ با مالک چله فقط پس از تأیید صریح مجاز است.", "جوجو پیش‌نویس ثبت جدید را زنده بررسی می‌کند: چلهٔ فعال، تأیید مغایرت مالک، موجودی انبار/مرجوعی و قفل رزرو آفلاین؛ ویرایش را UNKNOWN می‌دهد."},
		Warnings:      []string{"این صفحه تخصیص پود است، نه تار؛ تار از ثبت چله و گره می‌آید.", "بخشی از پود ممکن است برای طاقه‌های آفلاین قفل باشد."},
		Sources:       []string{"App.jsx:1129-1267", "main.go:526-527,2039-2181; salon_weft_stock.go"},
	},
	"formulas": {
		Tab: "formulas", Title: "فرمول تولید ماشین‌ها",
		Purpose: "تعیین درصد پیش‌فرض تار و پود برای یک ماشین و در صورت نیاز اعمال صریح آن روی چله‌ها/طاقه‌های ثبت‌شده.",
		Steps: []string{
			"ماشین را وارد کن و درصد تار و پود را طوری وارد کن که جمعشان ۱۰۰ شود.",
			"اگر می‌خواهی روی رکوردهای قبلی هم اعمال شود، دامنهٔ apply را صریح انتخاب و تأیید کن.",
			"پس از ذخیره، اثر آن را در فرمول چله/طاقه و مصرف بررسی کن.",
		},
		Prerequisites: []string{"درصدها معتبر و جمع ۱۰۰ باشند.", "دسترسی «فرمول تولید ماشین‌ها»."},
		Tips:          []string{"هر طاقه درصد تار/پود خود را snapshot می‌کند؛ تغییر پیش‌فرض ماشین به‌تنهایی سوابق را عوض نمی‌کند.", "جوجو پیش‌نویس فرمول را زنده بررسی می‌کند: ماشین، درصدهای معتبر، جمع ۱۰۰ و دامنهٔ اعمال؛ اعمال روی سوابق همیشه هشدار بازمحاسبه می‌گیرد."},
		Warnings:      []string{"اعمال روی سوابق، مصرف و ماندهٔ محاسبه‌شده را تغییر می‌دهد و ممکن است با رزرو آفلاین تعارض کند."},
		Sources:       []string{"App.jsx:2721-2748; machine_formula.go", "main.go:543-544,2526-2633"},
	},
	"offline-salon": {
		Tab: "offline-salon", Title: "نصب اپ آفلاین سالن",
		Purpose: "نصب اپ مستقل ثبت طاقه در مرورگر، دیدن وضعیت صف آفلاین و مدیریت نشست دستگاه‌ها.",
		Steps: []string{
			"اپ را نصب یا باز کن؛ با کاربر دارای دسترسی سالن وارد شو.",
			"برای استفادهٔ قطعی، یک بار آنلاین اطلاعات مرجع و بازهٔ کد را دریافت کن.",
			"وضعیت نشست‌ها/صف را ببین و برای پایان کار، صف حل‌نشده را بررسی کن.",
		},
		Prerequisites: []string{"دسترسی منوی سالن؛ دستگاه برای بار اول باید به اینترنت متصل باشد.", "برای طاقه‌های آفلاین lease کد و رزرو پود لازم است."},
		Tips:          []string{"بستن یا توقف نشست، کد و رزرو پود را آزاد نمی‌کند.", "کد یا طاقهٔ در صف تا دریافت پذیرش سرور «ثبت‌شده» نیست."},
		Warnings:      []string{"آفلاین فقط ثبت طاقهٔ تولید (production_roll) است؛ فاکتور خروج، گره، چله و نخ آفلاین نیستند."},
		Sources:       []string{"SalonSessions.jsx; OFFLINE_SALON_PHASE1.md", "offline_salon_*.go"},
	},
	"salon": {
		Tab: "salon", Title: "سالن تولید",
		Purpose: "ثبت طاقهٔ تولید با کد یکتا، ماشین، کالا، متراژ، وزن، چله و هم‌بافت‌های تار/پود؛ اینجا برنامه مصرف تار و پود ثبت می‌شود.",
		Steps: []string{
			"ماشین را وارد کن و چلهٔ فعال/دو چلهٔ اخیر را انتخاب کن.",
			"کالا، متراژ، وزن، هم‌بافت تار و پود و درصدهای مصرف را وارد کن.",
			"فرمول ترکیب جدید را در صورت لزوم تأیید کن و سپس طاقه را ثبت کن.",
		},
		Prerequisites: []string{"چله با گره روی ماشین فعال یا دو چلهٔ اخیر همان ماشین باشد.", "تخصیص پود برای همان ماشین/چله/هم‌بافت کافی باشد.", "موجودی تار و پود کافی و فرمول معتبر/تأییدشده باشد."},
		Tips:          []string{"جوجو در همین صفحه وضعیت زنده را از اسناد می‌خواند؛ پس از رفت‌وبرگشت به تب دیگر، پیش‌نویس فرم حفظ می‌شود.", "درصد مصرف هر طاقه همراه خود سند نگه داشته می‌شود."},
		Warnings:      []string{"راهنمای زندهٔ این پایلوت برای «ویرایش طاقهٔ موجود» پشتیبانی نمی‌شود و UNKNOWN نشان می‌دهد.", "ALLOW جوجو مجوز ثبت نیست؛ اعتبارسنجی نهایی با خود فرم و سرور است."},
		Sources:       []string{"App.jsx:1809-2005", "main.go:2636-2851,4810-4970; salon_material_stock.go"},
	},
	"consumption": {
		Tab: "consumption", Title: "مصرف تار و پود و ضایعات",
		Purpose: "دیدن مانده و مصرف جاری چلهٔ فعال هر ماشین و ثبت ضایعات واقعی تار، پود، پارچه یا کناره.",
		Steps: []string{
			"ماشین/چلهٔ فعال را از فهرست انتخاب کن.",
			"نوع ضایعات، وزن، علت، توضیح و اقدام اصلاحی را وارد کن و ثبت کن.",
			"در صورت اشتباه، ردیف ضایعات را ویرایش یا حذف کن و اثر آن را در مصرف بازبینی کن.",
		},
		Prerequisites: []string{"ماشین/چله سابقهٔ معتبر داشته باشد.", "وزن بیشتر از صفر و علت غیرخالی باشد.", "ضایعات نباید از ماندهٔ تار/پود بیشتر شود."},
		Tips:          []string{"ماندهٔ نخ ضایعات نیست؛ فقط وزن فیزیکی دورریز یا پارچهٔ معیوب را ثبت کن.", "جوجو پیش‌نویس ضایعات جدید را زنده بررسی می‌کند: ماشین/چله، نوع و وزن/علت، مانده تار/پود و تعارض رزرو آفلاین؛ ویرایش را UNKNOWN می‌دهد."},
		Warnings:      []string{"ثبت/ویرایش ضایعات با ماندهٔ رزروشده برای طاقه‌های آفلاین تعارض دارد، ممکن است رد شود."},
		Sources:       []string{"App.jsx:2593-2719", "main.go:555-557,3704-3836; salon_material_stock.go"},
	},
	"yarn-out": {
		Tab: "yarn-out", Title: "خروج نخ",
		Purpose: "خروج نخ از انبار به چله‌پیچ یا مقصد دیگر و مشاهدهٔ ماندهٔ نخ ارسال‌شده نزد چله‌پیچ‌ها.",
		Steps: []string{
			"هم‌بافت، وزن خروج، مالک نخ، نوع مقصد، مقصد خروج و نوع نخ را وارد کن.",
			"برای چله‌کشی، نوع مقصد را «چله‌پیچ» و مقصد را همان چله‌پیچ انتخاب کن.",
			"ماندهٔ چله‌پیچ را در جدول پایین صفحه بررسی کن.",
		},
		Prerequisites: []string{"موجودی انبار در ابعاد مالک/هم‌بافت/نخ کافی باشد.", "مقصد و چله‌پیچ در اطلاعات اولیه باشند.", "دسترسی منوی خروج نخ."},
		Tips:          []string{"گزینه‌های هم‌بافت و نوع نخ با ورود نخ‌های ثبت‌شده فیلتر می‌شوند."},
		Warnings:      []string{"خروجی که در چلهٔ برگشتی مصرف شده، بدون اصلاح همان چله قابل حذف نیست."},
		Sources:       []string{"App.jsx:2215-2330", "main.go:528-530,2183-2263"},
	},
	"empty-beam-out": {
		Tab: "empty-beam-out", Title: "خروج نورد خالی",
		Purpose: "ثبت خارج‌شدن یک نورد خالی به نزد چله‌پیچ؛ برگشت آن از روی ثبت چلهٔ همان نورد/چله‌پیچ تشخیص داده می‌شود.",
		Steps: []string{
			"شماره نورد و چله‌پیچ را انتخاب و توضیحات را در صورت نیاز وارد کن.",
			"ذخیره کن؛ وضعیت «نزد چله‌پیچ» یا «برگشته» در فهرست نمایش داده می‌شود.",
			"برای برگشت، در تب «ورود چله» همین نورد و چله‌پیچ را انتخاب کن.",
		},
		Prerequisites: []string{"نورد و چله‌پیچ در اطلاعات اولیه باشند.", "برای همان نورد خروج باز دیگری وجود نداشته باشد."},
		Tips:          []string{"این ثبت آماری/رهگیری نورد است و اثر وزنی/مالی ندارد."},
		Warnings:      []string{"ثبت برگشت نورد جداگانه انجام نمی‌شود؛ از وجود چلهٔ برگشتی مشتق است.", "حذف خروج نورد پس از ایجاد سابقه در کد فعلی گارد جداگانه ندارد."},
		NextAction:    &supervisorNext{Tab: "chelle", Label: "رفتن به ورود چله"},
		Sources:       []string{"App.jsx:2332-2404", "main.go:533-534,2265-2382; empty_beam_return.go"},
	},
	"out-invoice": {
		Tab: "out-invoice", Title: "فاکتور خروج",
		Purpose: "ساخت جلسهٔ بارگیری، تأیید طاقه‌ها و ثبت فاکتور خروج؛ این فرایند خروج محصول را مستند می‌کند.",
		Steps: []string{
			"شمارهٔ فاکتور، مشتری، کالا و طاقه‌های موردنظر را مشخص کن.",
			"جلسهٔ بارگیری را بساز و برای اسکنر، طاقه‌ها را تأیید کن.",
			"پس از کامل‌شدن تأییدها، فاکتور خروج را نهایی ذخیره کن.",
		},
		Prerequisites: []string{"طاقه در «سالن تولید» ثبت شده باشد.", "همهٔ طاقه‌ها کالای یکسان داشته باشند و قبلاً در فاکتور/رزرو دیگری نباشند.", "جلسهٔ بارگیری فعال و منقضی‌نشده باشد."},
		Tips:          []string{"کاربر اسکنر باید به منوی فاکتور خروج دسترسی داشته باشد؛ توکن جلسه جای دسترسی کاربر را نمی‌گیرد.", "جوجو پیش‌نویس فاکتور جدید را زنده بررسی می‌کند: فیلدهای اصلی، یافت‌شدن طاقه‌ها و کالای همسان، رزرو/فاکتور قبلی و اعتبار جلسهٔ بارگیری؛ ویرایش را UNKNOWN می‌دهد."},
		Warnings:      []string{"فاکتور خروج در نسخهٔ فعلی آفلاین نیست و مستقیماً موجودی نخ/تار/پود را کم نمی‌کند.", "جلسهٔ بارگیری منقضی یا لغوشده دوباره قبول نمی‌شود."},
		Sources:       []string{"App.jsx:3004-3405", "main.go:537-539,2853-3523; loading_test.go"},
	},
	"expenses": {
		Tab: "expenses", Title: "هزینه‌ها",
		Purpose: "ثبت هزینهٔ عملیاتی و انتخاب حساب پرداختکننده؛ این هزینه‌ها هنگام بازکردن فضای مالی با بخش مالی همگام می‌شوند.",
		Steps: []string{
			"تاریخ، عنوان هزینه، ثبت‌کننده، زیرگروه، مبلغ (ریال)، حساب پرداخت و شماره سند را وارد کن.",
			"ذخیره کن و رکورد را در فهرست ببین.",
			"اگر هزینه باید اصلاح شود، پیش از تغییر/حذف با حسابدار هماهنگ کن.",
		},
		Prerequisites: []string{"عنوان هزینه و ثبت‌کننده در اطلاعات اولیه باشند.", "مبلغ بیشتر از صفر.", "حساب پرداخت از فهرست حساب‌های مالی خوانده شود."},
		Tips:          []string{"تاریخ می‌تواند جلالی یا میلادی وارد شود؛ برای سند استفادهٔ معمول همان تاریخ جلالی است."},
		Warnings:      []string{"ویرایش/حذف هزینه ممکن است projection مالی را تغییر دهد ولی سند هستهٔ مالی را به‌روز/ابطال نکند؛ بدون بازبینی حسابداری اقدام نکن."},
		Sources:       []string{"App.jsx:2356-2407", "main.go:3527-3657; operational_expense_auto_sync.go"},
	},
	"reports": {
		Tab: "reports", Title: "گزارشات",
		Purpose: "مرور گزارش‌های محاسبه‌شده دربارهٔ تولید، موجودی نخ، مصرف چله‌ها، ضایعات، فاکتور خروج و هزینه‌ها.",
		Steps: []string{
			"شاخص و جدول مربوط به سؤال خود را پیدا کن.",
			"عدد گزارش را با تب منبع (مثلاً ورود نخ، سالن تولید یا ضایعات) تطبیق بده.",
			"برای اصلاح، سند مبدأ را در تب تخصصی همان ردیف ویرایش کن، نه در گزارش.",
		},
		Prerequisites: []string{"داده‌های منبع برای بازهٔ موردنظر ثبت شده باشند.", "دسترسی به گزارش‌ها؛ بخشی از گزارش‌ها به نقش مدیر نیاز دارد."},
		Tips:          []string{"گزارش‌ها از اسناد محاسبه می‌شوند و خودشان سند را تغییر نمی‌دهند."},
		Warnings:      []string{"هشدار «هیچ موردی نیست» وقتی خواندن داده ناموفق باشد، می‌تواند گمراه‌کننده باشد؛ خطای دریافت را از خالی‌بودن داده تشخیص بده."},
		Sources:       []string{"App.jsx:3413-3470", "main.go:558-560,5593-5618"},
	},
	"v-kh-moto": {
		Tab: "v-kh-moto", Title: "ورودی/خروجی متفرقه",
		Purpose: "ثبت گردش‌های متفرقهٔ کالا: ورود/خروج به کارخانه، انتقال داخلی، ارسال تعمیرگاه و بازگشت.",
		Steps: []string{
			"نوع عملیات، نام و شماره کالا، محل مبدأ/مقصد، شخص و وضعیت را وارد کن.",
			"برای موارد موقت یا تعمیرگاه، تاریخ بازگشت را در صورت وجود وارد کن.",
			"بخش «کالاهای خارج از کارخانه» را برای پیگیری موارد باز بررسی کن.",
		},
		Prerequisites: []string{"نوع عملیات، نام و شمارهٔ کالا الزامی است.", "دسترسی منوی ورودی/خروجی متفرقه."},
		Tips:          []string{"محل‌ها از فهرست ثابت صفحه انتخاب می‌شوند؛ برای مورد خاص توضیحات بنویس."},
		Warnings:      []string{"این سند موجودی وزنی نخ/پارچه را تغییر نمی‌دهد؛ برای گردش‌های اصلی از سندهای تخصصی انبار/سالن استفاده کن."},
		Sources:       []string{"App.jsx:2092-2187", "main.go:531-532,6075-6140"},
	},
	"database": {
		Tab: "database", Title: "مدیریت دیتابیس",
		Purpose: "ابزار مدیریتی محدود برای دیدن خلاصهٔ داده‌ها، ساخت پشتیبان و بازیابی/ورود-خروج اکسل.",
		Steps: []string{
			"ابتدا خلاصه و فهرست پشتیبان‌ها را ببین.",
			"پیش از هر بازیابی/ایمپورت، پشتیبان سالم و اجازهٔ مدیر را مطمئن شو.",
			"پس از عملیات، موجودی‌ها و اسناد کلیدی را دوباره بررسی کن.",
		},
		Prerequisites: []string{"دسترسی محدود مدیریت دیتابیس (معمولاً admin).", "پشتیبان معتبر و هماهنگی/تأیید مدیر برای عملیات مخرب."},
		Tips:          []string{"جوجو در این پایلوت فقط توضیح می‌دهد و هیچ دکمهٔ پشتیبان/بازیابی/ایمپورت را خودکار اجرا نمی‌کند."},
		Warnings:      []string{"بازیابی یا ایمپورت می‌تواند دادهٔ موجود را تغییر دهد/جایگزین کند؛ در این مسیر بدون دستور مدیر اقدام نکن."},
		Sources:       []string{"App.jsx:3768-3929", "main.go:545,3867-4340"},
	},
	"machinery-services": {
		Tab: "machinery-services", Title: "خدمات ماشین‌آلات",
		Purpose: "ثبت سرویس/تعمیر ماشین همراه با نوع سرویس، قطعهٔ مصرفی، تعداد و اپراتور.",
		Steps: []string{
			"شماره/نام ماشین، تاریخ سرویس، نوع سرویس، قطعه، تعداد، اپراتور و شرح را وارد کن.",
			"قطعهٔ مصرفی را از فهرست موجودی انتخاب کن.",
			"پس از ذخیره، رکورد خدمت را در فهرست بررسی کن.",
		},
		Prerequisites: []string{"نوع سرویس و اپراتور در اطلاعات اولیه باشند.", "برای قطعه، فهرست موجودی انبار قطعات بارگذاری شده باشد."},
		Tips:          []string{"پس از ذخیره، فهرست قطعات در فرم تازه می‌شود تا موجودی به‌روز نمایش داده شود."},
		Warnings:      []string{"در این پایلوت دربارهٔ اثر خودکار ثبت سرویس بر موجودی قطعات ادعای قطعی نکن؛ سند خدمت را با فهرست قطعات تطبیق بده."},
		Sources:       []string{"App.jsx:4013-4087", "main.go:548-549"},
	},
	"spare-parts": {
		Tab: "spare-parts", Title: "موجودی انبار قطعات",
		Purpose: "نگهداری فهرست قطعات یدکی: نام، شماره، مقدار، وضعیت، تأمین‌کننده و توضیح.",
		Steps: []string{
			"نام و شمارهٔ قطعه، مقدار، وضعیت و تأمین‌کننده را وارد کن.",
			"ذخیره یا ویرایش کن و رکورد را در جدول بررسی کن.",
			"برای حذف، وابستگی‌ها و سوابق مصرف/سرویس را در نظر بگیر.",
		},
		Prerequisites: []string{"نام قطعه، مقدار و وضعیت معتبر.", "دسترسی منوی موجودی انبار قطعات."},
		Tips:          []string{"ستون‌های «مصرف شده/آخرین ماشین و اپراتور» از سوابق خدمات خوانده می‌شوند."},
		Warnings:      []string{"تغییر مقدار را با مصرف واقعی/سوابق سرویس تطبیق بده؛ این صفحه جایگزین سند خدمت نیست."},
		Sources:       []string{"App.jsx:3930-4009", "main.go:546-547,4350-4429"},
	},
	"users": {
		Tab: "users", Title: "مدیریت کاربران",
		Purpose: "مدیریت کاربران محلی عملیاتی، نقش‌ها، فعال/غیرفعال و دسترسی دستی به منوها.",
		Steps: []string{
			"کاربر جدید را با نام و رمز و نقش ثبت کن یا کاربر موجود را انتخاب کن.",
			"دسترسی منوها را بررسی و ذخیره کن.",
			"فعال/غیرفعال‌کردن یا حذف را فقط با هماهنگی مدیر انجام بده.",
		},
		Prerequisites: []string{"دسترسی منوی مدیریت کاربران (در نشست Portal این مسیر مسدود است).", "نقش درست و دسترسی‌های موردنیاز را از قبل تعیین کن."},
		Tips:          []string{"در نشست Portal، دسترسی به این بخش از مدیریت مرکزی تعیین می‌شود و requireMenu برای users مسیر Portal را رد می‌کند."},
		Warnings:      []string{"تغییر دسترسی می‌تواند بلافاصله توانایی کاربر را قطع/باز کند؛ بدون تأیید مدیر انجام نده."},
		Sources:       []string{"App.jsx:4089-4210", "main.go:551-552,4537-4809"},
	},
}

type supervisorPageGuide struct {
	Tab           string          `json:"tab"`
	Title         string          `json:"title_fa"`
	Purpose       string          `json:"purpose_fa"`
	Steps         []string        `json:"steps_fa"`
	Prerequisites []string        `json:"prerequisites_fa"`
	Tips          []string        `json:"tips_fa"`
	Warnings      []string        `json:"warnings_fa"`
	NextAction    *supervisorNext `json:"next_action,omitempty"`
	Sources       []string        `json:"sources"`
}

type supervisorPageGuideEnvelope struct {
	Success        bool                `json:"success"`
	Guide          supervisorPageGuide `json:"guide"`
	RuleSetVersion string              `json:"rule_set_version"`
	Mode           string              `json:"mode"`
	AsOf           string              `json:"as_of"`
	GraphVersion   string              `json:"graph_version,omitempty"`
	WorkflowIDs    []string            `json:"workflow_ids,omitempty"`
}

// supervisorKnowledgeSearchResponse is the response of the same page-guide
// endpoint when a non-empty q is present. It is deliberately separate from
// supervisorPageGuideEnvelope: a search asks the reviewed structural graph,
// not a tenant record or a live evaluator.
type supervisorKnowledgeSearchResponse struct {
	Success      bool                    `json:"success"`
	Mode         string                  `json:"mode"`
	Query        string                  `json:"query"`
	GraphVersion string                  `json:"graph_version"`
	Matches      []supervisorgraph.Match `json:"matches"`
}

func (a *app) supervisorPageGuide(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	// A non-empty q is knowledge search and does not need a tab. Check the
	// session for this branch before looking anything up. An empty (or
	// whitespace-only) q falls through to the unchanged tab guide behavior.
	if query := strings.TrimSpace(r.URL.Query().Get("q")); query != "" {
		session, ok := a.currentSession(r)
		if !ok {
			fail(w, http.StatusUnauthorized, "نشست شما معتبر نیست. دوباره وارد شوید.")
			return
		}
		a.supervisorKnowledgeSearch(w, session, query)
		return
	}
	tab := strings.TrimSpace(r.URL.Query().Get("tab"))
	guide, found := supervisorPageGuides[tab]
	if !found {
		fail(w, http.StatusNotFound, "راهنمای این صفحه وجود ندارد.")
		return
	}
	session, ok := a.currentSession(r)
	if !ok {
		fail(w, http.StatusUnauthorized, "نشست شما معتبر نیست. دوباره وارد شوید.")
		return
	}
	allowed, err := a.supervisorCanAccessTab(session, tab)
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !allowed {
		fail(w, http.StatusForbidden, "شما به راهنمای این صفحه دسترسی ندارید.")
		return
	}
	// mode=informational is a distinct, non-live evaluation path for the five
	// remaining tabs. It reuses this authenticated endpoint (rather than the
	// draft /evaluate route), and its builder never receives the app/session or
	// opens a tenant database. The plain guide response below is unchanged.
	mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	if mode != "" {
		if mode != supervisorInfoMode {
			fail(w, http.StatusBadRequest, "حالت درخواستی راهنمای صفحه معتبر نیست.")
			return
		}
		evaluation, supported := newSupervisorInformationalEvaluation(tab, guide)
		if !supported {
			fail(w, http.StatusNotFound, "این صفحه ارزیابی اطلاعاتی ندارد.")
			return
		}
		writeJSON(w, evaluation)
		return
	}
	envelope := supervisorPageGuideEnvelope{
		Success: true, Guide: guide, RuleSetVersion: "jojo-page-guide-0.1.0",
		Mode: "guide", AsOf: time.Now().UTC().Format(time.RFC3339),
	}
	if graph, err := supervisorgraph.Load(); err == nil {
		envelope.GraphVersion = graph.GraphVersion
		envelope.WorkflowIDs = graph.WorkflowIDsForPage(tab)
	}
	writeJSON(w, envelope)
}

// supervisorKnowledgeSearch answers a free-text Persian question from the
// reviewed structural knowledge graph only (Page/Workflow/Rule/Evaluator/Step).
// It never queries tenant documents, inventory, invoices, users or secrets. A
// Page hit is shown only when supervisorCanAccessTab grants its menu tab, so
// search cannot reveal the name of a page the session cannot open. Page nodes
// without a menu tab (login/loading/PWA surfaces) are left out for the same
// reason. Non-Page hits are generic reviewed workflow/rule/step knowledge and
// carry no tenant facts.
func (a *app) supervisorKnowledgeSearch(w http.ResponseWriter, session sessionInfo, query string) {
	graph, err := supervisorgraph.Load()
	if err != nil {
		fail(w, http.StatusInternalServerError, "دانشنامهٔ عملیاتی در دسترس نیست.")
		return
	}
	matches := graph.Search(query, supervisorgraph.MaxSearchMatches, func(node supervisorgraph.Node) bool {
		if node.Type != "Page" {
			return true
		}
		tab, _ := node.Attrs["tab"].(string)
		if tab == "" {
			return false
		}
		allowed, err := a.supervisorCanAccessTab(session, tab)
		return err == nil && allowed
	})
	writeJSON(w, supervisorKnowledgeSearchResponse{
		Success:      true,
		Mode:         "knowledge-search",
		Query:        query,
		GraphVersion: graph.GraphVersion,
		Matches:      matches,
	})
}

func (a *app) supervisorCanAccessTab(session sessionInfo, tab string) (bool, error) {
	if tab == "offline-salon" {
		if session.Portal {
			return session.MenuKeys["*"] || session.MenuKeys["salon"] || session.MenuKeys["offline-salon"], nil
		}
		allowed, err := a.userHasMenuAccess(session.UserID, session.Role, "salon")
		if err != nil || allowed {
			return allowed, err
		}
		return a.userHasMenuAccess(session.UserID, session.Role, "offline-salon")
	}
	menuKey := supervisorRequiredMenu(tab)
	if session.Portal {
		if menuKey == "users" {
			return false, nil
		}
		return session.MenuKeys["*"] || session.MenuKeys[menuKey], nil
	}
	return a.userHasMenuAccess(session.UserID, session.Role, menuKey)
}

// supervisorRequiredMenu maps a JoJo surface to the menu key the real API route
// checks. The expense API (including /api/expenses/) is guarded by reports, not
// the restricted expenses menu; waste is a surface on the consumption page.
// Every other surface keeps its own menu key, including the offline-salon
// special case handled above.
func supervisorRequiredMenu(surface string) string {
	switch surface {
	case "waste":
		return "consumption"
	case "expenses":
		return "reports"
	default:
		return surface
	}
}

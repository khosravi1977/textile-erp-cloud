import { test, expect } from '@playwright/test';
import { financialPageIds } from '../src/audit/financialIntegrity.js';
import { toGregorianDate } from '../src/documentDate.js';

// UI fixtures do not contact production. Actual PostgreSQL commit/replay/tenant
// isolation is covered separately by tests/integration/supervisor_persistence.
async function fixture(page, permissions = financialPageIds) {
  let revision = 1;
  let lastJojoQuestion = '';
  let state = { accounts: [{ id: 'test-bank', name: 'بانک آزمایشی', opening: 1000, type: 'بانک' }], incomingInvoices: [], expenses: [], movements: [], invoices: [], receivableDocs: [], payableDocs: [], ownedInventory: [] };
  const requests = [];
  await page.addInitScript(({ permissions }) => {
    if (window !== window.top) return;
    window.ERP_FINANCIAL_API = '/api';
    localStorage.setItem('financial-auth-token', 'ui-test-token');
    localStorage.setItem('financial-auth-profile', JSON.stringify({ name: 'حسابرس آزمایشی', permissions, portalLinked: true, portalRole: 'accountant' }));
  }, { permissions });
  await page.route('**/api/**', async route => {
    const request = route.request(), url = new URL(request.url());
    requests.push({ path: url.pathname, method: request.method() });
    let data = { rows: [], transactions: [], recipients: [], accounts: [], periods: [], vouchers: [], trialBalance: [], generalLedger: [] };
    if (url.pathname === '/api/workspace') {
      if (request.method() === 'PUT') { state = request.postDataJSON().state; revision++; }
      data = { state, revision };
    }
    if (url.pathname === '/api/supervisor/report') data = { revision, checkedAt: new Date().toISOString(), complete: true, findings: [], checked: 1, coverage: ['آزمون نمایشی'], backgroundCheckedAt: new Date().toISOString() };
    if (url.pathname === '/api/supervisor/preview') data = { revision, approval: 'fixture-approval', lines: [{ accountName: 'موجودی نخ', party: '', debit: 200, credit: 0 }, { accountName: 'بدهی فروشنده', party: 'فروشنده آزمایشی', debit: 0, credit: 200 }], findings: [] };
    if (url.pathname === '/api/supervisor/commit') { state = request.postDataJSON().state; revision++; data = { state, revision }; }
    if (url.pathname === '/api/jojo-finance/ask') {
      lastJojoQuestion = request.postDataJSON().question || '';
      if (lastJojoQuestion.includes('دیرهنگام')) await new Promise(resolve => setTimeout(resolve, 700));
      data = {
        success: true, mode: 'provider', model: 'fixture-finance-team', answer_fa: 'پاسخ آزمایشی مدیر حسابداری برای بررسی نقدینگی.',
        explanation_fa: 'توضیح آزمایشی Viora دربارهٔ نقدینگی؛ فقط بازنویسی.',
        key_findings_fa: ['نکته آزمایشی شواهد'], warnings_fa: ['هشدار آزمایشی بررسی'], needs_more_data_fa: ['داده آزمایشی تکمیلی'],
        suggested_questions_fa: ['سؤال بعدی آزمایشی'], confidence: 'medium', revision, as_of: new Date().toISOString(),
        trusted_facts_fa: ['شاهد قطعی آزمایشی سرور'],
        findings: [{ id: 'fixture:1', severity: 'warning', category: 'آزمون', title: 'تذکر آزمایشی حسابرس داخلی', detail: 'شرح آزمایشی', page: 'dashboard', reference: 'fixture' }],
        team: [{ id: 'chief_accountant', role_fa: 'مدیر حسابداری', scope_fa: 'آزمون' }],
      };
      if (lastJojoQuestion.includes('وصول‌نشده')) {
        data = {
          success: true, mode: 'local', model: 'fixture-finance-team',
          answer_fa: '۲ چک دریافتنی با وضعیت باز (وصول‌نشده) ثبت شده و جمع مبلغ آن‌ها 1700 ریال است.',
          warnings_fa: ['این فهرست بر پایهٔ وضعیت ثبت‌شدهٔ اسناد مالی است؛ استعلام بانک یا تضمین وصول نیست.'],
          needs_more_data_fa: ['وضعیت روز چک‌ها از درگاه بانک یا تأیید وصول'],
          suggested_questions_fa: ['وضعیت نقدینگی چطور است؟'], confidence: 'medium', revision, as_of: new Date().toISOString(),
          trusted_facts_fa: ['تعداد چک‌های دریافتنی باز: 2', 'جمع مبلغ چک‌های دریافتنی باز: 1700 ریال'],
          findings: [], team: [{ id: 'chief_accountant', role_fa: 'مدیر حسابداری', scope_fa: 'آزمون' }],
          lookup: {
            kind: 'open_receivable_cheques', title_fa: 'چک‌های دریافتنی باز (وصول‌نشده)',
            total_count: 2, total_amount: 1700, truncated: false,
            items: [
              { reference: '101', party: 'طرف حساب آزمایشی', amount: 500, due_date_label: '1404/12/11', status: 'باز (وصول‌نشده)', detail: 'بانک: ملت' },
              { reference: '100', party: 'طرف حساب دیگر', amount: 1200, due_date_label: '1404/12/14', status: 'باز (وصول‌نشده)' },
            ],
            note_fa: 'فقط اسناد دریافتنی با وضعیت ثبت‌شدهٔ «open» (باز) در این فهرست هستند؛ این فهرست استعلام بانکی نیست.',
          },
        };
      }
    }
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(data) });
  });
  return { requests, state: () => state, lastJojoQuestion: () => lastJojoQuestion };
}

test('every permitted finance tab renders without a JavaScript crash', async ({ page }) => {
  const failures = [];
  page.on('pageerror', error => failures.push(error.message));
  await fixture(page);
  for (const id of financialPageIds) {
    await page.goto('/?page=' + id);
    await expect(page.locator('aside')).toBeVisible();
    await expect(page.locator('main')).toBeVisible();
    await expect(page.locator('main')).not.toBeEmpty();
    expect(failures, 'page ' + id).toEqual([]);
  }
});

test('report cash and cheque totals align in filtered table, print and Excel', async ({ page }) => {
  const mock = await fixture(page);
  mock.state().invoices.push(...[1000, 2000].map((total, i) => ({ id: `report-${i}`, number: `R-${i}`, customer: i ? 'شخص دوم' : 'شخص اول', date: '1405/06/24', item: 'پارچه آزمایشی', total, payments: [], paymentTerms: { cashPercent: 20, checkPercent: 80, checkMonths: 1 } })));
  await page.goto('/?page=reports');
  const table = page.locator('table').filter({ has: page.getByRole('columnheader', { name: 'نقد طبق قرار', exact: true }) });
  const verify = async (target, cash, cheque) => {
    const headings = await target.locator('thead th').allTextContents();
    const cells = target.locator('tfoot td');
    const normalized = value => value.replace(/[۰-۹]/g, d => String('۰۱۲۳۴۵۶۷۸۹'.indexOf(d))).replace(/[,٬\s]/g, '');
    expect(normalized(await cells.nth(headings.indexOf('نقد طبق قرار')).innerText())).toBe(String(cash));
    expect(normalized(await cells.nth(headings.indexOf('چک طبق قرار')).innerText())).toBe(String(cheque));
    await expect(cells.last()).toBeEmpty();
  };
  await verify(table, 600, 2400);
  await page.locator('select').filter({ has: page.locator('option[value="all"]', { hasText: 'همه مشتريان' }) }).selectOption({ label: 'شخص اول' });
  await verify(table, 200, 800);
  await page.context().addInitScript(() => { window.print = () => {}; });
  const popupPromise = page.waitForEvent('popup');
  await page.getByRole('button', { name: 'چاپ ريز گزارش', exact: true }).click();
  const popup = await popupPromise;
  await verify(popup.locator('table'), 200, 800);
  await popup.screenshot({ path: 'test-results/report-payment-totals.png', fullPage: true });
  const downloadPromise = page.waitForEvent('download');
  await page.getByRole('button', { name: 'خروجی اکسل', exact: true }).click();
  const download = await downloadPromise;
  const stream = await download.createReadStream();
  let xml = '';
  for await (const chunk of stream) xml += chunk.toString();
  const lastRow = [...xml.matchAll(/<Row>(.*?)<\/Row>/g)].at(-1)[1];
  const values = [...lastRow.matchAll(/<Data[^>]*>(.*?)<\/Data>/g)].map(match => match[1]);
  expect(values[11]).toBe('200');
  expect(values[12]).toBe('800');
  expect(values[13]).toBe('');
  expect(mock.requests.filter(request => request.method !== 'GET')).toHaveLength(0);
});

test('incoming form uses Persian date, previews without write, then saves exact reviewed invoice', async ({ page }) => {
  const mock = await fixture(page);
  await page.goto('/?page=incomingInvoices');
  await page.getByPlaceholder('انتخاب یا درج شخص').fill('فروشنده آزمایشی');
  await page.getByPlaceholder('انتخاب یا درج نوع نخ').fill('نخ آزمایشی');
  await page.getByPlaceholder('مقدار', { exact: true }).fill('2');
  await page.getByPlaceholder('نرخ واحد', { exact: true }).fill('100');
  const date = page.locator('form input').first();
  await expect(date).not.toHaveAttribute('type', 'date');
  await date.fill('1405/06/10');
  await expect(date).toHaveValue('1405/06/10');
  await page.getByRole('button', { name: 'بررسی ناظر مالی و نمایش اثر ثبت' }).click();
  await expect(page.getByText('اثر خالص ثبت پیشنهادی — هنوز ذخیره نشده است')).toBeVisible();
  expect(mock.state().incomingInvoices).toHaveLength(0);
  expect(mock.requests.filter(x => x.method === 'PUT')).toHaveLength(0);
  await page.screenshot({ path: 'test-results/incoming-review.png', fullPage: true });
  await page.getByRole('button', { name: 'تأیید نهایی و ثبت روی سرور' }).click();
  await expect(page.getByRole('status')).toContainText('ثبت نهایی و اعمال سند حسابداری روی سرور انجام شد');
  expect(mock.state().incomingInvoices).toHaveLength(1);
  expect(mock.state().ownedInventory).toHaveLength(1);
  expect(mock.state().incomingInvoices[0].payments[0].type).toBe('credit');
  await page.reload();
  await expect(page.getByRole('cell', { name: 'فروشنده آزمایشی', exact: true })).toBeVisible();
});

test('unavailable supervisor never reports financial health', async ({ page }) => {
  await fixture(page);
  await page.route('**/api/supervisor/report', route => route.fulfill({ status: 503, contentType: 'application/json', body: JSON.stringify({ error: 'ارتباط آزمایشی قطع است' }) }));
  await page.goto('/?page=financialSupervisor');
  await expect(page.getByRole('status')).toContainText('ارتباط آزمایشی قطع است');
  await expect(page.getByText('در کنترل‌های اجراشده مغایرت قطعی پیدا نشد.')).toHaveCount(0);
});

test('expense create edit and delete keep one linked bank movement and retain document trace', async ({ page }) => {
  const mock = await fixture(page);
  page.on('dialog', dialog => dialog.accept());
  await page.goto('/?page=costs');
  const form = page.locator('form').first();
  await form.locator('select').nth(0).selectOption({ index: 1 });
  await form.locator('select').nth(1).selectOption({ index: 1 });
  await form.getByPlaceholder('مبلغ', { exact: true }).fill('100');
  await form.getByPlaceholder('شناسه سند هزینه').fill('TEST-EXP-42');
  await form.getByRole('button', { name: 'ثبت هزينه', exact: true }).click();
  await expect.poll(() => mock.state().expenses.length).toBe(1);
  const id = mock.state().expenses[0].id;
  expect(mock.state().movements.filter(x => x.sourceExpense === id)).toHaveLength(1);
  expect(mock.state().movements[0].amount).toBe(100);
  await page.reload();
  await expect(page.getByRole('cell', { name: 'TEST-EXP-42', exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'ویرایش', exact: true }).click();
  await form.getByPlaceholder('مبلغ', { exact: true }).fill('150');
  await form.getByRole('button', { name: 'ذخيره ويرايش', exact: true }).click();
  await expect.poll(() => mock.state().expenses[0]?.amount).toBe(150);
  expect(mock.state().movements.filter(x => x.sourceExpense === id)).toHaveLength(1);
  expect(mock.state().movements[0].amount).toBe(150);
  await page.getByRole('button', { name: 'حذف', exact: true }).click();
  await expect.poll(() => mock.state().expenses.length).toBe(0);
  expect(mock.state().movements.filter(x => x.sourceExpense === id)).toHaveLength(0);
});

test('JoJo finance guide appears on every permitted tab and opens the current page guide', async ({ page }) => {
  const failures = [];
  page.on('pageerror', error => failures.push(error.message));
  const mock = await fixture(page);
  for (const id of financialPageIds) {
    await page.goto('/?page=' + id);
    await expect(page.getByRole('button', { name: /جوجو، راهنمای مالی/ }), 'avatar on ' + id).toBeVisible();
  }
  expect(failures).toEqual([]);
  await page.goto('/?page=invoices');
  await page.getByRole('button', { name: /جوجو، راهنمای مالی/ }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole('heading', { name: 'فاکتور مالی', exact: true })).toBeVisible();
  await expect(dialog).toContainText('هیچ رکوردی را ثبت، حذف یا اصلاح نمی‌کند');
  await page.getByRole('button', { name: 'بستن راهنمای جوجو' }).click();
  await expect(dialog).toHaveCount(0);
  expect(mock.requests.some(request => request.path.includes('jojo'))).toBe(false);
});

test('JoJo finance guide stays hidden when the current page is not permitted', async ({ page }) => {
  await fixture(page, []);
  await page.goto('/?page=dashboard');
  await expect(page.getByRole('button', { name: /جوجو، راهنمای مالی/ })).toHaveCount(0);
  await expect(page.getByRole('dialog')).toHaveCount(0);
});

test('finance JoJo asks the read-only team endpoint and shows grounded findings', async ({ page }) => {
  const mock = await fixture(page);
  await page.goto('/?page=dashboard');
  await page.getByRole('button', { name: /جوجو، راهنمای مالی/ }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByLabel('سؤال خود را از مدیر حسابداری بپرس').fill('وضعیت نقدینگی چطور است؟');
  await dialog.getByRole('button', { name: 'بپرس', exact: true }).click();
  await expect(dialog.getByText('پاسخ آزمایشی مدیر حسابداری برای بررسی نقدینگی.')).toBeVisible();
  await expect(dialog).toContainText('پاسخ قطعی سرور + توضیح Viora');
  await expect(dialog).toContainText('توضیح تکمیلی Viora — غیرقطعی');
  await expect(dialog).toContainText('توضیح آزمایشی Viora دربارهٔ نقدینگی؛ فقط بازنویسی.');
  await expect(dialog).toContainText('شاهد قطعی آزمایشی سرور');
  await expect(dialog).toContainText('تذکر آزمایشی حسابرس داخلی');
  await expect(dialog).toContainText('نسخهٔ دفتر: 1');
  expect(mock.lastJojoQuestion()).toContain('نقدینگی');
  expect(mock.requests).toContainEqual({ path: '/api/jojo-finance/ask', method: 'POST' });
});

test('finance JoJo ignores a late answer after the guide page changes', async ({ page }) => {
  await fixture(page);
  await page.goto('/?page=dashboard');
  await page.getByRole('button', { name: /جوجو، راهنمای مالی/ }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByLabel('سؤال خود را از مدیر حسابداری بپرس').fill('سؤال دیرهنگام دربارهٔ نقدینگی');
  await dialog.getByRole('button', { name: 'بپرس', exact: true }).click();
  await dialog.getByRole('button', { name: /رفتن به ناظر مالی/ }).click();
  await page.waitForTimeout(1200);
  await page.getByRole('button', { name: /جوجو، راهنمای مالی/ }).click();
  const nextDialog = page.getByRole('dialog');
  await expect(nextDialog).toBeVisible();
  await expect(nextDialog).not.toContainText('پاسخ آزمایشی مدیر حسابداری برای بررسی نقدینگی.');
  await expect(nextDialog).not.toContainText('توضیح تکمیلی Viora');
});

test('finance JoJo renders a structured open-cheque list from a named query', async ({ page }) => {
  await fixture(page);
  await page.goto('/?page=dashboard');
  await page.getByRole('button', { name: /جوجو، راهنمای مالی/ }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByLabel('سؤال خود را از مدیر حسابداری بپرس').fill('چک‌های وصول‌نشده را لیست کن');
  await dialog.getByRole('button', { name: 'بپرس', exact: true }).click();
  await expect(dialog).toContainText('چک‌های دریافتنی باز (وصول‌نشده)');
  await expect(dialog).toContainText('شمارهٔ چک: 101');
  await expect(dialog).toContainText('طرف حساب آزمایشی');
  await expect(dialog).toContainText('۵۰۰ ریال');
  await expect(dialog).toContainText('سررسید: 1404/12/11');
  await expect(dialog).toContainText('این فهرست استعلام بانکی نیست.');
});

test('clicking the unassigned balance fills an empty settlement amount without saving', async ({ page }) => {
  const mock = await fixture(page);
  const row = { id_f_khor: 'op-test-1', shom_f_khor: 'OP-TEST-1', tarikh_f_khor: '1405/10/05', mosh_f_khor: 'مشتری آزمایشی', kala_name: 'پارچه آزمایشی', metr_salon: 1, w_salon: 2 };
  await page.route('**/api/operational/out-invoices**', route => route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ rows: [row] }) }));
  await page.goto('/?page=invoices');
  await expect(page.getByRole('heading', { name: /ثبت و تعيين تکليف فاکتور/ })).toBeVisible();
  const balances = page.getByRole('button', { name: /مانده تعيين نشده/ });
  let amounts = page.getByPlaceholder('مبلغ', { exact: true });
  await expect(balances).toContainText('۵۰۰٬۰۰۰ ریال');
  await expect(amounts).toHaveValue('');

  await balances.click();
  await expect(amounts).toHaveValue('500000');
  await expect(amounts).toBeFocused();
  await expect(amounts).toHaveAttribute('id', /^settlement-amount-/);
  await expect(balances).toBeDisabled();
  await expect(balances).toContainText('۰ ریال');

  await amounts.fill('100000');
  await expect(balances).toBeEnabled();
  await expect(balances).toContainText('۴۰۰٬۰۰۰ ریال');
  await balances.click();
  amounts = page.getByPlaceholder('مبلغ', { exact: true });
  await expect(amounts).toHaveCount(2);
  await expect(amounts.nth(1)).toHaveValue('400000');
  await expect(amounts.nth(1)).toBeFocused();
  await expect(balances).toBeDisabled();
  expect(mock.requests.filter(request => request.method !== 'GET')).toHaveLength(0);
});

test('floating Windows Calculator shortcut uses the registered ms-calculator protocol', async ({ page }) => {
  await fixture(page);
  await page.goto('/?page=dashboard');
  const shortcut = page.getByRole('link', { name: 'بازکردن ماشین حساب ویندوز' });
  await expect(shortcut).toBeVisible();
  await expect(shortcut).toHaveAttribute('href', 'ms-calculator:');
  await expect(shortcut).toHaveAttribute('title', 'بازکردن ماشین حساب ویندوز');
  await page.screenshot({ path: 'test-results/floating-calculator.png', fullPage: true });
  await page.goto('/?page=invoices');
  await expect(shortcut).toBeVisible();
});

test('settling a delayed invoice keeps its original document date on invoice and cash receipt', async ({ page }) => {
  const mock = await fixture(page);
  const sourceDate = '1405/09/15';
  const row = { id_f_khor: 'op-old-1', shom_f_khor: 'OP-OLD-1', tarikh_f_khor: sourceDate, mosh_f_khor: 'مشتری آزمایشی', kala_name: 'پارچه آزمایشی', metr_salon: 1, w_salon: 2 };
  await page.route('**/api/operational/out-invoices**', route => route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ rows: [row] }) }));
  await page.goto('/?page=invoices');
  await expect(page.getByRole('heading', { name: /ثبت و تعيين تکليف فاکتور/ })).toBeVisible();
  await page.locator('select').filter({ has: page.locator('option[value="cash"]') }).selectOption('cash');
  await page.locator('select').filter({ has: page.locator('option[value="test-bank"]') }).selectOption('test-bank');
  await page.getByRole('button', { name: /مانده تعيين نشده/ }).click();
  await page.getByRole('button', { name: 'ثبت فاکتور و اعمال اسناد، بانک و انبار مالکي' }).click();
  await expect.poll(() => mock.state().invoices.length).toBe(1);
  const state = mock.state();
  expect(state.invoices[0].date).toBe(toGregorianDate(sourceDate));
  expect(state.invoices[0].operationalDate).toBe(sourceDate);
  expect(state.invoices[0].date).not.toBe(new Date().toISOString().slice(0, 10));
  expect(state.movements[0].date).toBe(state.invoices[0].date);
  expect(state.movements[0].transactionType).toBe('customer_receipt');
});

test('an operational incoming invoice is prefilled with its original document date', async ({ page }) => {
  await fixture(page);
  await page.route('**/api/operational/yarn-incoming**', route => route.fulfill({
    status: 200,
    contentType: 'application/json',
    body: JSON.stringify({ rows: [{ id: 'yin-old-1', date: '1405/09/15', customer_name: 'فروشنده آزمایشی', yarn_name: 'نخ آزمایشی', weight: 2, doc_no: 'YIN-OLD-1' }] }),
  }));
  await page.goto('/?page=incomingInvoices');
  await page.getByRole('button', { name: /ورود نخ: نخ آزمایشی/ }).click();
  await expect(page.locator('form').first().locator('input').first()).toHaveValue('1405/09/15');
});

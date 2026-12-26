import { test, expect } from '@playwright/test';
import { financialPageIds } from '../src/audit/financialIntegrity.js';
import { toGregorianDate } from '../src/documentDate.js';

// UI fixtures do not contact production. Actual PostgreSQL commit/replay/tenant
// isolation is covered separately by tests/integration/supervisor_persistence.
async function fixture(page, permissions = financialPageIds) {
  let revision = 1;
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
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(data) });
  });
  return { requests, state: () => state };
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

test('JoJo accounting manager appears on every permitted tab and opens the control view', async ({ page }) => {
  const failures = [];
  page.on('pageerror', error => failures.push(error.message));
  const mock = await fixture(page);
  for (const id of financialPageIds) {
    await page.goto('/?page=' + id);
    await expect(page.getByRole('button', { name: /جوجو، مدیر تیم حسابداری/ }), 'avatar on ' + id).toBeVisible();
  }
  expect(failures).toEqual([]);
  await page.goto('/?page=invoices');
  await page.getByRole('button', { name: /جوجو، مدیر تیم حسابداری/ }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole('heading', { name: 'فاکتور مالی', exact: true })).toBeVisible();
  await expect(dialog).toContainText('نقش جوجو');
  await expect(dialog).toContainText('هیچ سندی را ثبت، تأیید، اصلاح یا حذف نمی‌کند');
  await expect(dialog).toContainText('کنترل‌های مدیر تیم حسابداری');
  await expect(dialog).toContainText('در محدودهٔ بررسی‌شده، یافته‌ای ثبت نشد');
  await expect(dialog.getByLabel('سؤال خود را از مدیر حسابداری بپرس')).toHaveCount(0);
  await page.getByRole('button', { name: 'بستن پنل مدیر تیم حسابداری' }).click();
  await expect(dialog).toHaveCount(0);
  expect(mock.requests.some(request => request.path.includes('jojo'))).toBe(false);
});

test('JoJo accounting manager stays hidden when the current page is not permitted', async ({ page }) => {
  await fixture(page, []);
  await page.goto('/?page=dashboard');
  await expect(page.getByRole('button', { name: /جوجو، مدیر تیم حسابداری/ })).toHaveCount(0);
  await expect(page.getByRole('dialog')).toHaveCount(0);
});

test('JoJo accounting manager shows live supervisor control findings without a question box', async ({ page }) => {
  const mock = await fixture(page);
  let reportRequests = 0;
  await page.route('**/api/supervisor/report', (route) => {
    reportRequests += 1;
    return route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        revision: 1, checkedAt: '2026-12-27T00:00:00Z', complete: true, checked: 3,
        coverage: ['تطبیق دفتر ذخیره‌شده با اسناد مالی'],
        backgroundCheckedAt: '2026-12-27T00:00:00Z',
        findings: [{ id: 'ledger:1', severity: 'critical', category: 'تراز', title: 'مغایرت آزمایشی در تراز', detail: 'شرح آزمایشی', page: 'accounting', reference: 'ledger' }],
      }),
    });
  });
  await page.goto('/?page=dashboard');
  await page.getByRole('button', { name: /جوجو، مدیر تیم حسابداری/ }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toContainText('کنترل‌های مدیر تیم حسابداری');
  await expect(dialog).toContainText('نیازمند رسیدگی فوری');
  await expect(dialog).toContainText('مغایرت آزمایشی در تراز');
  await expect(dialog).toContainText('محدودهٔ بررسی');
  await expect(dialog).toContainText('نسخهٔ دفتر: 1');
  await expect(dialog.getByLabel('سؤال خود را از مدیر حسابداری بپرس')).toHaveCount(0);
  await expect(dialog.getByRole('button', { name: 'بپرس', exact: true })).toHaveCount(0);
  expect(reportRequests).toBe(1);
  expect(mock.requests.some(request => request.path.includes('jojo'))).toBe(false);
});

test('JoJo accounting manager reports unknown when supervisor coverage is incomplete', async ({ page }) => {
  await fixture(page);
  await page.route('**/api/supervisor/report', route => route.fulfill({
    status: 200,
    contentType: 'application/json',
    body: JSON.stringify({ revision: 1, checkedAt: '2026-12-27T00:00:00Z', complete: false, checked: 2, coverage: ['پوشش آزمایشی ناقص'], findings: [] }),
  }));
  await page.goto('/?page=dashboard');
  await page.getByRole('button', { name: /جوجو، مدیر تیم حسابداری/ }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toContainText('نامعلوم — پوشش کنترل کامل نیست');
  await expect(dialog).toContainText('نتیجه را «سالم» تفسیر نکن');
});

test('JoJo accounting manager does not claim safety when the supervisor report is unavailable', async ({ page }) => {
  await fixture(page);
  await page.route('**/api/supervisor/report', route => route.fulfill({ status: 503, contentType: 'application/json', body: JSON.stringify({ error: 'ارتباط آزمایشی قطع است' }) }));
  await page.goto('/?page=dashboard');
  await page.getByRole('button', { name: /جوجو، مدیر تیم حسابداری/ }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toContainText('گزارش ناظر مالی اکنون در دسترس نیست؛ وضعیت کنترل قابل تأیید نیست.');
  await expect(dialog).toContainText('نامعلوم — گزارش در دسترس نیست');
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
  await expect(page.getByRole('button', { name: /تسویه کامل/ })).toBeDisabled();
  await expect(page.getByRole('button', { name: /تسویه کامل/ })).toContainText('۰ ریال');

  await amounts.fill('100000');
  await expect(balances).toBeEnabled();
  await expect(balances).toContainText('۴۰۰٬۰۰۰ ریال');
  await balances.click();
  amounts = page.getByPlaceholder('مبلغ', { exact: true });
  await expect(amounts).toHaveCount(2);
  await expect(amounts.nth(1)).toHaveValue('400000');
  await expect(amounts.nth(1)).toBeFocused();
  await expect(page.getByRole('button', { name: /تسویه کامل/ })).toBeDisabled();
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

test('customer overpayment is accepted and shown as a credit balance', async ({ page }) => {
  const mock = await fixture(page);
  const row = { id_f_khor: 'op-over-1', shom_f_khor: 'OP-OVER-1', tarikh_f_khor: '1405/10/05', mosh_f_khor: 'مشتری آزمایشی', kala_name: 'پارچه آزمایشی', metr_salon: 1, w_salon: 2 };
  await page.route('**/api/operational/out-invoices**', route => route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ rows: [row] }) }));
  await page.goto('/?page=invoices');
  await expect(page.getByRole('heading', { name: /ثبت و تعيين تکليف فاکتور/ })).toBeVisible();
  await page.locator('select').filter({ has: page.locator('option[value="cash"]') }).selectOption('cash');
  await page.locator('select').filter({ has: page.locator('option[value="test-bank"]') }).selectOption('test-bank');
  await page.getByPlaceholder('مبلغ', { exact: true }).fill('600000');
  await page.getByRole('button', { name: 'ثبت فاکتور و اعمال اسناد، بانک و انبار مالکي' }).click();
  await expect.poll(() => mock.state().invoices.length).toBe(1);
  const state = mock.state();
  expect(state.invoices[0].total).toBe(500000);
  expect(state.invoices[0].payments[0].amount).toBe(600000);
  expect(state.movements[0].amount).toBe(600000);
  await expect(page.getByText(/بستانکار ۱۰۰٬۰۰۰/)).toBeVisible();
});

test('payment plan nets customer credit against other invoices', async ({ page }) => {
  const mock = await fixture(page);
  mock.state().invoices.push(
    { id: 'credit-plan-1', number: 'CP-1', customer: 'مشتری آزمایشی', date: '1405/10/01', item: 'پارچه', total: 100000, payments: [{ id: 'cp-pay', type: 'cash', amount: 120000 }], paymentTerms: { cashPercent: 30, checkPercent: 70, checkMonths: 3 } },
    { id: 'credit-plan-2', number: 'CP-2', customer: 'مشتری آزمایشی', date: '1405/10/02', item: 'پارچه', total: 500000, payments: [], paymentTerms: { cashPercent: 30, checkPercent: 70, checkMonths: 3 } },
  );
  await page.goto('/?page=dashboard');
  const card = page.locator('h3').filter({ hasText: 'برنامه پرداخت بدهي مشتريان طبق قرار' }).locator('..');
  await expect(card).toContainText('مشتری آزمایشی');
  const normalized = (await card.innerText()).replace(/[۰-۹]/g, digit => String('۰۱۲۳۴۵۶۷۸۹'.indexOf(digit))).replace(/[,٬\s]/g, '');
  expect(normalized).toContain('480000');
  expect(normalized).toContain('144000');
  expect(normalized).toContain('336000');
});

import test from 'node:test';
import assert from 'node:assert/strict';
import { balanceColumns, bankMovementSides, buildPartyLedgerSummary, journalDisplayRows, normalizeDebitCredit, partyBalancesDisplayRows, partySummaryDisplayRows, trialBalanceDisplayRows } from './financialReports.js';

const sample = {
  openingBalances: [{ customer: 'A', date: '2026-03-21', type: 'receivable', amount: 500 }],
  invoices: [{ customer: 'A', number: '1', date: '2026-04-01', total: 1000, payments: [{ type: 'cash', amount: 400 }] }],
  incomingInvoices: [{ customer: 'A', id: 'I1', date: '2026-04-05', amount: 300, payments: [] }],
  movements: [{ transactionType: 'customer_receipt', direction: 'in', customer: 'A', payer: 'A', date: '2026-04-10', amount: 100 }],
};

test('signed balances become positive debit/credit sides with an explicit nature', () => {
  assert.deepEqual(balanceColumns(1250), { debit: 1250, credit: 0, nature: 'بدهکار' });
  assert.deepEqual(balanceColumns(-1250), { debit: 0, credit: 1250, nature: 'بستانکار' });
  assert.deepEqual(balanceColumns(0), { debit: 0, credit: 0, nature: 'تسویه' });
});

test('negative ledger lines move to the opposite side instead of displaying as a negative amount', () => {
  assert.deepEqual(normalizeDebitCredit(-50, 0), { debit: 0, credit: 50 });
  assert.deepEqual(normalizeDebitCredit(0, -30), { debit: 30, credit: 0 });
  assert.deepEqual(normalizeDebitCredit(100, 100), { debit: 100, credit: 100 });
});

test('party ledger summary reports opening, turnover, closing, and debit/credit sides', () => {
  const all = buildPartyLedgerSummary(sample, ['A']);
  assert.equal(all.length, 1);
  assert.equal(all[0].opening, 0);
  assert.equal(all[0].turnoverDebit, 1500);
  assert.equal(all[0].turnoverCredit, 800);
  assert.equal(all[0].closing, 700);
  assert.equal(all[0].closingDebit, 700);
  assert.equal(all[0].closingCredit, 0);
  assert.equal(all[0].nature, 'بدهکار');
  const period = buildPartyLedgerSummary(sample, ['A'], { fromDate: '2026-04-01', toDate: '2026-04-30' })[0];
  assert.equal(period.openingDebit, 500);
  assert.equal(period.openingCredit, 0);
  assert.equal(period.turnoverDebit, 1000);
  assert.equal(period.turnoverCredit, 800);
  assert.equal(period.closingDebit, 700);
  assert.equal(period.closingCredit, 0);
});

test('overpayment and supplier credit remain positive credit balances', () => {
  const result = buildPartyLedgerSummary({
    invoices: [{ customer: 'A', total: 1000, payments: [{ type: 'cash', amount: 1200 }] }],
    incomingInvoices: [{ customer: 'B', id: 'I1', amount: 500, payments: [] }],
  }, ['A', 'B']);
  const customer = result.find(row => row.party === 'A');
  const supplier = result.find(row => row.party === 'B');
  assert.equal(customer.closing, -200);
  assert.equal(customer.closingDebit, 0);
  assert.equal(customer.closingCredit, 200);
  assert.equal(customer.nature, 'بستانکار');
  assert.equal(supplier.closing, -500);
  assert.equal(supplier.closingCredit, 500);
  assert.equal(supplier.nature, 'بستانکار');
});

test('summary display uses positive amount columns and empty cells for nil sides', () => {
  const [row] = partySummaryDisplayRows(buildPartyLedgerSummary(sample, ['A'], { fromDate: '2026-04-01', toDate: '2026-04-30' }));
  assert.equal(row['مانده ابتدای دوره (بدهکار)'], 500);
  assert.equal(row['مانده ابتدای دوره (بستانکار)'], null);
  assert.equal(row['گردش دوره (بستانکار)'], 800);
  assert.equal(row['مانده پایان دوره (بدهکار)'], 700);
  assert.equal(row['ماهیت مانده'], 'بدهکار');
});

test('trial balance uses separate debit and credit turnover and closing sides', () => {
  const rows = trialBalanceDisplayRows([
    { code: '1200', name: 'حساب‌های دریافتنی', type: 'Asset', debit: 1500, credit: 300, balance: 1200 },
    { code: '2100', name: 'حساب‌های پرداختنی', type: 'Liability', debit: 200, credit: 700, balance: -500 },
  ], { localizeType: value => ({ Asset: 'دارایی', Liability: 'بدهی' }[value] || value), localizeCode: value => value });
  assert.deepEqual(rows[0], { 'کد': '1200', 'عنوان حساب': 'حساب‌های دریافتنی', 'نوع حساب': 'دارایی', 'گردش بدهکار': 1500, 'گردش بستانکار': 300, 'مانده بدهکار': 1200, 'مانده بستانکار': null });
  assert.equal(rows[1]['مانده بدهکار'], null);
  assert.equal(rows[1]['مانده بستانکار'], 500);
});

test('party turnover balances and journal reversals never display as negative debit or credit', () => {
  const parties = partyBalancesDisplayRows([{ party: 'A', debit: 200, credit: 700, balance: -500 }]);
  assert.equal(parties[0]['مانده بدهکار'], null);
  assert.equal(parties[0]['مانده بستانکار'], 500);
  assert.equal(parties[0]['ماهیت مانده'], 'بستانکار');
  const journal = journalDisplayRows([{ voucher_no: 'JV1', voucher_date: '2026-07-01', source_doc_type: 'ManualJournal', description: 'برگشت', account_code: '1200', account_name: 'حساب‌های دریافتنی', debit: -50, credit: 0 }]);
  assert.equal(journal[0]['بدهکار'], null);
  assert.equal(journal[0]['بستانکار'], 50);
  assert.equal(journal[0]['حساب'], '1200 - حساب‌های دریافتنی');
});

test('bank receipts are debit and bank payments are credit', () => {
  assert.deepEqual(bankMovementSides('in', 120), { debit: 120, credit: 0 });
  assert.deepEqual(bankMovementSides('OUT', -80), { debit: 0, credit: 80 });
});

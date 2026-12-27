import { buildCustomerStatement } from './customerStatement.js';

const amount = value => Number.isFinite(Number(value)) ? Number(value) : 0;

export function balanceColumns(value) {
  const balance = amount(value);
  if (balance > 0) return { debit: balance, credit: 0, nature: 'بدهکار' };
  if (balance < 0) return { debit: 0, credit: -balance, nature: 'بستانکار' };
  return { debit: 0, credit: 0, nature: 'تسویه' };
}

export function normalizeDebitCredit(debit, credit) {
  let debitAmount = amount(debit);
  let creditAmount = amount(credit);
  if (debitAmount < 0) {
    creditAmount += -debitAmount;
    debitAmount = 0;
  }
  if (creditAmount < 0) {
    debitAmount += -creditAmount;
    creditAmount = 0;
  }
  return { debit: debitAmount, credit: creditAmount };
}

export function bankMovementSides(direction, value) {
  const amountValue = Math.abs(amount(value));
  return String(direction || '').trim().toLowerCase() === 'in'
    ? { debit: amountValue, credit: 0 }
    : { debit: 0, credit: amountValue };
}

export function buildPartyLedgerSummary(finance, customers, { fromDate = '', toDate = '', dateKey = value => String(value || ''), counterparty } = {}) {
  const from = fromDate ? dateKey(fromDate) : '';
  const to = toDate ? dateKey(toDate) : '';
  return [...new Set(customers || [])].filter(Boolean).map(party => {
    const statement = buildCustomerStatement(finance, party, { dateKey, counterparty });
    let opening = 0;
    let turnoverDebit = 0;
    let turnoverCredit = 0;
    for (const entry of statement.entries) {
      const key = dateKey(entry.date) || '';
      if (from && key && key < from) {
        opening += amount(entry.debit) - amount(entry.credit);
        continue;
      }
      if (to && key && key > to) continue;
      turnoverDebit += amount(entry.debit);
      turnoverCredit += amount(entry.credit);
    }
    if (!opening && !turnoverDebit && !turnoverCredit) return null;
    const closing = opening + turnoverDebit - turnoverCredit;
    const openingColumns = balanceColumns(opening);
    const closingColumns = balanceColumns(closing);
    return {
      party,
      opening,
      openingDebit: openingColumns.debit,
      openingCredit: openingColumns.credit,
      turnoverDebit,
      turnoverCredit,
      closing,
      closingDebit: closingColumns.debit,
      closingCredit: closingColumns.credit,
      nature: closingColumns.nature,
      hasUndated: statement.hasUndated,
    };
  }).filter(Boolean).sort((left, right) => left.party.localeCompare(right.party, 'fa'));
}

export const PARTY_SUMMARY_COLUMNS = [
  'شخص',
  'مانده ابتدای دوره (بدهکار)',
  'مانده ابتدای دوره (بستانکار)',
  'گردش دوره (بدهکار)',
  'گردش دوره (بستانکار)',
  'مانده پایان دوره (بدهکار)',
  'مانده پایان دوره (بستانکار)',
  'ماهیت مانده',
];

export function partySummaryDisplayRows(rows) {
  const value = number => number ? number : null;
  return rows.map(row => ({
    'شخص': row.party,
    'مانده ابتدای دوره (بدهکار)': value(row.openingDebit),
    'مانده ابتدای دوره (بستانکار)': value(row.openingCredit),
    'گردش دوره (بدهکار)': value(row.turnoverDebit),
    'گردش دوره (بستانکار)': value(row.turnoverCredit),
    'مانده پایان دوره (بدهکار)': value(row.closingDebit),
    'مانده پایان دوره (بستانکار)': value(row.closingCredit),
    'ماهیت مانده': row.nature,
  }));
}

export function trialBalanceDisplayRows(rows, { localizeType = value => value, localizeCode = value => value } = {}) {
  return (rows || []).map(row => {
    const line = normalizeDebitCredit(row.debit, row.credit);
    const closing = balanceColumns(line.debit - line.credit);
    return {
      'کد': localizeCode(row.code),
      'عنوان حساب': row.name,
      'نوع حساب': localizeType(row.type),
      'گردش بدهکار': line.debit || null,
      'گردش بستانکار': line.credit || null,
      'مانده بدهکار': closing.debit || null,
      'مانده بستانکار': closing.credit || null,
    };
  });
}

export function partyBalancesDisplayRows(rows) {
  return (rows || []).map(row => {
    const turnover = normalizeDebitCredit(row.debit, row.credit);
    const closing = balanceColumns(turnover.debit - turnover.credit);
    return {
      'شخص': row.party,
      'گردش بدهکار': turnover.debit || null,
      'گردش بستانکار': turnover.credit || null,
      'مانده بدهکار': closing.debit || null,
      'مانده بستانکار': closing.credit || null,
      'ماهیت مانده': closing.nature,
    };
  });
}

export function journalDisplayRows(rows) {
  return (rows || []).map(row => {
    const line = normalizeDebitCredit(row.debit, row.credit);
    return {
      'شماره سند': row.voucher_no || row.voucher,
      'تاریخ': row.voucher_date || row.date,
      'منبع سند': row.source_doc_type || row.source || '',
      'شرح': row.description,
      'حساب': row.account || [row.account_code, row.account_name].filter(Boolean).join(' - '),
      'طرف حساب': row.party || '',
      'بدهکار': line.debit || null,
      'بستانکار': line.credit || null,
    };
  });
}

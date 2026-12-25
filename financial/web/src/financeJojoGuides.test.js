import test from 'node:test';
import assert from 'node:assert/strict';
import { FINANCE_JOJO_GUIDES, FINANCE_JOJO_VERSION, financeJojoGuideFor } from './financeJojoGuides.js';

const FINANCE_TABS = [
  'dashboard', 'financialHealth', 'financialSupervisor', 'initialData', 'operational',
  'incomingInvoices', 'chelleIncomingInvoices', 'yarnOutInvoices', 'invoices', 'inventory',
  'costs', 'receivableDocs', 'payableDocs', 'bankCash', 'accounting', 'reports',
  'taxReports', 'credit', 'advisor', 'telegramReports', 'mobileApp',
];

test('finance JoJo guide covers all 21 finance tabs exactly', () => {
  assert.deepEqual(Object.keys(FINANCE_JOJO_GUIDES).sort(), [...FINANCE_TABS].sort());
  assert.equal(FINANCE_JOJO_VERSION, 'finance-jojo-guide-0.1.0');
});

test('every finance guide is actionable and next actions stay within the allowed tabs', () => {
  for (const tab of FINANCE_TABS) {
    const guide = financeJojoGuideFor(tab);
    assert.ok(guide, `missing guide: ${tab}`);
    assert.ok(guide.title_fa && guide.purpose_fa, `title/purpose missing: ${tab}`);
    assert.ok(Array.isArray(guide.steps_fa) && guide.steps_fa.length > 0, `steps missing: ${tab}`);
    assert.ok(Array.isArray(guide.prerequisites_fa) && guide.prerequisites_fa.length > 0, `prerequisites missing: ${tab}`);
    assert.ok(Array.isArray(guide.tips_fa) && guide.tips_fa.length > 0, `tips missing: ${tab}`);
    assert.ok(Array.isArray(guide.warnings_fa) && guide.warnings_fa.length > 0, `warnings missing: ${tab}`);
    if (guide.next_action) {
      assert.notEqual(guide.next_action.page, tab, `self navigation: ${tab}`);
      assert.ok(FINANCE_TABS.includes(guide.next_action.page), `unknown next page: ${tab}`);
      assert.ok(guide.next_action.label, `next action label missing: ${tab}`);
    }
  }
});

test('finance guide never claims live accounting status', () => {
  const source = JSON.stringify(FINANCE_JOJO_GUIDES);
  assert.ok(!source.includes('global_status'));
  assert.ok(!source.includes('ALLOW'));
  assert.ok(!source.includes('BLOCK'));
});

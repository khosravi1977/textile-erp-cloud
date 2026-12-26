import test from 'node:test';
import assert from 'node:assert/strict';

import { mergeWorkspace3Way, workspaceRowKey } from './workspaceMerge.js';

const invoice = (number, extra = {}) => ({ id: 'inv-' + number, number, ...extra });

test('local edit wins over unchanged server row', () => {
  const base = { invoices: [invoice('1', { total: 100 })] };
  const server = { invoices: [invoice('1', { total: 100 })] };
  const local = { invoices: [invoice('1', { total: 150 })] };
  const merged = mergeWorkspace3Way(base, server, local);
  assert.equal(merged.invoices[0].total, 150);
});

test('server change wins when local row untouched', () => {
  const base = { invoices: [invoice('1', { total: 100 })] };
  const server = { invoices: [invoice('1', { total: 200 })] };
  const local = { invoices: [invoice('1', { total: 100 })] };
  const merged = mergeWorkspace3Way(base, server, local);
  assert.equal(merged.invoices[0].total, 200);
});

test('local addition is kept', () => {
  const base = { invoices: [] };
  const server = { invoices: [] };
  const local = { invoices: [invoice('2')] };
  const merged = mergeWorkspace3Way(base, server, local);
  assert.equal(merged.invoices.length, 1);
  assert.equal(merged.invoices[0].number, '2');
});

test('local deletion sticks when server row unchanged since base', () => {
  const base = { invoices: [invoice('1'), invoice('2')] };
  const server = { invoices: [invoice('1'), invoice('2')] };
  const local = { invoices: [invoice('1')] };
  const merged = mergeWorkspace3Way(base, server, local);
  assert.deepEqual(merged.invoices.map(x => x.number), ['1']);
});

test('server-edited row survives a local deletion so neither side is lost silently', () => {
  const base = { invoices: [invoice('1', { total: 100 })] };
  const server = { invoices: [invoice('1', { total: 300 })] };
  const local = { invoices: [] };
  const merged = mergeWorkspace3Way(base, server, local);
  assert.equal(merged.invoices.length, 1);
  assert.equal(merged.invoices[0].total, 300);
});

test('independent local and server edits combine', () => {
  const base = { invoices: [invoice('1')], expenses: [] };
  const server = { invoices: [invoice('1')], expenses: [{ id: 'exp-1' }] };
  const local = { invoices: [invoice('1'), invoice('9')], expenses: [] };
  const merged = mergeWorkspace3Way(base, server, local);
  assert.deepEqual(merged.invoices.map(x => x.number).sort(), ['1', '9']);
  assert.deepEqual(merged.expenses.map(x => x.id), ['exp-1']);
});

test('scalar fields: local change wins, otherwise server change wins', () => {
  const base = { accountingSettings: { defaultVatRate: 0 } };
  const localChange = mergeWorkspace3Way(base, { accountingSettings: { defaultVatRate: 0 } }, { accountingSettings: { defaultVatRate: 9 } });
  assert.equal(localChange.accountingSettings.defaultVatRate, 9);
  const serverChange = mergeWorkspace3Way(base, { accountingSettings: { defaultVatRate: 5 } }, { accountingSettings: { defaultVatRate: 0 } });
  assert.equal(serverChange.accountingSettings.defaultVatRate, 5);
});

test('row key prefers stable identity fields', () => {
  assert.equal(workspaceRowKey({ id: 'a', number: 'b' }), 'a');
  assert.equal(workspaceRowKey({ number: 'b' }), 'b');
  assert.equal(workspaceRowKey({ checkNo: '123' }), '123');
  assert.equal(workspaceRowKey({}), 'json:{}');
});

test('rows missing on the server but present locally and unchanged from base are not duplicated', () => {
  const base = { invoices: [invoice('1')] };
  const server = { invoices: [] };
  const local = { invoices: [invoice('1')] };
  const merged = mergeWorkspace3Way(base, server, local);
  // server deleted it, local did not touch it -> server deletion stands
  assert.deepEqual(merged.invoices, []);
});

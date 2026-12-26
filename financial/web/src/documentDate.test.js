import test from 'node:test';
import assert from 'node:assert/strict';
import { toGregorianDate } from './documentDate.js';

test('converts Jalali source document dates to ISO accounting dates', () => {
  assert.equal(toGregorianDate('1405/10/05'), '2026-12-26');
  assert.equal(toGregorianDate('1405/06/04'), '2026-08-26');
  assert.equal(toGregorianDate('۱۴۰۵/۱۰/۰۵'), '2026-12-26');
});

test('keeps ISO dates and empty or unrecognized values unchanged', () => {
  assert.equal(toGregorianDate('2026-12-26'), '2026-12-26');
  assert.equal(toGregorianDate(''), '');
  assert.equal(toGregorianDate('not-a-date'), 'not-a-date');
});

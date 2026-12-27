import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const source = name => readFileSync(new URL(`./${name}`, import.meta.url), 'utf8');

test('Jalali date rendering reuses module-scoped Intl formatters', () => {
  const app = source('App.jsx');
  const toJalali = app.match(/function toJalali\(date\) \{[\s\S]*?\n\}/)?.[0] || '';
  assert.ok(toJalali, 'toJalali must exist');
  assert.doesNotMatch(toJalali, /new Intl\.DateTimeFormat/);
  assert.match(app, /const jalaliDateFormatter = new Intl\.DateTimeFormat/);

  const supervisor = source('financialSupervisor.js');
  const priceDate = supervisor.match(/function priceDate\(value\) \{[\s\S]*?\n\}/)?.[0] || '';
  assert.ok(priceDate, 'priceDate must exist');
  assert.doesNotMatch(priceDate, /new Intl\.DateTimeFormat/);
  assert.match(supervisor, /const persianDatePartsFormatter = new Intl\.DateTimeFormat/);
});

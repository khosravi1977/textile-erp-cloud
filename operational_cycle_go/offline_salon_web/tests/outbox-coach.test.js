import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import {
  COACH_STATE_KEYS,
  OUTBOX_COACH_RULES,
  SNAPSHOT_STATUS,
  UNKNOWN_LABEL,
  buildOutboxCoach,
  isReferenceSnapshotStale,
  normalizeCoachCounts,
  referenceSnapshotStatus,
} from '../src/ui/outboxCoach.js';

const ZERO = Object.freeze({ pending: 0, sending: 0, rejected: 0, synced: 0, total: 0 });

const keysOf = (coach) => coach.messages.map((message) => message.key);
const messageOf = (coach, key) => coach.messages.find((message) => message.key === key);
const stateOf = (coach, key) => coach.states.find((state) => state.key === key);
const ruleOf = (key) => OUTBOX_COACH_RULES.find((rule) => rule.key === key);

function withCounts(patch) {
  return { ...ZERO, ...patch };
}

describe('read-only local Outbox coach model', () => {
  it('keeps an all-zero queue as local idle evidence, never as server success', () => {
    const coach = buildOutboxCoach({ counts: ZERO, online: true, snapshotStatus: 'fresh' });

    expect(coach.complete).toBe(true);
    expect(coach.total).toBe(0);
    expect(coach.counts).toEqual({ pending: 0, sending: 0, rejected: 0, synced: 0 });
    expect(coach.missing).toEqual([]);
    expect(coach.states.map((state) => state.key)).toEqual([...COACH_STATE_KEYS]);
    expect(coach.states.every((state) => state.known && state.count === 0)).toBe(true);
    expect(coach.states.every((state) => state.display === '۰')).toBe(true);
    expect(coach.tone).toBe('idle');
    expect(coach.snapshotStatus).toBe('fresh');
    expect(coach.snapshotFresh).toBe(true);
    expect(keysOf(coach)).toEqual(['empty']);
    expect(messageOf(coach, 'empty').text).toContain('حافظهٔ محلی');
    expect(coach.readOnly).toBe(true);
    expect(coach.liveServerState).toBe(false);
  });

  it('treats pending rows as queued evidence only, not server acceptance', () => {
    const coach = buildOutboxCoach({ counts: withCounts({ pending: 2 }), snapshotStatus: 'fresh' });

    expect(coach.complete).toBe(true);
    expect(coach.total).toBe(2);
    expect(coach.tone).toBe('warn');
    expect(keysOf(coach)).toEqual(['pending']);
    const pending = messageOf(coach, 'pending');
    expect(pending.text).toContain('در انتظار ارسال');
    expect(pending.text).toContain('صف محلی');
    expect(pending.text).toContain('نپذیرفته');
    expect(stateOf(coach, 'pending')).toMatchObject({ known: true, count: 2, display: '۲' });
  });

  it('treats sending rows as an attempt in flight, not accepted records', () => {
    const coach = buildOutboxCoach({ counts: withCounts({ sending: 3 }), snapshotStatus: 'fresh' });

    expect(coach.tone).toBe('warn');
    expect(keysOf(coach)).toEqual(['sending']);
    const sending = messageOf(coach, 'sending');
    expect(sending.text).toContain('در حال ارسال');
    expect(sending.text).toContain('نه پذیرش سرور');
    expect(stateOf(coach, 'sending')).toMatchObject({ known: true, count: 3, display: '۳' });
    expect(stateOf(coach, 'synced').count).toBe(0);
  });

  it('flags rejected rows for review and resubmit and never as success', () => {
    const coach = buildOutboxCoach({ counts: withCounts({ rejected: 2 }), snapshotStatus: 'fresh' });

    expect(coach.tone).toBe('danger');
    expect(keysOf(coach)).toEqual(['rejected']);
    const rejected = messageOf(coach, 'rejected');
    expect(rejected.tone).toBe('danger');
    expect(rejected.text).toContain('بررسی');
    expect(rejected.text).toContain('ارسال مجدد');
    expect(rejected.text).toContain('موفقیت نیستند');
    expect(coach.tone).not.toBe('success');
    expect(stateOf(coach, 'rejected').count).toBe(2);
  });

  it('counts synced rows only as local synced/receipt evidence, not live server state', () => {
    const coach = buildOutboxCoach({ counts: withCounts({ synced: 4 }), online: true, snapshotStatus: 'fresh' });

    expect(coach.tone).toBe('info');
    expect(coach.total).toBe(4);
    expect(keysOf(coach)).toEqual(['synced']);
    const synced = messageOf(coach, 'synced');
    expect(synced.text).toContain('synced');
    expect(synced.text).toContain('رسید');
    expect(synced.text).toContain('زندهٔ سرور');
    expect(synced.text).toContain('نشانهٔ محلی');
    expect(stateOf(coach, 'synced')).toMatchObject({ known: true, count: 4, display: '۴' });
    expect(coach.liveServerState).toBe(false);
  });

  it('reports every state in a mixed queue and keeps rejected the highest tone', () => {
    const coach = buildOutboxCoach({ counts: { pending: 1, sending: 2, rejected: 3, synced: 4 }, snapshotStatus: 'fresh' });

    expect(coach.complete).toBe(true);
    expect(coach.total).toBe(10);
    expect(coach.tone).toBe('danger');
    expect(keysOf(coach)).toEqual(['rejected', 'sending', 'pending', 'synced']);
    expect(coach.states.map((state) => state.count)).toEqual([1, 2, 3, 4]);
    expect(messageOf(coach, 'pending').text).toContain('۱');
    expect(messageOf(coach, 'sending').text).toContain('۲');
    expect(messageOf(coach, 'rejected').text).toContain('۳');
    expect(messageOf(coach, 'synced').text).toContain('۴');
    expect(keysOf(coach)).not.toContain('empty');
    expect(keysOf(coach)).not.toContain('counts-unavailable');
  });

  it('keeps missing counts UNKNOWN instead of turning them into zero', () => {
    for (const counts of [undefined, null, {}, { pending: null, sending: undefined, rejected: NaN, synced: -1 }]) {
      const coach = buildOutboxCoach({ counts, snapshotStatus: 'fresh' });

      expect(coach.complete).toBe(false);
      expect(coach.total).toBeNull();
      expect(coach.counts).toEqual({ pending: null, sending: null, rejected: null, synced: null });
      expect([...coach.missing].sort()).toEqual([...COACH_STATE_KEYS].sort());
      for (const state of coach.states) {
        expect(state.known).toBe(false);
        expect(state.count).toBeNull();
        expect(state.display).toBe(UNKNOWN_LABEL);
        expect(state.display).not.toBe('۰');
      }
      expect(keysOf(coach)).toEqual(['counts-unavailable']);
      expect(coach.tone).toBe('warn');
      expect(coach.tone).not.toBe('idle');
      expect(keysOf(coach)).not.toContain('empty');
    }
  });

  it('marks only the missing states unknown in partial count objects', () => {
    const coach = buildOutboxCoach({ counts: { pending: 2 }, snapshotStatus: 'fresh' });

    expect(coach.complete).toBe(false);
    expect(coach.total).toBeNull();
    expect(coach.missing).toEqual(['sending', 'rejected', 'synced']);
    expect(stateOf(coach, 'pending')).toMatchObject({ known: true, count: 2, display: '۲' });
    for (const key of ['sending', 'rejected', 'synced']) {
      expect(stateOf(coach, key)).toMatchObject({ known: false, count: null, display: UNKNOWN_LABEL });
    }
    expect(keysOf(coach)).toEqual(['counts-unavailable', 'pending']);
    expect(coach.tone).toBe('warn');

    const normalized = normalizeCoachCounts({ pending: '3', sending: 0 });
    expect(normalized.counts).toEqual({ pending: 3, sending: 0, rejected: null, synced: null });
    expect(normalized.missing).toEqual(['rejected', 'synced']);
  });

  it('never turns offline or stale-snapshot counts into zero or success', () => {
    const offline = buildOutboxCoach({ counts: ZERO, online: false, snapshotStatus: 'fresh' });
    expect(offline.tone).toBe('warn');
    expect(keysOf(offline)).toContain('offline');
    expect(keysOf(offline)).toContain('empty');
    expect(messageOf(offline, 'offline').text).toContain('آفلاین');
    expect(messageOf(offline, 'offline').text).toContain('تحویل یا پذیرش');

    const stale = buildOutboxCoach({ counts: ZERO, online: true, snapshotStatus: 'stale' });
    expect(stale.tone).toBe('warn');
    expect(stale.snapshotStatus).toBe('stale');
    expect(keysOf(stale)).toContain('snapshot-stale');
    expect(messageOf(stale, 'snapshot-stale').text).toContain('اطلاعات مرجع قدیمی');
    expect(messageOf(stale, 'snapshot-stale').text).toContain('موفقیت سرور');

    const both = buildOutboxCoach({ counts: withCounts({ synced: 5 }), online: false, snapshotStatus: 'stale' });
    expect(both.tone).toBe('warn');
    expect(keysOf(both)).toEqual(expect.arrayContaining(['synced', 'offline', 'snapshot-stale']));
  });

  it('states the safety rules without offering any action', () => {
    const coach = buildOutboxCoach({ counts: ZERO, snapshotStatus: 'fresh' });
    const rulesText = coach.rules.map((rule) => rule.text).join(' ');

    expect(ruleOf('queued-not-accepted').text).toContain('نه پذیرش سرور');
    expect(ruleOf('rejected-not-success').text).toContain('موفقیت نیست');
    expect(ruleOf('synced-requires-receipt').text).toContain('رسید/وضعیت synced');
    expect(ruleOf('offline-stale-not-success').text).toContain('نبود اتصال');
    expect(ruleOf('offline-stale-not-success').text).toContain('اطلاعات مرجع');
    expect(ruleOf('offline-stale-not-success').text).toContain('محسوب نمی‌شود');

    const reservations = ruleOf('reservations-not-released').text;
    expect(reservations).toContain('pause/close_all');
    expect(reservations).toContain('O-007');
    expect(reservations).toContain('O-009');
    expect(reservations).toContain('آزاد نمی‌کند');
    expect(reservations).toContain('رزرو پود');
    expect(reservations).toContain('کد آفلاین');
    expect(reservations).toContain('توقف یا بستن نشست');

    expect(ruleOf('read-only').text).toContain('فقط خواندنی');
    expect(ruleOf('read-only').text).toContain('خودکار');
    expect(ruleOf('local-not-live').text).toContain('وضعیت زندهٔ سرور');
    expect(rulesText).toContain('نه پذیرش سرور');

    expect(Object.isFrozen(OUTBOX_COACH_RULES)).toBe(true);
    expect(coach.readOnly).toBe(true);
    expect(coach.liveServerState).toBe(false);
    expect(coach.actions).toBeUndefined();
    expect(coach.rules.every((rule) => !('action' in rule) && !('onClick' in rule))).toBe(true);
  });

  it('is deterministic and leaves its inputs untouched', () => {
    const counts = Object.freeze({ pending: 1, sending: 0, rejected: 2, synced: 3, total: 6 });
    const first = buildOutboxCoach({ counts, online: true, snapshotStatus: 'fresh' });
    const second = buildOutboxCoach({ counts, online: true, snapshotStatus: 'fresh' });

    expect(second).toEqual(first);
    expect(JSON.stringify(second)).toBe(JSON.stringify(first));
    expect(counts).toEqual({ pending: 1, sending: 0, rejected: 2, synced: 3, total: 6 });
    expect(buildOutboxCoach()).toEqual(buildOutboxCoach({ counts: null }));
  });

  it('classifies reference-snapshot metadata as fresh, stale, missing or error', () => {
    const now = Date.parse('2026-12-26T10:00:00.000Z');

    expect(referenceSnapshotStatus(null, now)).toBe(SNAPSHOT_STATUS.MISSING);
    expect(referenceSnapshotStatus(undefined, now)).toBe(SNAPSHOT_STATUS.MISSING);
    expect(referenceSnapshotStatus({}, now)).toBe(SNAPSHOT_STATUS.STALE);
    expect(referenceSnapshotStatus({ snapshotLoadedAt: 'not-a-date' }, now)).toBe(SNAPSHOT_STATUS.STALE);
    expect(referenceSnapshotStatus({ snapshotLoadedAt: new Date(now - 60001).toISOString() }, now, 60000)).toBe(SNAPSHOT_STATUS.STALE);
    expect(referenceSnapshotStatus({ snapshot_loaded_at: new Date(now).toISOString() }, now, 60000)).toBe(SNAPSHOT_STATUS.FRESH);
    expect(referenceSnapshotStatus({ snapshotLoadedAt: new Date(now).toISOString() }, now, 60000)).toBe(SNAPSHOT_STATUS.FRESH);

    /* The old boolean helper now treats missing metadata as NOT fresh. */
    expect(isReferenceSnapshotStale(null, now)).toBe(true);
    expect(isReferenceSnapshotStale(undefined, now)).toBe(true);
    expect(isReferenceSnapshotStale({}, now)).toBe(true);
    expect(isReferenceSnapshotStale({ snapshotLoadedAt: 'not-a-date' }, now)).toBe(true);
    expect(isReferenceSnapshotStale({ snapshotLoadedAt: new Date(now - 60001).toISOString() }, now, 60000)).toBe(true);
    expect(isReferenceSnapshotStale({ snapshot_loaded_at: new Date(now).toISOString() }, now, 60000)).toBe(false);
  });

  it('reports absent snapshot metadata as UNKNOWN/warn instead of fresh or idle', () => {
    const now = Date.parse('2026-12-26T10:00:00.000Z');
    for (const coach of [
      buildOutboxCoach({ counts: ZERO, online: true }),
      buildOutboxCoach({ counts: ZERO, online: true, snapshotStatus: 'missing' }),
      buildOutboxCoach({ counts: ZERO, online: true, snapshotStatus: undefined }),
      buildOutboxCoach({ counts: ZERO, online: true, snapshotStatus: 'something-unrecognized' }),
    ]) {
      expect(coach.snapshotStatus).toBe('missing');
      expect(coach.snapshotFresh).toBe(false);
      expect(coach.snapshot.fresh).toBe(false);
      expect(coach.snapshot.unknown).toBe(true);
      expect(coach.tone).toBe('warn');
      expect(coach.tone).not.toBe('idle');
      expect(keysOf(coach)).toContain('snapshot-missing');
      expect(keysOf(coach)).not.toContain('snapshot-stale');
      const message = messageOf(coach, 'snapshot-missing');
      expect(message.tone).toBe('warn');
      expect(message.text).toContain('UNKNOWN');
      expect(message.text).toContain('نامعلوم');
      expect(message.text).toContain('تازه بودن');
    }

    /* Even the legacy boolean path must warn when the old helper saw no metadata. */
    const legacy = buildOutboxCoach({
      counts: ZERO,
      online: true,
      snapshotStale: isReferenceSnapshotStale(null, now),
    });
    expect(legacy.snapshotFresh).toBe(false);
    expect(legacy.tone).toBe('warn');
    expect(legacy.tone).not.toBe('idle');
  });

  it('reports unreadable snapshot metadata as UNKNOWN/warn and keeps it distinct from missing', () => {
    const coach = buildOutboxCoach({ counts: ZERO, online: true, snapshotStatus: 'error' });

    expect(coach.snapshotStatus).toBe('error');
    expect(coach.snapshotFresh).toBe(false);
    expect(coach.snapshot.stale).toBe(false);
    expect(coach.snapshot.unknown).toBe(true);
    expect(coach.tone).toBe('warn');
    expect(coach.tone).not.toBe('idle');
    expect(keysOf(coach)).toContain('snapshot-error');
    expect(keysOf(coach)).not.toContain('snapshot-missing');
    expect(keysOf(coach)).not.toContain('snapshot-stale');
    const message = messageOf(coach, 'snapshot-error');
    expect(message.tone).toBe('warn');
    expect(message.text).toContain('UNKNOWN');
    expect(message.text).toContain('نامعلوم');
    expect(message.text).toContain('خواندن');
    expect(message.text).toContain('تازه بودن');
  });

  it('keeps fresh, stale, missing and error snapshot states distinct', () => {
    const tones = {};
    for (const status of ['fresh', 'stale', 'missing', 'error']) {
      const coach = buildOutboxCoach({ counts: ZERO, online: true, snapshotStatus: status });
      tones[status] = coach.tone;
      expect(coach.snapshotStatus).toBe(status);
      expect(coach.snapshot.status).toBe(status);
      expect(coach.snapshot.fresh).toBe(status === 'fresh');
    }

    expect(tones).toEqual({ fresh: 'idle', stale: 'warn', missing: 'warn', error: 'warn' });
    expect(keysOf(buildOutboxCoach({ counts: ZERO, online: true, snapshotStatus: 'fresh' }))).toEqual(['empty']);
    expect(keysOf(buildOutboxCoach({ counts: ZERO, online: true, snapshotStatus: 'stale' }))).toContain('snapshot-stale');
    expect(keysOf(buildOutboxCoach({ counts: ZERO, online: true, snapshotStatus: 'missing' }))).toContain('snapshot-missing');
    expect(keysOf(buildOutboxCoach({ counts: ZERO, online: true, snapshotStatus: 'error' }))).toContain('snapshot-error');
  });
});

describe('Outbox coach panel wiring', () => {
  it('mounts the panel in the shell and updates it from the local outboxCounts snapshot', () => {
    const appSource = readFileSync(new URL('../src/ui/app.js', import.meta.url), 'utf8');
    expect(appSource).toContain('data-role="outbox-coach-slot"');
    expect(appSource).toContain("from './outboxCoachView.js'");
    expect(appSource).toMatch(/outboxCoach\.update\(\s*buildOutboxCoach\(\{\s*counts,\s*online,\s*snapshotStatus,/);
    expect(appSource).toContain('referenceSnapshotStatus(snapshot, Date.now(), staleMs)');
    expect(appSource).toContain('SNAPSHOT_STATUS.ERROR');
    expect(appSource).toContain("state: 'loaded'");
    expect(appSource).toContain("state: 'missing'");
    expect(appSource).toContain("state: 'error'");
    expect(appSource).not.toContain('snapshotStale: isReferenceSnapshotStale(');
    expect(appSource).toContain('در صف: نامعلوم');
  });

  it('exposes stable test hooks and no controls in the view module', () => {
    const viewSource = readFileSync(new URL('../src/ui/outboxCoachView.js', import.meta.url), 'utf8');
    expect(viewSource).toContain("setAttribute('data-testid', 'outbox-coach')");
    expect(viewSource).toContain("setAttribute('role', 'note')");
    expect(viewSource).toContain('outbox-coach-count-');
    expect(viewSource).toContain('outbox-coach-messages');
    expect(viewSource).toContain('outbox-coach-rules');
    expect(viewSource).toContain('element.dataset.snapshotStatus');
    expect(viewSource).not.toMatch(/addEventListener|<button|onclick|\.click\s*\(/);
  });
});

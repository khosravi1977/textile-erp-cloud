import { afterAll, beforeAll, beforeEach, describe, expect, it } from 'vitest';
import initialize from '@sqlite.org/sqlite-wasm';
import { applySchema } from '../src/db/schema.js';
import { allocateNextCode, ensureLocalLease, getActiveLease, getLease } from '../src/db/leases.js';
import { setLastUser } from '../src/db/meta.js';
import { claimBatch, insertOutbox } from '../src/db/outbox.js';

describe('local code coordination with real SQLite', () => {
  let database;
  let sqlite;
  const older = { lease_id: 'older-block', device_id: 'coordinator-device', start_code: 101, end_code: 103, next_code: 101 };
  const newer = { lease_id: 'newer-block', device_id: 'coordinator-device', start_code: 201, end_code: 203, next_code: 201 };

  beforeAll(async () => {
    sqlite = await initialize();
    database = new sqlite.oo1.DB(':memory:');
    applySchema(database);
  }, 60000);
  beforeEach(() => {
    database.exec('DELETE FROM code_leases');
    database.exec('DELETE FROM outbox');
    database.exec('DELETE FROM sync_meta');
  });
  afterAll(() => database?.close());

  it('consumes every older remaining code before moving to a newer block', () => {
    ensureLocalLease(database, older);
    ensureLocalLease(database, newer);
    expect(getLease(database, older.lease_id).status).toBe('active');
    const codes = Array.from({ length: 4 }, () => allocateNextCode(database).roll_code);
    expect(codes).toEqual([101, 102, 103, 201]);
  });

  it('restores prematurely retired blocks without rewinding consumed codes', () => {
    ensureLocalLease(database, older);
    allocateNextCode(database);
    database.exec("UPDATE code_leases SET status='exhausted'");
    ensureLocalLease(database, newer);
    ensureLocalLease(database, { ...older, status: 'active' });
    expect(getActiveLease(database)).toMatchObject({ lease_id: older.lease_id, next_code: 102 });
    expect(allocateNextCode(database).roll_code).toBe(102);
  });

  it('never resurrects actually exhausted or revoked reservations', () => {
    ensureLocalLease(database, { ...older, next_code: 104 });
    ensureLocalLease(database, older);
    expect(getLease(database, older.lease_id)).toMatchObject({ status: 'exhausted', next_code: 104 });
    ensureLocalLease(database, { ...newer, status: 'revoked' });
    ensureLocalLease(database, newer);
    expect(getLease(database, newer.lease_id).status).toBe('revoked');
    expect(allocateNextCode(database).ok).toBe(false);
  });

  it('preserves old reservations during an idempotent owner migration', () => {
    const legacy = new sqlite.oo1.DB(':memory:');
    try {
      legacy.exec(`CREATE TABLE code_leases(lease_id TEXT PRIMARY KEY, entity_type TEXT, device_id TEXT,
        start_code INTEGER, end_code INTEGER, next_code INTEGER, status TEXT, issued_at TEXT, updated_at TEXT)`);
      legacy.exec("INSERT INTO code_leases VALUES ('legacy','production_roll','shared-device',1,5,3,'active','','')");
      applySchema(legacy);
      applySchema(legacy);
      setLastUser(legacy, { username: 'alice' });
      expect(getActiveLease(legacy)).toBeNull();
      expect(getLease(legacy, 'legacy').next_code).toBe(3);
      ensureLocalLease(legacy, { lease_id: 'legacy', device_id: 'shared-device', username: 'alice', start_code: 1, end_code: 5, next_code: 2 });
      expect(getActiveLease(legacy)).toMatchObject({ username: 'alice', next_code: 3 });
    } finally {
      legacy.close();
    }
  });

  it('keeps each user on their own codes and preserves another user’s pending queue', () => {
    ensureLocalLease(database, { ...older, username: 'alice' });
    ensureLocalLease(database, { ...newer, username: 'bob' });
    insertOutbox(database, { client_uuid: 'alice-pending', lease_id: older.lease_id, roll_code: 101 });
    insertOutbox(database, { client_uuid: 'bob-pending', lease_id: newer.lease_id, roll_code: 201 });
    setLastUser(database, { username: 'bob' });
    expect(getActiveLease(database).lease_id).toBe(newer.lease_id);
    expect(claimBatch(database).map(row => row.client_uuid)).toEqual(['bob-pending']);
    expect(database.selectValue("SELECT status FROM outbox WHERE client_uuid='alice-pending'")).toBe('pending');
    setLastUser(database, { username: 'alice' });
    expect(getActiveLease(database).lease_id).toBe(older.lease_id);
    expect(claimBatch(database).map(row => row.client_uuid)).toEqual(['alice-pending']);
  });
});

/* Local SQLite schema (plan §4). All DDL lives here and is executed by the DB
 * worker only. `schema_version` is stored in `sync_meta` for future migrations. */

export const SCHEMA_VERSION = 3;

const chelleTable = `CREATE TABLE IF NOT EXISTS ref_chelles (
  chelle_id INTEGER NOT NULL, shom_chelle TEXT, hambaft TEXT, machine TEXT NOT NULL, weight REAL,
  warp_balance REAL, weft_balance REAL, weft_shortage REAL, updated_at TEXT NOT NULL,
  PRIMARY KEY (chelle_id, machine)
)`;

export const SCHEMA_STATEMENTS = Object.freeze([
  `CREATE TABLE IF NOT EXISTS sync_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,

  `CREATE TABLE IF NOT EXISTS ref_machines (
    machine TEXT PRIMARY KEY, formula_json TEXT, active_chelle_json TEXT, recent_chelles_json TEXT, updated_at TEXT NOT NULL
  )`,
  `CREATE TABLE IF NOT EXISTS ref_machine_last_roll (
    machine TEXT PRIMARY KEY, roll_json TEXT, updated_at TEXT NOT NULL
  )`,
  chelleTable,
  `CREATE TABLE IF NOT EXISTS ref_pod_options (
    machine TEXT NOT NULL, chelle_id INTEGER NOT NULL, hambaft TEXT NOT NULL,
    yarn TEXT, owner TEXT, balance REAL, available REAL, selectable INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (machine, chelle_id, hambaft)
  )`,
  `CREATE TABLE IF NOT EXISTS ref_products (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`,
  `CREATE TABLE IF NOT EXISTS ref_label_headers (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`,
  `CREATE TABLE IF NOT EXISTS ref_chelle_formulas (
    id INTEGER PRIMARY KEY, chelle_id INTEGER NOT NULL, machine TEXT, shom_chelle TEXT, kala_name TEXT,
    ham_chelle TEXT, ham_pod TEXT, tar_percent REAL, pod_percent REAL, updated_at TEXT
  )`,
  `CREATE INDEX IF NOT EXISTS idx_ref_chelle_formulas_key ON ref_chelle_formulas(chelle_id, kala_name, ham_chelle, ham_pod)`,
  `CREATE TABLE IF NOT EXISTS ref_machine_formulas (machine TEXT PRIMARY KEY, tar_percent REAL, pod_percent REAL)`,
  `CREATE TABLE IF NOT EXISTS ref_label (id INTEGER PRIMARY KEY CHECK (id = 1), header TEXT NOT NULL, default_header TEXT NOT NULL)`,

  `CREATE TABLE IF NOT EXISTS code_leases (
    lease_id TEXT PRIMARY KEY, entity_type TEXT NOT NULL DEFAULT 'production_roll', device_id TEXT NOT NULL, username TEXT NOT NULL DEFAULT '',
    start_code INTEGER NOT NULL, end_code INTEGER NOT NULL, next_code INTEGER NOT NULL,
    status TEXT NOT NULL DEFAULT 'active', issued_at TEXT, updated_at TEXT
  )`,
  `CREATE INDEX IF NOT EXISTS idx_code_leases_active ON code_leases(entity_type, status)`,

  `CREATE TABLE IF NOT EXISTS rolls (
    roll_code INTEGER PRIMARY KEY, client_uuid TEXT NOT NULL UNIQUE, entity_type TEXT NOT NULL DEFAULT 'production_roll',
    lease_id TEXT, machine TEXT, kala_id INTEGER, kala TEXT, metr REAL, weight REAL,
    ham_pod TEXT, ham_chelle TEXT, shom_chelle TEXT, chelle_id INTEGER,
    tar_percent REAL, pod_percent REAL, tarikh TEXT, captured_at TEXT NOT NULL, created_by TEXT,
    status TEXT NOT NULL DEFAULT 'pending', server_id INTEGER, error_code TEXT, error_message TEXT,
    synced_at TEXT, updated_at TEXT NOT NULL
  )`,
  `CREATE INDEX IF NOT EXISTS idx_rolls_status ON rolls(status, roll_code)`,

  `CREATE TABLE IF NOT EXISTS outbox (
    id INTEGER PRIMARY KEY AUTOINCREMENT, client_uuid TEXT NOT NULL UNIQUE,
    entity_type TEXT NOT NULL DEFAULT 'production_roll',
    roll_code INTEGER, lease_id TEXT, payload_json TEXT NOT NULL, payload_hash TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','sending','synced','rejected')),
    attempts INTEGER NOT NULL DEFAULT 0, last_error TEXT, error_code TEXT, error_message TEXT,
    server_id INTEGER, resubmit_of TEXT, superseded_by TEXT,
    created_at TEXT NOT NULL, updated_at TEXT NOT NULL, synced_at TEXT
  )`,
  `CREATE INDEX IF NOT EXISTS idx_outbox_status ON outbox(status, entity_type, id)`,
  `CREATE INDEX IF NOT EXISTS idx_outbox_roll ON outbox(roll_code)`,

  `CREATE TABLE IF NOT EXISTS sync_log (
    id INTEGER PRIMARY KEY AUTOINCREMENT, at TEXT NOT NULL, kind TEXT NOT NULL, batch_id TEXT,
    sent INTEGER NOT NULL DEFAULT 0, synced INTEGER NOT NULL DEFAULT 0, rejected INTEGER NOT NULL DEFAULT 0, error TEXT
  )`,
]);

/* Runs the idempotent DDL and records the schema version. */
export function applySchema(db) {
  for (const statement of SCHEMA_STATEMENTS) db.exec(statement);
  if (!db.selectObjects('PRAGMA table_info(code_leases)').some(column => column.name === 'username')) {
    db.exec("ALTER TABLE code_leases ADD COLUMN username TEXT NOT NULL DEFAULT ''");
  }
  if (!db.selectObjects('PRAGMA table_info(ref_chelles)').some(column => column.name === 'machine' && column.pk > 0)) {
    db.exec('SAVEPOINT migrate_machine_chelles');
    try {
      db.exec('ALTER TABLE ref_chelles RENAME TO ref_chelles_v2');
      db.exec(chelleTable);
      db.exec(`INSERT INTO ref_chelles(chelle_id,shom_chelle,hambaft,machine,weight,warp_balance,weft_balance,weft_shortage,updated_at)
               SELECT chelle_id,shom_chelle,hambaft,COALESCE(machine,''),weight,warp_balance,weft_balance,weft_shortage,updated_at
               FROM ref_chelles_v2`);
      db.exec('DROP TABLE ref_chelles_v2');
      db.exec('RELEASE migrate_machine_chelles');
    } catch (error) {
      db.exec('ROLLBACK TO migrate_machine_chelles');
      db.exec('RELEASE migrate_machine_chelles');
      throw error;
    }
  }
  db.exec({
    sql: `INSERT INTO sync_meta(key, value) VALUES('schema_version', ?)
          ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
    bind: [String(SCHEMA_VERSION)],
  });
}

export default { SCHEMA_VERSION, SCHEMA_STATEMENTS, applySchema };

CREATE TABLE IF NOT EXISTS operational_low_stock_alerts (
    company_id BIGINT NOT NULL,
    part_id BIGINT NOT NULL,
    quantity INTEGER NOT NULL DEFAULT 0,
    part_name TEXT NOT NULL DEFAULT '',
    part_number TEXT NOT NULL DEFAULT '',
    alerted_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (company_id, part_id)
);

CREATE INDEX IF NOT EXISTS idx_operational_low_stock_alerts_company
    ON operational_low_stock_alerts(company_id);

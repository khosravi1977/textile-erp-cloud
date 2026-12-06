-- Rubika delivery is tenant scoped: every Telegram report recipient carries
-- its own optional Rubika destination. A company can therefore never receive
-- another tenant's production report. Empty value (default) means Rubika is
-- disabled for that recipient.
ALTER TABLE telegram_report_recipients
    ADD COLUMN IF NOT EXISTS rubika_chat_id TEXT NOT NULL DEFAULT '';

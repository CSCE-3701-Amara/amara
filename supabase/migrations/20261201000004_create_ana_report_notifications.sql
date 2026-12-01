CREATE TABLE ana_evaluation_report_notifications (
    application_id UUID PRIMARY KEY REFERENCES applications(id) ON DELETE CASCADE,
    failed_at TIMESTAMPTZ NOT NULL
);

ALTER TABLE ana_evaluation_report_notifications ENABLE ROW LEVEL SECURITY;

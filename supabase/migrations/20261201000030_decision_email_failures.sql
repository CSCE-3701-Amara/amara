-- +goose Up
CREATE INDEX notifications_failed_decisions_idx ON notifications (id)
  WHERE email_status = 'failed' AND voided_at IS NULL;

-- +goose Up
-- +goose StatementBegin
WITH missed_records AS (
    SELECT n.id AS notification_id,
        CASE
            WHEN coalesce(p.anonymity_enabled, FALSE) AND r.application_id IS NULL
                THEN 'Candidate ' || coalesce(pe.anonymous_identifier::text, 'pending identity release')
            ELSE coalesce(c.name, 'Candidate')
        END AS candidate_label,
        coalesce(nullif(n.metadata->>'factValue', ''), j.title) AS job_title
    FROM notifications n
    JOIN assessment_attempts a ON a.id = n.resource_id AND a.status = 'missed'
    JOIN stage_executions se ON se.id = a.stage_execution_id
    JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id
    JOIN applications app ON app.id = pe.application_id
    JOIN candidates c ON c.id = a.candidate_id
    JOIN job_postings j ON j.id = app.posting_id
    LEFT JOIN pipeline_versions pv ON pv.id = pe.pipeline_version_id
    LEFT JOIN pipelines p ON p.id = pv.pipeline_id
    LEFT JOIN identity_reveal_records r ON r.application_id = app.id
    WHERE n.event_type = 'assessment.missed'
        AND n.account_type = 'company'
        AND n.voided_at IS NULL
)
UPDATE notifications n
SET body = missed_records.candidate_label || ' missed the assessment deadline for ' || missed_records.job_title ||
        '. Their application was automatically rejected after the deadline passed.',
    metadata = n.metadata || jsonb_build_object(
        'detail', 'The assessment attempt is closed and the application has been rejected by the pipeline.'
    )
FROM missed_records
WHERE n.id = missed_records.notification_id;
-- +goose StatementEnd

-- +goose Down
-- Data-only copy correction. Delivered mail is not resent, and the old
-- misleading text is intentionally not restored.

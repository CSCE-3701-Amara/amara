-- Shared, read-only starter modules backed by the published platform question bank.
ALTER TABLE modules ADD COLUMN platform_template BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE modules ADD CONSTRAINT modules_platform_template_owner_check
    CHECK (NOT platform_template OR (company_id IS NULL AND published IS TRUE));
ALTER TABLE modules DROP CONSTRAINT authored_module_owner_check;
ALTER TABLE modules ADD CONSTRAINT authored_module_owner_check CHECK (
    authoring_definition IS NULL OR
    ((company_id IS NOT NULL OR platform_template) AND published IS NOT NULL)
);

INSERT INTO modules (id, company_id, name, description, type, published,
    active_time_limit, completion_window, authoring_definition, platform_template)
SELECT md5('platform-module:' || q.id::text || ':' || v.revision::text)::uuid,
    NULL, v.title, 'Ready-to-use ' || v.kind || ' assessment: ' || v.title,
    v.kind, TRUE, interval '30 minutes', interval '7 days',
    jsonb_strip_nulls(jsonb_build_object(
        'name', v.title,
        'description', 'Ready-to-use ' || v.kind || ' assessment: ' || v.title,
        'type', v.kind,
        'active_minutes', 30,
        'completion_window_days', 7,
        'threshold', CASE WHEN v.kind = 'coding' THEN 70 END,
        'questions', jsonb_build_array(v.definition),
        'amarat', CASE WHEN v.kind = 'coding' THEN jsonb_build_array(jsonb_build_object(
            'name', v.definition->>'amara', 'crest', 'code', 'domain', 'Engineering',
            'description', 'Demonstrates problem solving through working code.'
        )) ELSE '[]'::jsonb END
    )), TRUE
FROM question_bank_items q
JOIN question_bank_revisions v ON v.question_id = q.id AND v.revision = q.published_revision
WHERE q.visibility = 'platform' AND q.archived_at IS NULL
    AND v.published_at IS NOT NULL AND v.kind IN ('coding', 'behavioral')
ON CONFLICT (id) DO NOTHING;

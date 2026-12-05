-- Public examples and additional private grading cases for the bundled problems.
-- Match the original prompt and cases so copies with custom grading are preserved.
CREATE TEMP TABLE coding_examples (
    original_prompt text NOT NULL,
    original_cases jsonb NOT NULL,
    revised_prompt text NOT NULL,
    sample_input text NOT NULL,
    sample_output text NOT NULL,
    grading_cases jsonb NOT NULL,
    PRIMARY KEY (original_prompt, original_cases)
) ON COMMIT DROP;

WITH examples(title, sample_input, sample_output, additional_cases) AS (VALUES
    ('Pair sum', '[1,4,8];12', '[1,2]',
     '[{"input":"[5,5];10","expected_output":"[0,1]","weight":1},{"input":"[-3,4,1];-2","expected_output":"[0,2]","weight":1}]'::jsonb),
    ('Palindrome check', 'Never odd or even', 'true',
     '[{"input":"a1B1a","expected_output":"true","weight":1},{"input":"ab2","expected_output":"false","weight":1}]'::jsonb),
    ('Run length encoding', 'hhhee', 'h3e2',
     '[{"input":"aabbaa","expected_output":"a2b2a2","weight":1},{"input":"xxxxxxxxxxx","expected_output":"x11","weight":1}]'::jsonb),
    ('First unique character', 'teeter', '5',
     '[{"input":"aabc","expected_output":"2","weight":1},{"input":"abccbaq","expected_output":"6","weight":1}]'::jsonb),
    ('Merge intervals', '[[5,7],[1,3],[2,4]]', '[[1,4],[5,7]]',
     '[{"input":"[]","expected_output":"[]","weight":1},{"input":"[[5,8],[1,4],[2,3]]","expected_output":"[[1,4],[5,8]]","weight":1},{"input":"[[2,3],[3,4],[4,5]]","expected_output":"[[2,5]]","weight":1}]'::jsonb),
    ('Balanced brackets', '({x})', 'true',
     '[{"input":"[(","expected_output":"false","weight":1},{"input":")(","expected_output":"false","weight":1}]'::jsonb),
    ('Second largest distinct value', '[2,10,8,10]', '8',
     '[{"input":"[]","expected_output":"null","weight":1},{"input":"[0,6,0]","expected_output":"0","weight":1}]'::jsonb),
    ('Rotate array right', '[10,20,30];1', '[30,10,20]',
     '[{"input":"[1,2,3];0","expected_output":"[1,2,3]","weight":1},{"input":"[3,4,5];3","expected_output":"[3,4,5]","weight":1}]'::jsonb),
    ('Word frequency', 'Sun moon sun', '{"moon":1,"sun":2}',
     '[{"input":"Pear! apple. PEAR","expected_output":"{\"apple\":1,\"pear\":2}","weight":1},{"input":"red   blue blue","expected_output":"{\"blue\":2,\"red\":1}","weight":1}]'::jsonb),
    ('Is one edit away', 'cat;cut', 'true',
     '[{"input":"same;same","expected_output":"true","weight":1},{"input":"abc;axz","expected_output":"false","weight":1}]'::jsonb),
    ('Find missing number', '[4,2,1,0]', '3',
     '[{"input":"[]","expected_output":"0","weight":1},{"input":"[4,2,0,3]","expected_output":"1","weight":1}]'::jsonb),
    ('Longest common prefix', '["stack","star","start"]', 'sta',
     '[{"input":"[\"same\",\"same\"]","expected_output":"same","weight":1},{"input":"[\"\",\"empty\"]","expected_output":"","weight":1}]'::jsonb),
    ('Deduplicate sorted list', '[-3,-3,0,4,4]', '[-3,0,4]',
     '[{"input":"[-2,-1,-1,0]","expected_output":"[-2,-1,0]","weight":1},{"input":"[1,2,3]","expected_output":"[1,2,3]","weight":1}]'::jsonb),
    ('Anagram check', 'New York;York New', 'true',
     '[{"input":"ab;abb","expected_output":"false","weight":1},{"input":"Aab;baa","expected_output":"true","weight":1}]'::jsonb),
    ('Maximum subarray sum', '[3,-2,5,-1]', '6',
     '[{"input":"[0,-1,0]","expected_output":"0","weight":1},{"input":"[1,2,3]","expected_output":"6","weight":1}]'::jsonb),
    ('Binary search index', '[0,4,7,10];7', '2',
     '[{"input":"[];5","expected_output":"-1","weight":1},{"input":"[2,4,6,8];8","expected_output":"3","weight":1}]'::jsonb),
    ('Group anagrams', '["arc","car","dog","god"]', '[["arc","car"],["dog","god"]]',
     '[{"input":"[\"ab\",\"a\",\"ba\",\"ab\"]","expected_output":"[[\"ab\",\"ab\",\"ba\"],[\"a\"]]","weight":1},{"input":"[\"\",\"x\",\"\"]","expected_output":"[[\"\",\"\"],[\"x\"]]","weight":1}]'::jsonb),
    ('Top k frequent values', '[4,4,1,1,2];2', '[1,4]',
     '[{"input":"[-2,-2,3,3,1];1","expected_output":"[-2]","weight":1},{"input":"[3,1,2,2];3","expected_output":"[2,1,3]","weight":1}]'::jsonb),
    ('Product except self', '[2,3,5]', '[15,10,6]',
     '[{"input":"[0,0,5]","expected_output":"[0,0,0]","weight":1},{"input":"[-2,3,4]","expected_output":"[12,-8,-6]","weight":1}]'::jsonb),
    ('Shortest path in grid', '[[0,0],[1,0]]', '2',
     '[{"input":"[[0,1,0],[0,0,0]]","expected_output":"3","weight":1},{"input":"[[0,1]]","expected_output":"-1","weight":1}]'::jsonb),
    ('LRU cache operations', 'capacity=2;put(5,9);get(5);get(8)', '[9,-1]',
     '[{"input":"capacity=2;put(1,1);put(2,2);put(1,3);put(3,4);get(1);get(2)","expected_output":"[3,-1]","weight":1},{"input":"capacity=1;put(4,5);get(4);put(4,6);get(4)","expected_output":"[5,6]","weight":1}]'::jsonb),
    ('Merge k sorted lists', '[[0,3],[1,2]]', '[0,1,2,3]',
     '[{"input":"[[-4,-1],[-3,-2],[0]]","expected_output":"[-4,-3,-2,-1,0]","weight":1},{"input":"[[],[]]","expected_output":"[]","weight":1}]'::jsonb),
    ('Number of islands', '[[1,0],[0,1]]', '2',
     '[{"input":"[[1,1],[1,1]]","expected_output":"1","weight":1},{"input":"[[1,0,1,0,1]]","expected_output":"3","weight":1}]'::jsonb),
    ('Queue using two stacks', 'enqueue(9);dequeue();dequeue()', '[9]',
     '[{"input":"dequeue();enqueue(-1);enqueue(0);dequeue();dequeue()","expected_output":"[-1,0]","weight":1},{"input":"enqueue(3);enqueue(4)","expected_output":"[]","weight":1}]'::jsonb)
)
INSERT INTO coding_examples
SELECT v.definition->>'prompt', v.definition->'test_cases',
    CASE e.title WHEN 'LRU cache operations' THEN
        'Read semicolon-separated commands starting with capacity=N. put(key,value) inserts or updates an integer key, and get(key) returns its value or -1 when missing. Successful gets and puts mark the key most recently used. Evict the least recently used key when capacity is exceeded. Print the get results as compact JSON.'
        ELSE v.definition->>'prompt' END,
    e.sample_input, e.sample_output,
    (SELECT jsonb_agg(
        CASE WHEN t.item->>'input' = '' AND e.title IN ('Palindrome check', 'Run length encoding', 'Word frequency')
             THEN jsonb_set(t.item, '{input}', to_jsonb(E'\n'::text)) ELSE t.item END
        ORDER BY t.position)
     FROM jsonb_array_elements(v.definition->'test_cases') WITH ORDINALITY AS t(item, position))
    || e.additional_cases
FROM examples e
JOIN question_bank_items q ON q.title = e.title AND q.visibility = 'platform' AND q.kind = 'coding'
JOIN question_bank_revisions v ON v.question_id = q.id AND v.revision = q.published_revision;

INSERT INTO coding_examples VALUES (
    'Read two integers and print their sum.',
    '[{"input":"2 3","expected_output":"5","weight":1},{"input":"-1 1","expected_output":"0","weight":1}]',
    'Read two space-separated integers on one line and print their sum.',
    '4 6', '10',
    '[{"input":"2 3","expected_output":"5","weight":1},{"input":"-1 1","expected_output":"0","weight":1},{"input":"0 0","expected_output":"0","weight":1},{"input":"-7 -3","expected_output":"-10","weight":1},{"input":"1000 -999","expected_output":"1","weight":1}]'
);

CREATE FUNCTION pg_temp.add_coding_example(question jsonb, expand_tests boolean) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT coalesce((
        SELECT question || jsonb_build_object(
            'prompt', e.revised_prompt, 'sample_input', e.sample_input, 'sample_output', e.sample_output,
            'test_cases', CASE WHEN expand_tests THEN e.grading_cases ELSE e.original_cases END)
        FROM pg_temp.coding_examples e
        WHERE question->>'format' = 'code' AND question->>'prompt' = e.original_prompt
            AND question->'test_cases' = e.original_cases AND NOT (question ? 'sample_input' OR question ? 'sample_output')
    ), question);
$$;

CREATE FUNCTION pg_temp.add_coding_examples(definition jsonb, expand_tests boolean) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT CASE WHEN jsonb_typeof(definition->'questions') = 'array' THEN
        jsonb_set(definition, '{questions}', (
            SELECT coalesce(jsonb_agg(pg_temp.add_coding_example(q.item, expand_tests) ORDER BY q.position), '[]'::jsonb)
            FROM jsonb_array_elements(definition->'questions') WITH ORDINALITY AS q(item, position)
        ))
    ELSE definition END;
$$;

UPDATE question_bank_revisions
SET definition = pg_temp.add_coding_example(definition, true)
WHERE kind = 'coding' AND definition IS DISTINCT FROM pg_temp.add_coding_example(definition, true);

UPDATE modules
SET authoring_definition = pg_temp.add_coding_examples(authoring_definition, true)
WHERE authoring_definition IS DISTINCT FROM pg_temp.add_coding_examples(authoring_definition, true);

UPDATE test_configurations
SET configuration = jsonb_set(configuration, '{definition}', pg_temp.add_coding_examples(configuration->'definition', true))
WHERE configuration->'definition' IS DISTINCT FROM pg_temp.add_coding_examples(configuration->'definition', true);

-- Preserve the grading suite of every started attempt, including its stored result.
-- Keep both snapshots aligned and keep module/question ordinals unchanged.
UPDATE assessment_attempts a
SET selected_content = (
        SELECT coalesce(jsonb_agg(pg_temp.add_coding_examples(m.item, a.started_at IS NULL AND a.status = 'available') ORDER BY m.position), '[]'::jsonb)
        FROM jsonb_array_elements(a.selected_content) WITH ORDINALITY AS m(item, position)
    ),
    configuration_snapshot = jsonb_set(a.configuration_snapshot, '{modules}', (
        SELECT coalesce(jsonb_agg(
            CASE WHEN m.item #> '{configuration,definition}' IS NOT NULL THEN
                jsonb_set(m.item, '{configuration,definition}', pg_temp.add_coding_examples(
                    m.item #> '{configuration,definition}', a.started_at IS NULL AND a.status = 'available'))
            ELSE m.item END ORDER BY m.position), '[]'::jsonb)
        FROM jsonb_array_elements(a.configuration_snapshot->'modules') WITH ORDINALITY AS m(item, position)
    ))
WHERE jsonb_typeof(a.selected_content) = 'array'
    AND jsonb_typeof(a.configuration_snapshot->'modules') = 'array'
    AND EXISTS (
        SELECT 1 FROM jsonb_array_elements(a.selected_content) m(item)
        WHERE m.item IS DISTINCT FROM pg_temp.add_coding_examples(m.item, a.started_at IS NULL AND a.status = 'available')
    );

DROP FUNCTION pg_temp.add_coding_examples(jsonb, boolean);
DROP FUNCTION pg_temp.add_coding_example(jsonb, boolean);

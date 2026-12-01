-- Reusable, company-private question drafts and immutable published revisions.
CREATE TABLE question_bank_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID REFERENCES companies(id) ON DELETE CASCADE,
    visibility TEXT NOT NULL DEFAULT 'company' CHECK (visibility IN ('company','platform')),
    title TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('coding','programming_language','behavioral','recorded_video','english','aptitude')),
    tags TEXT[] NOT NULL DEFAULT '{}',
    current_revision INTEGER NOT NULL DEFAULT 1 CHECK (current_revision > 0),
    published_revision INTEGER,
    archived_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (id, company_id)
);
CREATE TABLE question_bank_revisions (
    question_id UUID NOT NULL REFERENCES question_bank_items(id) ON DELETE CASCADE,
    revision INTEGER NOT NULL CHECK (revision > 0),
    title TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('coding','programming_language','behavioral','recorded_video','english','aptitude')),
    tags TEXT[] NOT NULL DEFAULT '{}',
    definition JSONB NOT NULL CHECK (jsonb_typeof(definition) = 'object'),
    published_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (question_id, revision)
);
CREATE INDEX question_bank_items_company_kind_idx ON question_bank_items(company_id, kind) WHERE archived_at IS NULL;
CREATE INDEX question_bank_revisions_definition_idx ON question_bank_revisions USING GIN(definition);

-- A company assigns each pending response set to one interviewer. Company staff
-- may reassign it at any time; reviewers only see the attempts assigned to them.
CREATE TABLE assessment_review_assignments (
    attempt_id UUID PRIMARY KEY REFERENCES assessment_attempts(id) ON DELETE CASCADE,
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    interviewer_id UUID NOT NULL REFERENCES interviewers(id) ON DELETE CASCADE,
    assigned_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    assigned_by_company_id UUID NOT NULL REFERENCES companies(id),
    CHECK (company_id = assigned_by_company_id)
);
CREATE INDEX assessment_review_assignments_interviewer_idx
    ON assessment_review_assignments(interviewer_id, attempt_id);

-- Keep drafts, test cases, and reviewer assignments private from direct
-- Supabase API roles. The backend connects through its database service role;
-- these tables intentionally have no client-facing RLS policies.
ALTER TABLE question_bank_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE question_bank_revisions ENABLE ROW LEVEL SECURITY;
ALTER TABLE assessment_review_assignments ENABLE ROW LEVEL SECURITY;

REVOKE ALL PRIVILEGES ON TABLE
    question_bank_items,
    question_bank_revisions,
    assessment_review_assignments
FROM PUBLIC;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'anon') THEN
        EXECUTE 'REVOKE ALL PRIVILEGES ON TABLE question_bank_items, question_bank_revisions, assessment_review_assignments FROM anon';
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'authenticated') THEN
        EXECUTE 'REVOKE ALL PRIVILEGES ON TABLE question_bank_items, question_bank_revisions, assessment_review_assignments FROM authenticated';
    END IF;
END
$$;

-- Original, reviewed behavioral starters. Platform rows are read-only in company APIs.
WITH seed(title, prompt, competency) AS (VALUES
 ('Ownership: an unexpected setback','Tell us about a commitment that became difficult to meet. What did you do, and what was the outcome?','Ownership'),
 ('Learning from feedback','Describe a time feedback changed how you approached your work. What changed?','Growth'),
 ('Working through disagreement','Tell us about a disagreement with a teammate. How did you reach a decision?','Collaboration'),
 ('Prioritizing under pressure','Describe a time several urgent tasks competed for your attention. How did you prioritize?','Judgment'),
 ('Handling ambiguity','Tell us about a project where the goal or requirements were unclear. How did you proceed?','Adaptability'),
 ('A mistake and recovery','Describe a work mistake you made. How did you address it and prevent a repeat?','Integrity'),
 ('Helping a teammate succeed','Tell us about a time you helped someone else deliver their work.','Collaboration'),
 ('Improving a process','Describe a process you improved. How did you identify the problem and measure the result?','Initiative'),
 ('Making a hard tradeoff','Tell us about a decision where every option had a cost. How did you choose?','Judgment'),
 ('Responding to change','Describe a significant change in direction. How did you adapt your work?','Adaptability'),
 ('Communicating a risk','Tell us about a risk you raised that others had not noticed. What happened next?','Communication'),
 ('Taking responsibility','Describe a result that did not meet expectations. What part did you own?','Ownership'),
 ('Making space for another view','Describe a time you changed your mind after hearing a different perspective.','Collaboration'),
 ('Setting expectations early','Tell us about a time you had to reset expectations with a partner or stakeholder.','Communication'),
 ('Working with limited information','Describe a decision you made before all the information was available.','Judgment'),
 ('Helping a group recover','Tell us about a team setback and what you did to help the group move forward.','Collaboration'),
 ('Building a new skill','Describe a skill you had to learn quickly to meet a work goal.','Growth'),
 ('Choosing what not to do','Tell us about a time you deliberately deprioritized work. How did you communicate the choice?','Prioritization')
), inserted AS (
 INSERT INTO question_bank_items(company_id,visibility,title,kind,tags,published_revision)
 SELECT NULL,'platform',title,'behavioral',ARRAY[competency],1 FROM seed RETURNING id,title,tags
)
INSERT INTO question_bank_revisions(question_id,revision,title,kind,tags,definition,published_at)
SELECT id,1,title,'behavioral',tags,jsonb_build_object(
    'prompt',seed.prompt,
    'format','long_text',
    'competency',seed.competency,
    'reviewer_guidance','Ask for a specific example. Listen for the candidate’s role, actions, outcome, and reflection.',
    'evaluation_criteria',jsonb_build_array(
        'Specific context and personal role',
        'Actions relevant to the competency',
        'Outcome and learning supported by evidence'
    ),
    'difficulty','medium'
),now()
FROM inserted JOIN seed USING(title);

-- Original coding starters with private test cases for the code runner.
WITH seed(title, prompt, difficulty, tests) AS (VALUES
 ('Pair sum','Read a JSON integer array, then a semicolon and target integer (example: [2,7,11,15];9). Print the first matching pair of distinct indices as compact JSON, or [] when no pair exists.','easy','[{"input":"[2,7,11,15];9","expected_output":"[0,1]","weight":2},{"input":"[3,2,4];6","expected_output":"[1,2]","weight":2},{"input":"[1,2];8","expected_output":"[]","weight":1}]'::jsonb),
 ('Palindrome check','Read one input line. Return true when its letters and digits read the same forward and backward after lowercasing and removing all other characters; otherwise return false. Print a lowercase boolean.','easy','[{"input":"Race car","expected_output":"true","weight":2},{"input":"Amara","expected_output":"false","weight":1},{"input":"","expected_output":"true","weight":1}]'::jsonb),
 ('Run length encoding','Read one input line and compress consecutive equal characters as character followed by count. Keep single characters unchanged. Print the compressed string without quotes.','medium','[{"input":"aaabbc","expected_output":"a3b2c","weight":2},{"input":"abcd","expected_output":"abcd","weight":1},{"input":"","expected_output":"","weight":1}]'::jsonb),
 ('First unique character','Read one input line and print the zero-based index of its first character that occurs once, or -1 when every character repeats.','medium','[{"input":"swiss","expected_output":"1","weight":2},{"input":"aabb","expected_output":"-1","weight":1},{"input":"z","expected_output":"0","weight":1}]'::jsonb),
 ('Merge intervals','Read a JSON array of closed integer intervals. Merge overlapping or touching intervals, sort by start, and print the result as compact JSON.','medium','[{"input":"[[1,3],[2,6],[8,10]]","expected_output":"[[1,6],[8,10]]","weight":2},{"input":"[[1,4],[4,5]]","expected_output":"[[1,5]]","weight":1}]'::jsonb),
 ('Balanced brackets','Read one input line. Print true when every opening parenthesis, bracket, and brace closes in the correct order; ignore all other characters. Otherwise print false.','medium','[{"input":"{[()]}","expected_output":"true","weight":2},{"input":"([)]","expected_output":"false","weight":2},{"input":"text","expected_output":"true","weight":1}]'::jsonb),
 ('Second largest distinct value','Read a JSON integer array and print its second-largest distinct value as JSON, or null if fewer than two distinct values exist.','easy','[{"input":"[4,1,9,9]","expected_output":"4","weight":2},{"input":"[3,3]","expected_output":"null","weight":1},{"input":"[-2,-5,-1]","expected_output":"-2","weight":1}]'::jsonb),
 ('Rotate array right','Read a JSON integer array, a semicolon, and non-negative integer k (example: [1,2,3];2). Rotate right by k and print compact JSON. Handle empty arrays and k larger than the array length.','easy','[{"input":"[1,2,3,4,5];2","expected_output":"[4,5,1,2,3]","weight":2},{"input":"[1,2];5","expected_output":"[2,1]","weight":1},{"input":"[];3","expected_output":"[]","weight":1}]'::jsonb),
 ('Word frequency','Read one line, split on whitespace, lowercase each word, and trim punctuation at each word boundary. Print a compact JSON object mapping each word to its count; keys must be in alphabetical order.','easy','[{"input":"Red blue red","expected_output":"{\"blue\":1,\"red\":2}","weight":2},{"input":"A, a!","expected_output":"{\"a\":2}","weight":1},{"input":"","expected_output":"{}","weight":1}]'::jsonb),
 ('Is one edit away','Read two strings separated by a semicolon. Print true if they are identical or differ by one insertion, deletion, or replacement of a single character; otherwise print false.','medium','[{"input":"pale;ple","expected_output":"true","weight":2},{"input":"pale;bake","expected_output":"false","weight":1},{"input":";x","expected_output":"true","weight":1}]'::jsonb),
 ('Find missing number','Read a JSON integer array containing distinct values from 0 through n with one value missing. Print the missing integer.','easy','[{"input":"[3,0,1]","expected_output":"2","weight":2},{"input":"[0,1]","expected_output":"2","weight":1},{"input":"[1]","expected_output":"0","weight":1}]'::jsonb),
 ('Longest common prefix','Read a JSON array of strings and print the longest prefix shared by all strings. Print an empty string when no prefix is shared.','easy','[{"input":"[\"flower\",\"flow\",\"flight\"]","expected_output":"fl","weight":2},{"input":"[\"dog\",\"racecar\",\"car\"]","expected_output":"","weight":1},{"input":"[\"only\"]","expected_output":"only","weight":1}]'::jsonb),
 ('Deduplicate sorted list','Read a JSON sorted integer array, remove duplicates while preserving order, and print compact JSON.','easy','[{"input":"[1,1,2,2,3]","expected_output":"[1,2,3]","weight":2},{"input":"[]","expected_output":"[]","weight":1},{"input":"[5,5]","expected_output":"[5]","weight":1}]'::jsonb),
 ('Anagram check','Read two strings separated by a semicolon. Print true when they contain the same letters after lowercasing and removing spaces; otherwise print false.','easy','[{"input":"listen;silent","expected_output":"true","weight":2},{"input":"hello;world","expected_output":"false","weight":1},{"input":"Dormitory;dirty room","expected_output":"true","weight":1}]'::jsonb),
 ('Maximum subarray sum','Read a non-empty JSON integer array and print the largest sum of any non-empty contiguous subarray.','medium','[{"input":"[-2,1,-3,4,-1,2,1,-5,4]","expected_output":"6","weight":2},{"input":"[-4,-2,-7]","expected_output":"-2","weight":1},{"input":"[5]","expected_output":"5","weight":1}]'::jsonb),
 ('Binary search index','Read a JSON sorted integer array, a semicolon, and target integer. Print the target index or -1 when it is absent.','medium','[{"input":"[-1,0,3,5,9,12];9","expected_output":"4","weight":2},{"input":"[1,2,3];4","expected_output":"-1","weight":1},{"input":"[2];2","expected_output":"0","weight":1}]'::jsonb),
 ('Group anagrams','Read a JSON string array. Group anagrams, order groups by the first input word in each group, sort words inside each group alphabetically, preserve every word, and print compact JSON.','medium','[{"input":"[\"eat\",\"tea\",\"tan\",\"ate\",\"nat\",\"bat\"]","expected_output":"[[\"ate\",\"eat\",\"tea\"],[\"nat\",\"tan\"],[\"bat\"]]","weight":2},{"input":"[]","expected_output":"[]","weight":1},{"input":"[\"abc\"]","expected_output":"[[\"abc\"]]","weight":1}]'::jsonb),
 ('Top k frequent values','Read a JSON integer array, a semicolon, and positive k. Print the k most frequent integers as compact JSON, ordered by frequency descending then value ascending.','medium','[{"input":"[1,1,1,2,2,3];2","expected_output":"[1,2]","weight":2},{"input":"[4,4,5];1","expected_output":"[4]","weight":1},{"input":"[1,2];2","expected_output":"[1,2]","weight":1}]'::jsonb),
 ('Product except self','Read a JSON integer array and print compact JSON where each position is the product of all other values. Do not use division.','medium','[{"input":"[1,2,3,4]","expected_output":"[24,12,8,6]","weight":2},{"input":"[-1,1,0,-3,3]","expected_output":"[0,0,9,0,0]","weight":1},{"input":"[2,3]","expected_output":"[3,2]","weight":1}]'::jsonb),
 ('Shortest path in grid','Read a JSON grid of 0=open and 1=blocked cells. From the top-left to bottom-right, move only up/down/left/right. Print the minimum number of moves, or -1 if no path exists.','hard','[{"input":"[[0,0,0],[1,1,0],[0,0,0]]","expected_output":"4","weight":2},{"input":"[[0,1],[1,0]]","expected_output":"-1","weight":2},{"input":"[[0]]","expected_output":"0","weight":1}]'::jsonb),
 ('LRU cache operations','Implement a least-recently-used cache and return outputs for get and put operations.','hard','[{"input":"capacity=2;put(1,1);put(2,2);get(1);put(3,3);get(2)","expected_output":"[1,-1]","weight":2},{"input":"capacity=1;put(1,1);put(2,2);get(1)","expected_output":"[-1]","weight":1},{"input":"capacity=0;put(1,1);get(1)","expected_output":"[-1]","weight":1}]'::jsonb),
 ('Merge k sorted lists','Read a JSON array of sorted integer arrays, merge them into one sorted integer array, and print compact JSON.','hard','[{"input":"[[1,4,5],[1,3,4],[2,6]]","expected_output":"[1,1,2,3,4,4,5,6]","weight":2},{"input":"[]","expected_output":"[]","weight":1},{"input":"[[],[0]]","expected_output":"[0]","weight":1}]'::jsonb)
 ,('Number of islands','Read a JSON grid of 0=water and 1=land. Count groups of land cells connected up/down/left/right and print the integer count.','medium','[{"input":"[[1,1,0],[0,1,0],[1,0,1]]","expected_output":"3","weight":2},{"input":"[[0,0],[0,0]]","expected_output":"0","weight":1},{"input":"[[1]]","expected_output":"1","weight":1}]'::jsonb)
 ,('Queue using two stacks','Read semicolon-separated commands enqueue(integer) and dequeue(). Implement FIFO using two stacks and print a compact JSON array of each dequeued value; ignore empty dequeues.','medium','[{"input":"enqueue(1);enqueue(2);dequeue();enqueue(3);dequeue();dequeue()","expected_output":"[1,2,3]","weight":2},{"input":"enqueue(5);dequeue()","expected_output":"[5]","weight":1},{"input":"dequeue()","expected_output":"[]","weight":1}]'::jsonb)
), inserted AS (
 INSERT INTO question_bank_items(company_id,visibility,title,kind,tags,published_revision)
 SELECT NULL,'platform',title,'coding',ARRAY['Problem Solving',difficulty],1 FROM seed RETURNING id,title
)
INSERT INTO question_bank_revisions(question_id,revision,title,kind,tags,definition,published_at)
SELECT inserted.id,1,seed.title,'coding',ARRAY['Problem Solving',seed.difficulty],jsonb_build_object('prompt',seed.prompt,'format','code','difficulty',seed.difficulty,'amara','Problem Solving','test_cases',seed.tests),now()
FROM inserted JOIN seed USING(title);

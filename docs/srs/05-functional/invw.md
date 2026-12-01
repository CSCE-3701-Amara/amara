# 5.3 INVW: Pipeline & Interviews

**Owner:** Ziad Eliwa | **Status:** In Review | **Last updated:** 2026-10-14 | **Jira:** AMARA-32

---

## 1. Overview

The INVW epic covers how Hiring Managers design and run a multi-stage interview pipeline shaped as a directed acyclic graph (DAG), and how Candidates are assessed, advanced, given feedback, rejected, or considered for a job offer after completing the pipeline. Its actors are the **Candidate**, **Interviewer**, **Hiring Manager**, and **System**. The Hiring Manager is the only human role that configures and administers the pipeline and records manual advancement decisions; Interviewers conduct assigned interviews and provide scorecards. This epic owns application status values and transitions and all notifications (see the boundary table in `requirements.md`).

## 2. Scope

**In scope**
- Pipeline design, assessment modules, live interviews, and versioning (3.1 to 3.4)
- Stage advancement, dashboard and insights, anonymity (3.5 to 3.7)
- Feedback and notifications (3.8)
- Assessment test execution and scoring (3.9)
- Candidate-facing pipeline progress view (3.10)
- Amara and Amarat skill crests (3.11)
- Finalist selection, offers, and post-pipeline decisions (3.12)

**Out of scope (owned elsewhere)**
- Company registration and verification, roles, and the permission matrix (AUTH)
- The Candidate's platform resume and profile (CAND)
- Initial Candidate screening and the decision to admit a Candidate to the interview pipeline; a separate epic owns this stage. INVW begins after that epic passes a Candidate to the published pipeline.
- Hiring configuration of a job posting: deadlines, capacity, Must-have and Nice-to-have criteria, finalist target (3.1-JOB)
- Cross-posting and company-level analytics (ANA reads INVW data and never writes it)
- Legal contract execution, onboarding, and payroll after an offer is accepted (Won't, future release)

---

## 3. Features and Functional Requirements

### 3.1 Pipeline Design

**Feature Description:** The Hiring Manager designs the interview pipeline of a posting as a DAG on a visual canvas, using stages connected by directed links.

**Preconditions:**
* The Hiring Manager is signed in and permitted to manage the posting (AUTH).
* The posting exists.

#### Functional Requirements

| ID | Requirement | Related Use Case |
|---|---|---|
| FR-INVW-001 | The system *SHALL* provide a canvas on which the Hiring Manager adds stages by drag and drop from a palette of module types, connects stages with directed links, and moves or deletes stages and links. | UC-INVW-001 |
| FR-INVW-002 | The system *SHALL* allow a stage to have several outgoing links, and *SHALL* make the next stages on all outgoing links available to a Candidate in parallel once the Candidate passes the stage. | UC-INVW-001 |
| FR-INVW-003 | The system *SHALL* allow a stage to have several incoming links, and *SHALL* make that stage available to a Candidate only after the Candidate has passed every stage linked into it. | UC-INVW-001 |
| FR-INVW-004 | The system *SHALL* allow a pipeline to have several entry stages (stages with no incoming link). | UC-INVW-001 |
| FR-INVW-005 | The system *SHALL* detect any cycle in a pipeline design and report the stages involved. | UC-INVW-001 |
| FR-INVW-006 | The system *SHALL* detect any stage that is not reachable from an entry stage, and report it. | UC-INVW-001 |
| FR-INVW-007 | The system *SHALL* detect any stage that has no unique name within the pipeline, no configured module, or no advancement rule (FR-INVW-051), and report it. | UC-INVW-001 |

### 3.2 Assessment Modules

**Feature Description:** A stage runs a module. The Hiring Manager chooses a predefined module, configures it, or builds a custom test in the Design Studio with AI assistance.

**Preconditions:**
* A pipeline design exists for the posting (3.1).
* For library-based modules, the problem library contains problems matching the chosen settings.

#### Functional Requirements

| ID | Requirement | Related Use Case |
|---|---|---|
| FR-INVW-008 | The system *SHALL* provide these individual assessment-module types, distinct from live interviews: coding problems, English proficiency exams, programming-language proficiency exams, asynchronous behavioral questions, video-recorded responses, and aptitude questions. | UC-INVW-002 |
| FR-INVW-009 | The system *SHALL* allow the Hiring Manager to configure a coding-problems module with the number of problems (at least 1), the difficulty of each problem or the difficulty mix, a maximum point value for each problem, and the selection mode: specific problems chosen from the library, or random problems drawn from the library. | UC-INVW-002 |
| FR-INVW-010 | The system *SHALL* give every Candidate in the same random-selection stage the same number of problems and the same difficulty mix. | UC-INVW-010 |
| FR-INVW-011 | The system *SHALL* allow the Hiring Manager to set an active time limit in minutes and a completion window in days for each individual assessment module; the completion window starts when the stage becomes available to the Candidate. Live-interview duration is configured separately (FR-INVW-023). | UC-INVW-002 |
| FR-INVW-012 | The system *SHALL* submit a Candidate's answers automatically when the module time limit expires. | UC-INVW-010 |
| FR-INVW-013 | The system *SHALL* email reminders to a Candidate with an unfinished assessment module 48, 24, 12, 6, and 1 hours before the applicable deadline (the earlier of the Candidate's completion-window deadline and the assessment's scheduled end time, as modified under FR-INVW-015), but only when the Candidate has not submitted and the reminder time falls before that deadline. | UC-INVW-010 |
| FR-INVW-014 | The system *SHALL* mark an assessment instance as missed when the Candidate's completion window or the assessment's scheduled end time expires without a started or submitted attempt, notify the Hiring Manager, and automatically reject the application with the missed module recorded as the reason, regardless of stage policy (FR-INVW-060). | UC-INVW-010 |
| FR-INVW-015 | The system *SHALL* allow the Hiring Manager to grant a Candidate with a started assessment instance additional active time or a later individual completion deadline, including an extension beyond the assessment's scheduled end time, and record the change and reason. | UC-INVW-010 |
| FR-INVW-016 | The system *SHALL* record a numeric score from 0 to 100 for every fully scored assessment instance and live interview. | UC-INVW-004, UC-INVW-010 |
| FR-INVW-017 | The system *SHALL* allow the Hiring Manager to build a custom test module in a design studio using multiple-choice, short-text, long-text, and code questions. | UC-INVW-003 |
| FR-INVW-018 | The system *SHALL* offer AI assistance in the design studio that drafts questions from the Hiring Manager's description of the skill and difficulty. | UC-INVW-003 |
| FR-INVW-019 | The system *SHALL* not make AI-drafted questions available to Candidates until the Hiring Manager has reviewed and approved each one. | UC-INVW-003 |
| FR-INVW-119 | The system *SHALL* let a Hiring Manager request a complete pipeline graph from the job description, one or more seniority levels, and optional natural-language instructions; the system shall use only modules owned by the company and interviewers selected by that manager, return a connected valid graph to the editor as an unsaved draft, and leave every stage on manual advancement until the manager edits, saves, and publishes it. | UC-INVW-018 |
| FR-INVW-120 | Before each employer-facing AI authoring or recommendation request, the system *SHALL* require explicit confirmation that the displayed job, role, module, or question data will be sent to the configured external provider; generation failure shall leave the current editor state unchanged. | UC-INVW-003, UC-INVW-018 |
| FR-INVW-121 | The system *SHALL* require a Candidate's explicit opt-in before sending a submitted written or code response, its question, and its evaluation criteria to an AI provider for reviewer assistance; the system shall exclude system-held identity fields and private coding tests, generate no score or hiring decision, queue the work for a worker, and require human review and company approval before candidate-facing feedback is released. | UC-INVW-019 |
| FR-INVW-122 | The system *SHALL* recommend coding questions only from eligible published company or platform question versions, send no private test cases or expected outputs to the provider, and require a manager to choose recommended versions before they are added to a module draft. | UC-INVW-003 |
| FR-INVW-020 | The system *SHALL* allow the Hiring Manager to assign points and an answer key to each closed question in an assessment module, and *SHALL* score those questions automatically. | UC-INVW-002, UC-INVW-003, UC-INVW-010 |
| FR-INVW-021 | The system *SHALL* allow the Hiring Manager to assign each open-ended written question to themselves or an Interviewer assigned to the stage, route each submitted answer to that grader, and limit awarded points to the question's configured maximum. | UC-INVW-002, UC-INVW-003, UC-INVW-010 |
| FR-INVW-022 | The system *SHALL* allow the Hiring Manager to save a custom module to the company's library for reuse in other postings. | UC-INVW-003 |

### 3.3 Live Interviews Module

**Feature Description:** A stage can be a live interview with an Interviewer or a Hiring Manager, held online through an external video-meeting provider. The platform schedules it and records who conducted it, when, and the notes and scorecard.

**Preconditions:**
* The stage is configured as a live interview with at least one assigned Interviewer or Hiring Manager.
* The external video-meeting provider is reachable (see EXT).
* The Candidate has reached the stage.

#### Functional Requirements

| ID | Requirement | Related Use Case |
|---|---|---|
| FR-INVW-023 | The system *SHALL* allow the Hiring Manager to add a live-interview stage, specifying its duration in minutes and one or more assigned Interviewers or Hiring Managers; this stage is not an individual assessment module. Its scheduled start and end times are set as part of the pipeline stage configuration (FR-INVW-094). | UC-INVW-004 |
| FR-INVW-024 | The system *SHALL* allow the Hiring Manager to define an evaluation rubric for a live-interview stage as a list of criteria, each scored from 1 to 5. | UC-INVW-004 |
| FR-INVW-025 | The system *SHALL* allow an assigned Interviewer to publish available time slots for a live interview. | UC-INVW-004 |
| FR-INVW-026 | The system *SHALL* allow the Candidate to select one published slot that starts and ends within the live-interview stage's scheduled start and end times, and *SHALL* then create the online meeting through the external provider and confirm the slot. | UC-INVW-004 |
| FR-INVW-027 | The system *SHALL* send the meeting time and join link to the Candidate and the assigned Interviewer by email and in the platform within 10 minutes of confirmation. | UC-INVW-004 |
| FR-INVW-028 | The system *SHALL* remind the Candidate and the Interviewer 24 hours and 1 hour before a live interview starts. | UC-INVW-004 |
| FR-INVW-029 | The system *SHALL* show every meeting time in the time zone of the person viewing it. | UC-INVW-004 |
| FR-INVW-030 | The system *SHALL* allow a Candidate to reschedule a live interview up to 2 times, no later than 24 hours before its start and within the live-interview stage's scheduled date range. | UC-INVW-004 |
| FR-INVW-031 | The system *SHALL* record for each live interview the assigned Interviewer or Interviewers, the scheduled start and end, and the outcome (held, Candidate absent, or Interviewer absent). | UC-INVW-004 |
| FR-INVW-032 | The system *SHALL* allow an assigned Interviewer to write and save timestamped notes on a live interview during and after it. | UC-INVW-004 |
| FR-INVW-033 | The system *SHALL* show Interviewer notes only to the Hiring Manager and the Interviewers assigned to that stage, never to the Candidate. | UC-INVW-004 |
| FR-INVW-034 | The system *SHALL* track whether each assigned Interviewer has submitted a rating for every rubric criterion and a written recommendation within 48 hours of the live interview, remind an Interviewer whose scorecard is missing, and notify the Hiring Manager when a scorecard remains missing at 48 hours. The Hiring Manager may waive a missing scorecard with a recorded reason. | UC-INVW-004 |
| FR-INVW-035 | The system *SHALL* calculate a live-interview score after every assigned scorecard is submitted or waived and at least one scorecard is submitted: it SHALL average all submitted rubric ratings and normalize the mean to 0–100 using ((mean rating − 1) / 4) × 100, rounded to the nearest whole number. If none is submitted, the System *SHALL* leave the score unset and hold the Candidate for the Hiring Manager's decision. | UC-INVW-004 |
| FR-INVW-036 | The system *SHALL* hold a Candidate for the Hiring Manager's decision and notify the Hiring Manager when a live interview outcome is "Candidate absent" or "Interviewer absent". | UC-INVW-004 |

### 3.4 Pipeline Versioning

**Feature Description:** A posting can have several saved pipeline versions, exactly one of which is published. Publishing a version changes the version used for new applications; existing applications stay pinned to their assigned version. A read-only preview shows active application counts and suggested stage matches.

**Preconditions:**
* At least one saved pipeline version exists for the posting.
* The version being published passes all configured validation checks.

#### Functional Requirements

| ID | Requirement | Related Use Case |
|---|---|---|
| FR-INVW-037 | The system *SHALL* allow the Hiring Manager to save multiple versions of a posting's pipeline, each with a sequential version number. | UC-INVW-005 |
| FR-INVW-038 | The system *SHALL* keep exactly one version published once a first version has been published, and *SHALL* unpublish the previously published version when another is published. | UC-INVW-005 |
| FR-INVW-039 | The system *SHALL* permit publication of a version only if it passes the checks in FR-INVW-005, FR-INVW-006, FR-INVW-007, FR-INVW-072, FR-INVW-082, FR-INVW-094, and FR-INVW-095, and *SHALL* list every failed check. | UC-INVW-005 |
| FR-INVW-040 | The system *SHALL* create a new draft version when the Hiring Manager edits the published version, and *SHALL* keep the published version in force until the new version is published. | UC-INVW-005 |
| FR-INVW-041 | The system *SHALL* record, for every application in the pipeline, the pipeline version it is running on and its current stage or stages. | UC-INVW-005 |
| FR-INVW-042 | The system *SHALL* show the Hiring Manager, for each version, the Candidates running on it and the stage each one is in. | UC-INVW-005 |
| FR-INVW-043 | The system *SHALL* keep every admitted application pinned to the pipeline version assigned to it, even when a newer version is published. New applications use the newly published version. | UC-INVW-005 |
| FR-INVW-044 | The system *SHALL* provide a read-only publication preview showing active application counts by current stage and any suggested stage matches in the new version. The preview *SHALL* state that publication does not move active applications. | UC-INVW-005 |
| FR-INVW-045 | The system *SHALL* preserve each pinned application's stage assignments, completed results, and advancement rules when another pipeline version is published. | UC-INVW-005 |
| FR-INVW-046 | Publishing a new version *SHALL NOT* require destination-stage mappings for active applications; those applications remain on their assigned version. | UC-INVW-005 |
| FR-INVW-047 | Publishing a new version *SHALL NOT* require a decision about whether added stages apply to active applications; those applications remain on their assigned version. | UC-INVW-005 |
| FR-INVW-048 | Changed stages, thresholds, or advancement rules in a newly published version *SHALL* apply to applications assigned to that version and *SHALL NOT* re-evaluate applications pinned to an earlier version. | UC-INVW-005 |
| FR-INVW-049 | The system *SHALL NOT* notify an active Candidate to complete an additional stage solely because a newer pipeline version was published. | UC-INVW-005 |
| FR-INVW-050 | The system *SHALL* record each publication's actor, time, and previous and new version numbers, while leaving active applications assigned to their existing versions. | UC-INVW-005 |

### 3.5 Stage Advancement

**Feature Description:** Each stage decides in one of three ways whether a Candidate advances: a Hiring Manager decision, an automatic score threshold, or automatic completion.

**Preconditions:**
* A pipeline is published and Candidates are in progress.

#### Functional Requirements

| ID | Requirement | Related Use Case |
|---|---|---|
| FR-INVW-051 | The system *SHALL* require every stage to have exactly one advancement rule: manual decision, automatic score threshold, or automatic on completion. | UC-INVW-006 |
| FR-INVW-052 | The system *SHALL* hold completed behavioral submissions, including recorded video and held live interviews, for a Hiring Manager pass or reject decision without a numerical score. Other manual stages also hold for a Hiring Manager decision. | UC-INVW-006 |
| FR-INVW-053 | The system *SHALL* allow only the Hiring Manager to record manual pass or reject decisions; Interviewers provide scorecards only (FR-INVW-034). | UC-INVW-006 |
| FR-INVW-054 | A score threshold *SHALL* be applied only to finalized, valid evaluation evidence. Coding stages configured for manual review *SHALL* wait for the Hiring Manager. For automatic coding decisions the system *SHALL* count questions meeting their published minimum_cases_passed and compare that count with the published minimum_tests_passed. Other score thresholds compare the final score with the configured threshold. | UC-INVW-006 |
| FR-INVW-055 | The system *SHALL* require the Hiring Manager to choose, for each threshold stage, whether a Candidate below the threshold is rejected automatically or held for the Hiring Manager's decision, with "held for decision" as the default. | UC-INVW-006 |
| FR-INVW-056 | The system *SHALL* pass a Candidate automatically when a module governed by the completion rule is completed. Missed, behavioral, and coding outcomes follow FR-INVW-060, FR-INVW-052, and FR-INVW-054 respectively. | UC-INVW-006 |
| FR-INVW-057 | A pass or rejection *SHALL* be final. The system *SHALL* persist the first terminal decision atomically, return it on retry or conflict with another decision, and prevent repeated transition side effects. The AMARA-1263 implementation brief supersedes the earlier automatic-decision override rule and retains manual decisions for held stages. | UC-INVW-006 |
| FR-INVW-058 | The system *SHALL* record the Candidate, stage assignment, decision, decision type, decider, timestamp, reason where applicable, and score where applicable. | UC-INVW-006 |
| FR-INVW-059 | The system *SHALL* allow the Hiring Manager to pass or reject several selected Candidates of one stage in a single action. | UC-INVW-006 |
| FR-INVW-060 | A missed module *SHALL* reject the application regardless of the stage policy, with the missed module recorded as the reason. On any rejection, the system *SHALL* set the application to Rejected, remove the Candidate from active stages, and start rejection feedback (FR-INVW-080). | UC-INVW-006 |

### 3.6 Pipeline Dashboard and Insights

**Feature Description:** The Hiring Manager sees the pipeline graphically, with Candidate counts, rankings, and system-generated insights that support, but do not replace, human decisions.

**Preconditions:**
* A pipeline is published and at least one Candidate is active in a stage.

#### Functional Requirements

| ID | Requirement | Related Use Case |
|---|---|---|
| FR-INVW-061 | The system *SHALL* show the Hiring Manager a graphical view of the published pipeline with, for each stage, the number of Candidates currently in it and the numbers who passed and were rejected. | UC-INVW-007 |
| FR-INVW-062 | The system *SHALL* list the Candidates of a selected stage ranked by module score, with filters for score range, Nice-to-have score, and pending decision. | UC-INVW-007 |
| FR-INVW-063 | The system *SHALL* show, for each Candidate, the score at every completed stage and the percentile relative to the other Candidates at the same stage. | UC-INVW-007 |
| FR-INVW-064 | The system *SHALL* generate for each Candidate a summary of strengths and weaknesses based on performance across the sequence of completed modules, labelled as system-generated and shown with the scores it is based on. | UC-INVW-007 |
| FR-INVW-065 | The system *SHALL* exclude name, photo, gender, age, nationality, and contact details from the data used to rank Candidates and generate insights. | UC-INVW-007 |
| FR-INVW-066 | The system *SHALL* allow the Hiring Manager to record pass and reject decisions (FR-INVW-052) directly from the dashboard. | UC-INVW-007 |
| FR-INVW-067 | The system *SHALL* show the Hiring Manager the number of active Candidates compared with the posting's finalist target when that target is configured in JOB. | UC-INVW-007 |
| FR-INVW-068 | The system *SHALL* suggest, for a selected stage, a cut-off score expected to bring the number of active Candidates to the finalist target, and show how many would pass at that cut-off. | UC-INVW-007 |
| FR-INVW-069 | The system *SHALL* allow the Hiring Manager to compare up to 4 selected Candidates side by side. | UC-INVW-007 |

### 3.7 Anonymity

**Feature Description:** The Hiring Manager can hide Candidate identity from hiring staff until a chosen point in the pipeline.

**Preconditions:**
* A pipeline is being designed (3.1).

#### Functional Requirements

| ID | Requirement | Related Use Case |
|---|---|---|
| FR-INVW-070 | The system *SHALL* allow the Hiring Manager to enable anonymity for a pipeline and to select an identity-reveal point: a stage of the pipeline or the Finalist list. | UC-INVW-008 |
| FR-INVW-071 | The system *SHALL*, before a Candidate reaches the reveal point, replace the Candidate's name, photo, email, phone number, personal links, date of birth, gender, nationality, and address with a system-assigned anonymous identifier for Hiring Managers and Interviewers in every view, including resume copies, the dashboard, scorecards, and notes. | UC-INVW-008 |
| FR-INVW-072 | When anonymity is enabled, the system *SHALL* require the identity-reveal point to occur strictly before every live-interview or video-recorded response stage on every path, and *SHALL* reject a pipeline if any path reaches an incompatible stage at or before the reveal point. | UC-INVW-008 |
| FR-INVW-073 | The system *SHALL* reveal a Candidate's identity when the Candidate reaches the reveal point, *SHALL* not hide it again, and *SHALL* record the time of the reveal. | UC-INVW-008 |
| FR-INVW-074 | The system *SHALL* tell the Candidate, in the application view, that identity is hidden from the employer in the early stages, without naming the reveal point. | UC-INVW-008 |

### 3.8 Feedback and Notifications

**Feature Description:** Candidates receive feedback after each module, an email when they advance, and a detailed feedback report if they are rejected. Feedback can be written by a person, generated by AI, or both.

**Preconditions:**
* The Candidate has completed a module, advanced, or been rejected.

#### Functional Requirements

| ID | Requirement | Related Use Case |
|---|---|---|
| FR-INVW-075 | The system *SHALL* require the Hiring Manager to choose, for each stage, a feedback mode: human-written, AI-generated, or AI-generated with human approval before release (default). | UC-INVW-009 |
| FR-INVW-076 | The system *SHALL* release module feedback to the Candidate by email and in the platform within 10 minutes of module completion (AI-generated mode) or of the author's approval or submission (the other modes). | UC-INVW-009 |
| FR-INVW-077 | The system *SHALL* exclude from all feedback the test questions, answer keys, thresholds, and the data or identity of other Candidates. | UC-INVW-009 |
| FR-INVW-078 | The system *SHALL* label AI-generated feedback as AI-generated when shown to the Candidate. | UC-INVW-009 |
| FR-INVW-079 | The system *SHALL* email the Candidate within 10 minutes of being passed to a next stage, naming that stage. | UC-INVW-009 |
| FR-INVW-080 | The system *SHALL*, within 24 hours of a rejection, produce rejection feedback containing an overall summary, the outcome of each completed module with at least one strength or one area for improvement drawn from that module's results, and at least one recommended action. | UC-INVW-009 |
| FR-INVW-081 | The system *SHALL* require the Hiring Manager to choose a rejection-feedback mode per pipeline (the same three modes as FR-INVW-075) and *SHALL* release rejection feedback by email and in the platform according to it. | UC-INVW-009 |

### 3.9 Assessment Test Execution and Scoring

**Feature Description:** The system creates a stable Candidate-specific test instance from the published module configuration, enforces its time limits, records submissions, and produces a score after all required grading is complete.

**Preconditions:**
* The Candidate has reached an individual assessment stage in the published pipeline.
* The stage has a configured module, content, and scoring method.

#### Functional Requirements

| ID | Requirement | Related Use Case |
|---|---|---|
| FR-INVW-082 | For every individual assessment module, the system *SHALL* let the Hiring Manager select or author at least one problem, question, or prompt, configure its supported response mode and a scoring method (answer key, external code evaluator, or assigned human grader), and block pipeline publication with the stage and missing configuration identified if any item is absent. | UC-INVW-001, UC-INVW-002, UC-INVW-003, UC-INVW-005 |
| FR-INVW-083 | When an individual assessment stage becomes available, the system *SHALL* create one test instance for that Candidate and stage assignment from the published module configuration; reopening the assignment *SHALL* return the same instance and selected content. | UC-INVW-010 |
| FR-INVW-084 | For a timed test instance, the system *SHALL* start the active time limit when the Candidate first opens the instance, display the remaining time, and continue the timer while the Candidate navigates away or disconnects. | UC-INVW-010 |
| FR-INVW-085 | When a test instance's active time limit expires or its applicable completion deadline is reached while the instance is in progress and unsubmitted, the system *SHALL* submit the latest saved answers automatically. The applicable deadline is the earlier of the Candidate's completion-window deadline and the scheduled assessment end time, as modified by any individual extension recorded under FR-INVW-015. | UC-INVW-010 |
| FR-INVW-086 | For a point-based assessment module, the system *SHALL* calculate the module score as 100 multiplied by total points earned divided by total points available, rounded to the nearest whole number. | UC-INVW-010 |
| FR-INVW-087 | For each coding-problem answer, the system *SHALL* submit the Candidate's code and the problem's test cases to a configured external code-evaluation provider and use valid test-case outcomes to determine points under the problem's scoring method. If no valid result is returned, the system *SHALL* keep the instance pending and not assign a zero score. Provider interface details are an open item in `docs/srs/TBD.md` (TBD-004). | UC-INVW-010 |
| FR-INVW-088 | The system *SHALL* withhold answer keys, coding test cases, and grading rubrics from the Candidate's assessment view while the Candidate can still submit answers. | UC-INVW-010 |
| FR-INVW-089 | A test instance with open-ended written answers *SHALL* remain pending human grading until every answer has been graded; the system *SHALL NOT* mark it fully scored or evaluate an automatic advancement rule before grading is complete. | UC-INVW-010 |
| FR-INVW-090 | The system *SHALL* accept one final submission per test instance and make its responses uneditable after submission or automatic submission. | UC-INVW-010 |
| FR-INVW-091 | The system *SHALL* let the Hiring Manager configure question-based English, programming-language, asynchronous behavioral, and aptitude modules by setting the question count and selecting or authoring each question, its response format, and its scoring method. | UC-INVW-002, UC-INVW-010 |
| FR-INVW-092 | The system *COULD* provide an LLM-paired programming module that presents a configured coding task, lets the Candidate exchange text with the LLM during the active time limit, and saves the conversation and final code with the test instance. The LLM supports the Candidate and does not determine the assessment score. | UC-INVW-013 |
| FR-INVW-093 | For a video-recorded response module, the system *SHALL* present each configured prompt, let the Candidate record and submit a video response for each prompt within the time limits, and attach each recording to the test instance for assigned human grading. | UC-INVW-002, UC-INVW-010 |
| FR-INVW-094 | The system *SHALL* require the Hiring Manager to set a scheduled start and end time for every assessment stage, including live-interview stages, and *SHALL* require the end time to be later than the start time. Candidates may start an assessment or select a live-interview slot only within this interval; a started individual test may finish under its Candidate-specific deadline or an extension recorded under FR-INVW-015. | UC-INVW-001, UC-INVW-004, UC-INVW-005, UC-INVW-010 |
| FR-INVW-095 | The system *SHALL* prevent pipeline publication unless the scheduled start time of each first individual assessment stage on every path through the pipeline is later than the posting's application deadline (FR-JOB-091). Live-interview stages are not individual assessment stages for this check. | UC-INVW-005 |
| FR-INVW-096 | The system *SHALL* let the Hiring Manager apply a new score threshold, including the suggested cut-off in FR-INVW-068, to a threshold-based stage from the dashboard after reviewing Candidate performance insights; the system *SHALL* preview the affected Candidates, record the previous and new threshold and change time, and recalculate outcomes for Candidates still waiting at that stage. The system *SHALL NOT* reverse a previously granted pass or reopen a terminal decision. | UC-INVW-006, UC-INVW-007 |

### 3.10 Candidate Pipeline Progress View

**Feature Description:** Each Candidate can see the full published pipeline and their own progress through it, including the stage or stages they are currently in.

**Preconditions:**
* The Candidate's application has been passed from the separate initial-screening epic into a published INVW pipeline.

#### Functional Requirements

| ID | Requirement | Related Use Case |
|---|---|---|
| FR-INVW-097 | The system *SHALL* show each Candidate the complete stage graph for the published pipeline version their application is running on, identify their current stage or stages, distinguish their completed, active, and upcoming/locked stages, and identify Amarat awarded for passed stages (FR-INVW-103). The view *SHALL* show only that Candidate's progress and *SHALL NOT* expose other Candidates' data, Hiring Manager notes, or advancement thresholds. | UC-INVW-014 |

### 3.11 Amara and Amarat Skill Crests

**Feature Description:** An Amara is a named, personified crest for a defined skill; Amarat are the crests earned by a Candidate on passing an associated assessment stage. Each crest has configurable proficiency levels and evidence-based descriptions of strengths and areas for development.

#### Functional Requirements

| ID | Requirement | Related Use Case |
|---|---|---|
| FR-INVW-098 | The system *SHALL* associate every predefined individual assessment-module type with one or more built-in Amara definitions, each with a unique name, crest representation, skill domain, and description. | UC-INVW-002, UC-INVW-015 |
| FR-INVW-099 | For every custom test module and live-interview rubric, the system *SHALL* let the Hiring Manager select built-in Amarat or create custom Amara definitions with a unique name, crest representation, skill domain, and description; map each scored question or rubric criterion to exactly one selected Amara; require each assigned Amara to have at least one mapped item; and block publication if any mapping is missing. | UC-INVW-003, UC-INVW-004, UC-INVW-005, UC-INVW-015 |
| FR-INVW-100 | For each Amara, the system *SHOULD* provide at least two ordered levels with unique labels and non-overlapping score ranges that cover all scores from 0 to 100; each level *SHOULD* have a skill-specific description, strengths, and areas for development. Built-in level scales are system-defined; the Hiring Manager may configure the number, labels, ranges, and descriptions of levels for custom Amarat. Amara level bands are separate from stage advancement thresholds (FR-INVW-051, FR-INVW-054). | UC-INVW-015 |
| FR-INVW-101 | The system *SHOULD* calculate a separate 0–100 score for each Amara from only its mapped evidence, using earned/available points for point-scored items and the normalized ratings for mapped live-interview criteria (FR-INVW-035, FR-INVW-086), and assign the level whose configured band contains that score. | UC-INVW-016 |
| FR-INVW-102 | When a Candidate passes an assessment stage, the system *SHALL* award each Amara assigned to that stage; it *SHALL NOT* award Amarat for a failed or held stage. If no numeric level is available, the Candidate still receives the Amara crest without a level. | UC-INVW-006, UC-INVW-016 |
| FR-INVW-103 | The system *SHOULD* show each awarded Amara's crest, name, skill domain, level, level description, Candidate-specific strengths and areas for development, and the mapped assessment evidence supporting them. Descriptions *SHOULD* concern assessed skills and *SHOULD NOT* assert unsupported personality traits. | UC-INVW-014, UC-INVW-016 |
| FR-INVW-104 | The system *SHALL* retain each Amara award event with the Candidate, Amara definition, source stage, pass decision, and award time, even when the Candidate earns the same Amara again. | UC-INVW-016 |
| FR-INVW-105 | If the same Amara is awarded more than once, the system *SHOULD* show the highest earned level and preserve the history of all awards. It *SHOULD* retain the definition/level-scale version used for each award and not retroactively change prior award details when a custom definition is edited. | UC-INVW-016 |
| FR-INVW-106 | The system *SHALL* associate every custom Amara definition and every Amara award with the Company that owns the assessment's posting. Candidate views *SHALL* identify the Company for each Amara award, and Company Hiring Managers *SHALL* only access Amara awards for Candidates/applications they are authorized to manage (AUTH). | UC-INVW-015, UC-INVW-016 |

### 3.12 Finalists and Offers

**Feature Description:** Candidates who pass every assessment stage in the published pipeline become Finalists. The Hiring Manager reviews the Finalist list, makes offers against the posting's open positions, and rejects Finalists who will not receive an offer. Candidates accept or decline offers in the platform.

**Preconditions:**
* A pipeline is published for the posting.
* At least one Candidate has passed every assessment stage in that pipeline.
* The posting's open-position capacity is available from JOB.

#### Functional Requirements

| ID | Requirement | Related Use Case |
|---|---|---|
| FR-INVW-107 | When a Candidate has passed every assessment stage on every path of the Candidate's published pipeline, the system *SHALL* set the application status to "Finalist" and add the Candidate to the posting's Finalist list. | UC-INVW-017 |
| FR-INVW-108 | The system *SHALL* order the Finalist list by descending mean score across each Finalist's completed assessment modules and live interviews with numeric scores, show the Candidate insights defined in FR-INVW-064, and allow ordering by the score of any individual completed stage. A Finalist with no numeric stage scores *SHALL* be shown without a mean score and ordered after Finalists with numeric scores. | UC-INVW-017 |
| FR-INVW-109 | The system *SHALL* allow the Hiring Manager to create an offer for a Finalist containing the job title from the posting, a compensation summary, a proposed start date, a response deadline later than the offer-creation time, and an optional message; on creation, the system *SHALL* set the offer and application status to "Offer Pending". | UC-INVW-017 |
| FR-INVW-110 | The system *SHALL* deliver each offer to the Candidate by email and in the platform. | UC-INVW-017 |
| FR-INVW-111 | The system *SHALL* allow a Candidate to accept or decline a pending offer in the platform before its response deadline. | UC-INVW-017 |
| FR-INVW-112 | The system *SHALL* record the Candidate's offer response and timestamp, set the offer and application status to "Offer Accepted" or "Offer Declined", and notify the Hiring Manager within 10 minutes. | UC-INVW-017 |
| FR-INVW-113 | When a pending offer reaches its response deadline without a response, the system *SHALL* set the offer and application status to "Offer Expired" and notify the Candidate and Hiring Manager. | UC-INVW-017 |
| FR-INVW-114 | The system *SHALL* allow the Hiring Manager to extend the response deadline of a pending offer to a later time, provided the current response deadline has not passed. | UC-INVW-017 |
| FR-INVW-115 | The system *SHALL* allow the Hiring Manager to withdraw a pending offer, set the offer status to "Withdrawn", return the application status to "Finalist", and notify the Candidate. | UC-INVW-017 |
| FR-INVW-116 | Before an offer is sent, the system *SHALL* compare the number of pending and accepted offers for the posting, including the proposed offer, with the posting's open-position capacity; if the offer would cause the count to exceed capacity, the system *SHALL* warn the Hiring Manager and require explicit confirmation to proceed. | UC-INVW-017 |
| FR-INVW-117 | The system *SHALL* allow the Hiring Manager to reject Finalists individually or in bulk, set each affected application status to "Rejected", and start rejection feedback according to FR-INVW-080 and FR-INVW-081. | UC-INVW-017 |
| FR-INVW-118 | The system *SHALL* allow at most one pending offer per Candidate per posting. | UC-INVW-017 |

---
## 4. Business Rules

* **Pipeline responsibility:** The Hiring Manager configures and administers the pipeline and makes manual advancement decisions. Interviewers provide assigned notes and scorecards but do not decide advancement (AUTH; FR-INVW-032, FR-INVW-034, FR-INVW-053).
* **Ownership boundaries:** JOB owns posting criteria, including locking Must-have criteria after the first application (FR-JOB-097). Initial screening and pipeline admission belong to JOB. INVW begins after JOB admits a Candidate to the published pipeline. Application status names and transitions are owned by INVW.
* **Scoring and advancement:** They are separate decisions. Closed questions use answer keys (FR-INVW-020); coding uses the external evaluator (FR-INVW-087); open-ended responses, video responses, and live interviews use human grading or scorecards (FR-INVW-021, FR-INVW-034, FR-INVW-093). AI drafting, insights, and feedback do not score Candidates or decide outcomes (FR-INVW-018, FR-INVW-064, FR-INVW-076). Advancement uses the rule configured for the stage (FR-INVW-051, FR-INVW-052, FR-INVW-054, FR-INVW-055, FR-INVW-056).
* **Assessment dates:** Each assessment stage has a valid scheduled start/end interval; the first exam on every pipeline path starts after the posting deadline (FR-INVW-039, FR-INVW-094, FR-INVW-095).
* **Pipeline versions:** Exactly one version is published at a time. Existing applications remain pinned to their assigned version when a new version is published (FR-INVW-043–050).
* **Identity and feedback:** Identity visibility follows the anonymity and reveal rules (FR-INVW-071, FR-INVW-072, FR-INVW-073). Feedback uses the configured mode and respects its content restrictions (FR-INVW-075, FR-INVW-077, FR-INVW-078, FR-INVW-081).
* **Finalist qualification:** A Candidate becomes a Finalist only after passing every assessment stage on every path in the Candidate's published pipeline (FR-INVW-107). The JOB finalist target is a planning target and does not limit the number of Candidates added to the Finalist list.
* **Posting capacity and offers:** JOB owns the posting's open-position capacity; INVW reads that value and does not configure it. Capacity checks count pending and accepted offers, not declined, expired, or withdrawn offers (FR-INVW-109, FR-INVW-113, FR-INVW-115, FR-INVW-116). An over-capacity offer may proceed only after the Hiring Manager explicitly confirms the warning.
* **Finalist and offer status transitions:** Passing every stage sets the application to Finalist; issuing an offer sets it to Offer Pending; acceptance, decline, or expiry sets it to Offer Accepted, Offer Declined, or Offer Expired, respectively. Withdrawing a pending offer sets the offer status to Withdrawn and returns the application to Finalist. The Hiring Manager may separately set a Finalist's application to Rejected (FR-INVW-107, FR-INVW-109, FR-INVW-112, FR-INVW-113, FR-INVW-115, FR-INVW-117).
* **Finalist ranking:** The default mean is calculated from completed assessment modules and live interviews with numeric scores; unscored stages are omitted, and Candidates with no numeric scores have no mean (FR-INVW-108). This ranking and the insights support, but do not replace, the Hiring Manager's offer and rejection decisions.
* **Offer eligibility:** Only a Candidate with Finalist application status may receive a new offer. A Candidate may have no more than one pending offer for the same posting (FR-INVW-118).

## 5. Error Handling

* **Invalid pipeline:** block publication and list every failed check with the stage or link concerned (FR-INVW-039).
* **Pipeline publication:** show the read-only impact preview, then publish the new version for new applications; active applications remain pinned (FR-INVW-043–050).
* **Meeting creation failure:** retry 3 times within 15 minutes. If it still fails, keep the slot unconfirmed and notify the Candidate and Interviewer to pick another time.
* **Code-evaluation provider failure:** retain submitted code and keep the assessment pending; do not interpret an unavailable or invalid provider result as a failed test case (FR-INVW-087; provider interface details are tracked in `docs/srs/TBD.md` (TBD-004)).
* **Email delivery failure:** retry up to 3 times, show the notification in the platform regardless, and flag the failure to the Hiring Manager when the email concerns a decision.
* **Offer notification failure:** retain the offer and response/expiry state, retry failed email delivery up to 3 times, and show offer notices and responses in the platform. A failure to notify the Hiring Manager about a response or the Candidate/Hiring Manager about expiry is flagged for retry; it does not reverse the recorded state (FR-INVW-110, FR-INVW-112, FR-INVW-113, FR-INVW-115).
* **Offer deadline elapsed:** reject an accept, decline, extension, or withdrawal request submitted at or after the response deadline; expire the pending offer and apply the expiry notifications and statuses (FR-INVW-111, FR-INVW-113, FR-INVW-114, FR-INVW-115).
* **Offer already pending:** do not create a second pending offer for the same Candidate and posting; show the Hiring Manager the existing offer and its status (FR-INVW-118).
* **Posting capacity unavailable:** do not send an offer if the posting's open-position capacity cannot be read; identify the posting and report that its capacity is unavailable.
* **AI generation failure (feedback, insights, design-studio drafts):** do not release partial output. Hold the item and notify the Hiring Manager to write it manually.
* **Two simultaneous decisions on the same Candidate and stage:** record the first, reject the second, and show the second decider the recorded decision.
* **Access to identity before the reveal point:** deny the request and log the attempt (FR-INVW-071).

---

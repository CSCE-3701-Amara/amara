"use client";
import { useState, type FormEvent } from "react";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import {
  ProductHeading,
  EmptyState,
  WorkspaceFooter,
} from "@/shared/ui/product-ui";
import e from "@/shared/ui/editor.module.css";
import {
  archiveQuestion,
  createQuestion,
  publishQuestion,
  updateQuestion as updateBankQuestion,
} from "../api/invw.api";
import type { BankQuestion, ModuleDefinition, Question } from "../types/invw.types";

type QuestionDraft = { title: string; tags: string; question: Question };

const questionFormats: Record<ModuleDefinition["type"], Question["format"][]> = {
  coding: ["code"],
  programming_language: ["code", "multiple_choice", "short_text", "long_text"],
  behavioral: ["short_text", "long_text", "multiple_choice"],
  recorded_video: ["video"],
  english: ["multiple_choice", "short_text", "long_text"],
  aptitude: ["multiple_choice", "short_text", "long_text"],
};

const assessmentTypes = Object.keys(questionFormats) as ModuleDefinition["type"][];

function emptyDraft(type: ModuleDefinition["type"]): QuestionDraft {
  const format = questionFormats[type][0];
  return {
    title: "",
    tags: "",
    question: { prompt: "", format },
  };
}

export function QuestionBank() {
  const [search, setSearch] = useState("");
  const [kind, setKind] = useState("");
  const [editing, setEditing] = useState("");
  const [draftType, setDraftType] = useState<ModuleDefinition["type"]>("behavioral");
  const [draft, setDraft] = useState<QuestionDraft>();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<Error>();
  const resource = useApiResource<BankQuestion[]>(
    `/v1/modules/bank/questions?q=${encodeURIComponent(search)}&type=${encodeURIComponent(kind)}`,
  );

  function updateQuestion(patch: Partial<Question>) {
    setDraft((current) => current && ({
      ...current,
      question: { ...current.question, ...patch },
    }));
  }

  function openNew() {
    setDraftType("behavioral");
    setDraft(emptyDraft("behavioral"));
    setEditing("new");
    setError(undefined);
  }

  function openEdit(item: BankQuestion) {
    setDraftType(item.type);
    setDraft({
      title: item.title,
      tags: item.tags.join(", "),
      question: structuredClone(item.question),
    });
    setEditing(item.id);
    setError(undefined);
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!draft || saving) return;
    setSaving(true);
    setError(undefined);
    const body = {
      title: draft.title.trim(),
      type: draftType,
      tags: draft.tags.split(",").map((tag) => tag.trim()).filter(Boolean),
      question: draft.question,
    };
    try {
      if (editing === "new") {
        await createQuestion(body);
      } else {
        const item = resource.data?.find((question) => question.id === editing);
        if (!item) throw new Error("This question draft is no longer available. Refresh and try again.");
        await updateBankQuestion(item.id, { ...body, revision: item.revision });
      }
      setEditing("");
      setDraft(undefined);
      resource.reload();
    } catch (cause) {
      setError(cause instanceof Error ? cause : new Error("The question could not be saved."));
    } finally {
      setSaving(false);
    }
  }

  function editor(isNew: boolean) {
    if (!draft) return null;
    const formats = questionFormats[draftType];
    const question = draft.question;
    const coding = question.format === "code";
    const objective = (draftType === "english" || draftType === "aptitude") && question.format === "multiple_choice";
    return (
      <form className={e.panel} onSubmit={(event) => void save(event)}>
        <h2>{isNew ? "Create question" : "Edit question draft"}</h2>
        <div className={e.grid}>
          <label className={e.field}>
            Question title
            <input required maxLength={200} value={draft.title} onChange={(event) => setDraft({ ...draft, title: event.target.value })} />
          </label>
          <label className={e.field}>
            Assessment type
            <select
              value={draftType}
              onChange={(event) => {
                const nextType = event.target.value as ModuleDefinition["type"];
                setDraftType(nextType);
                if (!questionFormats[nextType].includes(question.format)) updateQuestion({ format: questionFormats[nextType][0] });
              }}
            >
              {assessmentTypes.map((type) => <option key={type} value={type}>{type.replaceAll("_", " ")}</option>)}
            </select>
          </label>
          <label className={e.field}>
            Question format
            <select value={question.format} onChange={(event) => updateQuestion({ format: event.target.value as Question["format"] })}>
              {formats.map((format) => <option key={format} value={format}>{format.replaceAll("_", " ")}</option>)}
            </select>
          </label>
          <label className={e.field}>
            Tags (comma separated)
            <input value={draft.tags} onChange={(event) => setDraft({ ...draft, tags: event.target.value })} />
          </label>
          <label className={`${e.field} ${e.full}`}>
            Question prompt
            <textarea required value={question.prompt} onChange={(event) => updateQuestion({ prompt: event.target.value })} />
          </label>
          {draftType === "behavioral" && (
            <>
              <label className={e.field}>
                Competency
                <input value={question.competency ?? ""} onChange={(event) => updateQuestion({ competency: event.target.value })} placeholder="Ownership, communication…" />
              </label>
              <label className={`${e.field} ${e.full}`}>
                Interviewer guidance
                <textarea maxLength={4000} value={question.reviewer_guidance ?? ""} onChange={(event) => updateQuestion({ reviewer_guidance: event.target.value })} placeholder="Listen for specific actions, ownership, and a concrete outcome." />
              </label>
              <label className={`${e.field} ${e.full}`}>
                Evaluation criteria (one per line)
                <textarea value={question.evaluation_criteria?.join("\n") ?? ""} onChange={(event) => updateQuestion({ evaluation_criteria: event.target.value.split("\n").slice(0, 12) })} placeholder={"Specific context and the candidate’s role\nActions that demonstrate the competency\nOutcome and learning supported by evidence"} />
              </label>
            </>
          )}
          {coding && (
            <>
              <label className={e.field}>
                Difficulty
                <select required value={question.difficulty ?? ""} onChange={(event) => updateQuestion({ difficulty: event.target.value })}>
                  <option value="">Choose difficulty</option>
                  <option value="easy">Easy</option><option value="medium">Medium</option><option value="hard">Hard</option>
                </select>
              </label>
              <label className={e.field}>
                Amara skill
                <input value={question.amara ?? ""} onChange={(event) => updateQuestion({ amara: event.target.value })} />
              </label>
              <label className={e.field}>
                Minimum test cases passed
                <input type="number" min={1} max={question.test_cases?.length || undefined} value={question.minimum_cases_passed ?? ""} onChange={(event) => updateQuestion({ minimum_cases_passed: event.target.value ? Number(event.target.value) : undefined })} />
              </label>
            </>
          )}
          {(question.format === "short_text" || question.format === "long_text") && (
            <label className={e.field}>
              Response limit (characters)
              <input type="number" required min={1} max={20000} value={question.max_response_length ?? 2000} onChange={(event) => updateQuestion({ max_response_length: Number(event.target.value) })} />
            </label>
          )}
          {question.format === "multiple_choice" && (
            <label className={`${e.field} ${e.full}`}>
              Answer options (one per line)
              <textarea required value={question.options?.join("\n") ?? ""} onChange={(event) => updateQuestion({ options: event.target.value.split("\n") })} />
            </label>
          )}
          {objective && (
            <fieldset className={`${e.full} ${e.panel}`}>
              <legend>Correct answer</legend>
              {(question.options ?? []).map((option, index) => (
                <label className={e.check} key={`${index}:${option}`}>
                  <input type="radio" name="correct-option" checked={question.correct_options?.includes(index) ?? false} onChange={() => updateQuestion({ correct_options: [index] })} />
                  {option || `Option ${index + 1}`}
                </label>
              ))}
              <label className={e.field}>
                Points
                <input type="number" min={1} required value={question.points ?? 1} onChange={(event) => updateQuestion({ points: Number(event.target.value) })} />
              </label>
            </fieldset>
          )}
          {coding && (
            <section className={`${e.full} ${e.panel}`}>
              <h3>Private test cases</h3>
              {(question.test_cases ?? []).map((test, index) => (
                <fieldset className={e.grid} key={index}>
                  <legend>Test {index + 1}</legend>
                  <label className={e.field}>Input<textarea value={test.input} onChange={(event) => updateQuestion({ test_cases: question.test_cases?.map((row, i) => i === index ? { ...row, input: event.target.value } : row) })} /></label>
                  <label className={e.field}>Expected output<textarea value={test.expected_output} onChange={(event) => updateQuestion({ test_cases: question.test_cases?.map((row, i) => i === index ? { ...row, expected_output: event.target.value } : row) })} /></label>
                  <label className={e.field}>Weight<input type="number" min={1} value={test.weight} onChange={(event) => updateQuestion({ test_cases: question.test_cases?.map((row, i) => i === index ? { ...row, weight: Number(event.target.value) } : row) })} /></label>
                  <button type="button" onClick={() => updateQuestion({ test_cases: question.test_cases?.filter((_, i) => i !== index) })}>Remove test</button>
                </fieldset>
              ))}
              <button type="button" onClick={() => updateQuestion({ test_cases: [...(question.test_cases ?? []), { input: "", expected_output: "", weight: 1 }] })}>Add test case</button>
            </section>
          )}
        </div>
        <div className={e.actions}>
          <button className={e.primary} disabled={saving}>{saving ? "Saving…" : isNew ? "Create draft" : "Save new revision"}</button>
          <button type="button" disabled={saving} onClick={() => { setEditing(""); setDraft(undefined); setError(undefined); }}>Cancel</button>
        </div>
      </form>
    );
  }

  return (
    <>
      <ProductHeading
        title="Question bank"
        description="Create, review, and reuse versioned questions across assessment modules."
        compact
      />
      <section className={e.panel}>
        <div className={e.grid}>
          <label className={e.field}>
            Search questions
            <input type="search" value={search} onChange={(event) => setSearch(event.target.value)} placeholder="Search titles and prompts" />
          </label>
          <label className={e.field}>
            Filter by type
            <select value={kind} onChange={(event) => setKind(event.target.value)}>
              <option value="">All types</option>
              {assessmentTypes.map((type) => <option key={type} value={type}>{type.replaceAll("_", " ")}</option>)}
            </select>
          </label>
        </div>
        <div className={e.actions}>
          <button className={e.primary} type="button" disabled={editing === "new"} onClick={openNew}>Create question</button>
        </div>
      </section>
      {editing === "new" && editor(true)}
      <BusyState loading={resource.loading} />
      <ApiFeedback error={resource.error} retry={resource.reload} />
      <ApiFeedback error={error} retry={resource.reload} />
      {!resource.loading && resource.data?.length === 0 && (
        <EmptyState title="No questions yet" description="Create the first question here or save one from an assessment editor." />
      )}
      {resource.data?.map((item) => (
        <article className={e.panel} key={`${item.id}:${item.revision}`}>
          <h2>{item.title}</h2>
          <p>{item.question.prompt}</p>
          <p>{item.type.replaceAll("_", " ")} · Revision {item.revision} · {item.published ? "Published" : "Draft"}{item.shared ? " · Platform starter" : ""}</p>
          {item.tags.length > 0 && <p>{item.tags.join(" · ")}</p>}
          {editing === item.id ? editor(false) : null}
          <div className={e.actions}>
            {item.current && !item.shared && <button type="button" onClick={() => openEdit(item)}>{item.published ? "Create new draft revision" : "Edit draft"}</button>}
            {item.current && !item.published && <button type="button" onClick={async () => { try { await publishQuestion(item.id, item.revision); resource.reload(); } catch (cause) { setError(cause instanceof Error ? cause : new Error("The question could not be published.")); } }}>Publish revision</button>}
            {item.current && !item.shared && <button type="button" onClick={async () => { try { await archiveQuestion(item.id); resource.reload(); } catch (cause) { setError(cause instanceof Error ? cause : new Error("The question could not be archived.")); } }}>Archive</button>}
          </div>
        </article>
      ))}
      <WorkspaceFooter />
    </>
  );
}

"use client";
import { toError } from "@/shared/lib/errors";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useId, useRef, useState, type FormEvent } from "react";
import { apiRequest, resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import {
  ConfirmDialog,
  EmptyState,
  ProductHeading,
  StatusBadge,
  UnavailableNotice,
  WorkspaceFooter,
} from "@/shared/ui/product-ui";
import e from "@/shared/ui/editor.module.css";
import { CodingSampleFields } from "./coding-sample-fields";
import b from "./assessment-builder.module.css";
import {
  createModule,
  updateModule,
  publishModule,
  copyModule,
  createQuestion,
} from "../api/invw.api";
import type {
  Amara,
  AssessmentModule,
  ModuleDefinition,
  ModuleSummary,
  Question,
  LibraryProblem,
} from "../types/invw.types";
const kinds: Record<ModuleDefinition["type"], string> = {
  coding: "Coding assessment",
  programming_language: "Question assessment",
  behavioral: "Behavioral assessment",
  recorded_video: "Video response",
  english: "English proficiency",
  aptitude: "Aptitude assessment",
};
function isBlankQuestion(question: Question) {
  return !question.prompt.trim() &&
    !question.options?.some((option) => option.trim()) &&
    !question.test_cases?.some((test) => test.input.trim() || test.expected_output.trim()) &&
    !question.sample_input?.trim() &&
    !question.sample_output?.trim() &&
    !question.competency?.trim() &&
    !question.reviewer_guidance?.trim() &&
    !question.evaluation_criteria?.some((criterion) => criterion.trim()) &&
    !question.difficulty?.trim() &&
    !question.amara?.trim() &&
    !question.correct_options?.length &&
    !question.minimum_cases_passed;
}
export function ModuleLibrary({
  library = false,
  problems = false,
}: {
  library?: boolean;
  problems?: boolean;
}) {
  const params = useSearchParams();
  const router = useRouter();
  const [selected, setSelected] = useState(params.get("module") || "");
  const [confirm, setConfirm] = useState(false);
  const [search, setSearch] = useState("");
  const [status, setStatus] = useState("all");
  const [error, setError] = useState<Error>();
  const [busy, setBusy] = useState(false);
  const pending = useRef(false);
  const modules = useApiResource<ModuleSummary[] | null>(
    !problems ? (library ? "/v1/modules/library" : "/v1/modules") : null,
  );
  const bank = useApiResource<LibraryProblem[] | null>(
    problems ? "/v1/modules/library/problems" : null,
  );
  const resourceError = problems ? bank.error : modules.error;
  async function copy() {
    if (!selected || pending.current) return;
    pending.current = true;
    setBusy(true);
    setError(undefined);
    try {
      const result = await copyModule(selected);
      router.push(`/employer/modules/${resourceId(result.id)}/questions`);
    } catch (cause) {
      setError(toError(cause));
      throw cause;
    } finally {
      pending.current = false;
      setBusy(false);
    }
  }
  const filteredModules = (modules.data ?? []).filter(
    (module) =>
      (status === "all" || (status === "published") === module.published) &&
      `${module.name} ${kinds[module.type]}`
        .toLowerCase()
        .includes(search.trim().toLowerCase()),
  );
  const chosen = filteredModules.find((x) => x.id === selected);
  return (
    <>
      <ProductHeading
        title={
          problems
            ? "Coding problem library"
            : library
              ? "Copy module to company"
            : "Assessment modules"
        }
        description={
          problems
            ? "Browse approved problems and reuse them in company modules"
            : "Ready-to-use assessments and your company modules"
        }
        compact
        artwork={
          !problems
            ? { src: "/figma/hiring-dag.svg", width: 200.16, height: 138.96 }
            : undefined
        }
      />
      <BusyState loading={modules.loading || bank.loading} />
      <ApiFeedback
        error={resourceError || error}
        retry={() => {
          modules.reload();
          bank.reload();
        }}
      />
      {problems ? (
        <>
          {bank.data?.map((problem) => (
            <article
              className={e.panel}
              key={`${problem.module_id}-${problem.position}`}
            >
              <label className={e.check}>
                <input
                  type="radio"
                  name="problem"
                  checked={
                    selected === `${problem.module_id}:${problem.position}`
                  }
                  onChange={() =>
                    setSelected(`${problem.module_id}:${problem.position}`)
                  }
                />
                <strong>{problem.prompt}</strong>
              </label>
              <p>{problem.difficulty}</p>
              <Link
                href={`/employer/modules/${resourceId(problem.module_id)}/questions`}
              >
                Open problem
              </Link>
            </article>
          ))}
          <UnavailableNotice>
            Individual problem copying isn’t supported yet. Open the source
            module to inspect it, or copy a published module from the library.
          </UnavailableNotice>
        </>
      ) : (
        <div>
          <div className={e.grid}>
            <label className={e.field}>
              Search assessments
              <input
                type="search"
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                placeholder="Search by name or format"
              />
            </label>
            <label className={e.field}>
              Publication status
              <select
                value={status}
                onChange={(event) => setStatus(event.target.value)}
              >
                <option value="all">All assessments</option>
                <option value="draft">Drafts</option>
                <option value="published">Published</option>
              </select>
            </label>
          </div>
          <div className={e.tableWrap}>
            <table className={e.table}>
              <thead>
                <tr>
                  <th scope="col">Module</th>
                  <th scope="col">Type</th>
                  <th scope="col">Status</th>
                </tr>
              </thead>
              <tbody>
                {filteredModules.map((module) => (
                  <tr key={module.id}>
                    <td>
                      <button
                        onClick={() => setSelected(module.id)}
                        aria-pressed={selected === module.id}
                      >
                        {module.name}{module.shared ? " · Starter" : ""}
                      </button>
                    </td>
                    <td>{kinds[module.type]}</td>
                    <td>
                      <StatusBadge>
                        {module.published ? "Published" : "Draft"}
                      </StatusBadge>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
      {!modules.loading &&
        !bank.loading &&
        !resourceError &&
        (problems ? !bank.data?.length : !modules.data?.length) && (
          <EmptyState
            title={problems ? "No coding problems" : "No modules yet"}
            description={
              library
                ? "Published modules will appear here when available."
                : "Create a module to start building reusable assessments."
            }
          />
        )}
      {!problems &&
        !modules.loading &&
        !resourceError &&
        !!modules.data?.length &&
        !filteredModules.length && (
          <EmptyState
            title="No matching assessments"
            description="Try a different search or publication status."
          >
            <button
              type="button"
              className={e.primary}
              onClick={() => {
                setSearch("");
                setStatus("all");
              }}
            >
              Clear search and filters
            </button>
          </EmptyState>
        )}
      {library && chosen ? (
        <>
          <section className={e.panel}>
            <h2>Selected module</h2>
            <p>
              {chosen.name} · {kinds[chosen.type]}
            </p>
            <h3>Destination</h3>
            <p>Your company workspace</p>
          </section>
          <section className={e.panel}>
            <h2>Copy behavior</h2>
            <p>
              The source stays unchanged. Review the copied module before using
              it in a pipeline.
            </p>
            <p>
              Copied definitions are locked by the current server; an editable
              copy requires additional backend support.
            </p>
          </section>
        </>
      ) : (
        library &&
        !!filteredModules.length && (
          <section className={e.section}>
            <h2>Copy a published module</h2>
            <p>
              Select a module above to review it before copying it into your
              company workspace. The published source stays unchanged.
            </p>
          </section>
        )
      )}
      <div className={e.actions}>
        {selected && !problems && (
          <Link href={`/employer/modules/${resourceId(selected)}/questions`}>
            Open {chosen?.published ? "module" : "draft"}
          </Link>
        )}
        {library && (
          <button
            className={e.primary}
            disabled={!selected || busy}
            onClick={() => setConfirm(true)}
          >
            Copy module
          </button>
        )}
        <Link href="/employer/modules/new" className={e.primary}>
          Create module
        </Link>
        {!library && !problems && (
          <Link href="/employer/modules/new?type=behavioral">
            Create behavioral assessment
          </Link>
        )}
        <Link
          href={library ? "/employer/modules" : "/employer/modules/library"}
        >
          {library ? "Company modules" : "Published library"}
        </Link>
        <Link href="/employer/modules/library/problems">
          Coding problem library
        </Link>
      </div>
      <WorkspaceFooter />
      {confirm && (
        <ConfirmDialog
          title="Copy module to company?"
          description={`Copy ${chosen?.name || "the selected module"} into your company workspace. The original remains unchanged.`}
          confirmLabel="Copy module"
          intent="success"
          onConfirm={copy}
          onClose={() => setConfirm(false)}
        />
      )}
    </>
  );
}
function DefinitionEditor({
  module,
  video = false,
  initialType,
  onSaved,
}: {
  module?: AssessmentModule;
  video?: boolean;
  initialType?: ModuleDefinition["type"];
  onSaved: (module: AssessmentModule) => void;
}) {
  const startingType =
    module?.type || initialType || (video ? "recorded_video" : "behavioral");
  const defaultFormat = (kind: ModuleDefinition["type"]): Question["format"] =>
    kind === "recorded_video"
      ? "video"
      : kind === "coding" || kind === "programming_language"
        ? "code"
        : "short_text";
  const [amarat, setAmarat] = useState<Amara[]>(() => module?.amarat ?? []);
  const amaraOptionsId = useId();
  const [questions, setQuestions] = useState<Question[]>(
    () =>
      module?.questions || [
        { prompt: "", format: defaultFormat(startingType) },
      ],
  );
  const [rubric, setRubric] = useState(() => module?.rubric ?? []);
  const [library, setLibrary] = useState<ModuleDefinition["library"]>(
    module?.library,
  );
  const [questionTitle, setQuestionTitle] = useState("");
  const [questionSaved, setQuestionSaved] = useState(false);
  const [questionVersions, setQuestionVersions] = useState(
    module?.question_versions ?? [],
  );
  const [recommendationSkills, setRecommendationSkills] = useState("");
  const [recommendationDifficulty, setRecommendationDifficulty] = useState("medium");
  const [recommendationCount, setRecommendationCount] = useState(2);
  const [recommendationConsent, setRecommendationConsent] = useState(false);
  const [recommendations, setRecommendations] = useState<{
    questionVersionId: string; id: string; revision: number; title: string; reason: string;
  }[]>([]);
  const [recommendationBusy, setRecommendationBusy] = useState(false);
  const [selected, setSelected] = useState(0);
  const [view, setView] = useState<"questions" | "settings" | "preview">(
    "questions",
  );
  const [type, setType] = useState<ModuleDefinition["type"]>(startingType);
  const [behavioralMode,setBehavioralMode]=useState(!!module?.behavioral);
  const [error, setError] = useState<Error>();
  const [busy, setBusy] = useState(false);
  const [publish, setPublish] = useState(false);
  const formRef = useRef<HTMLFormElement>(null);
  const pending = useRef(false);
  const locked = !!(module?.published || module?.copied_from_module_id);
  const codeModule = type === "coding" || type === "programming_language";
  const qualitative = type === "behavioral" || (type === "recorded_video" && behavioralMode);
  const bank = useApiResource<LibraryProblem[] | null>(
    codeModule ? "/v1/modules/library/problems" : null,
  );
  const reusableQuestions = useApiResource<
    import("../types/invw.types").BankQuestion[]
  >("/v1/modules/bank/questions");
  const assistanceCapabilities = useApiResource<{ codingRecommendations: boolean }>(
    codeModule ? "/v1/modules/bank/assistance-capabilities" : null,
  );
  const defaultAmara =
    codeModule && amarat.length === 1 ? amarat[0].name.trim() : "";
  function update(patch: Partial<Question>) {
    setQuestionSaved(false);
    setQuestions((items) =>
      items.map((item, index) =>
        index === selected ? { ...item, ...patch } : item,
      ),
    );
  }
  function toggleBankQuestion(item: import("../types/invw.types").BankQuestion, checked: boolean) {
    const nextVersions = checked
      ? [...questionVersions.filter((ref) => ref.id !== item.id), { id: item.id, revision: item.revision }]
      : questionVersions.filter((ref) => ref.id !== item.id);
    setQuestionVersions(nextVersions);
    setQuestions((current) => {
      if (checked && current.length === 1 && isBlankQuestion(current[0])) return [];
      if (!checked && current.length === 0 && nextVersions.length === 0)
        return [{ prompt: "", format: defaultFormat(type) }];
      return current;
    });
    setSelected(0);
    const skill = item.question.amara?.trim();
    if (checked && skill && !amarat.some((a) => a.name.trim().toLowerCase() === skill.toLowerCase())) {
      setAmarat((current) => [...current, { name: skill, crest: "", domain: "", description: "" }]);
    }
  }
  async function getCodingRecommendations() {
    if (recommendationBusy || !recommendationConsent) return;
    setRecommendationBusy(true);
    setError(undefined);
    try {
      const result = await apiRequest<{ recommendations: typeof recommendations }>(
        "/v1/modules/bank/assistance/coding-recommendations",
        {
          method: "POST",
          body: {
            skills: recommendationSkills.split(",").map((value) => value.trim()).filter(Boolean),
            difficulty_mix: { [recommendationDifficulty]: recommendationCount },
            confirmThirdPartyUse: true,
          },
        },
      );
      setRecommendations(result.recommendations);
    } catch (cause) {
      setError(cause instanceof Error ? cause : new Error("Coding questions could not be recommended."));
    } finally {
      setRecommendationBusy(false);
      setRecommendationConsent(false);
    }
  }
  function addQuestionAmara(awards: Amara[], value: string) {
    const name = value.trim();
    if (!name || findAmara(awards, name)) {
      return awards;
    }
    return [...awards, {
      name,
      crest: "",
      domain: "",
      description: "",
      version: 1,
      levels: [
        { label: "Emerging", minimumScore: 0, maximumScore: 59, description: "" },
        { label: "Proficient", minimumScore: 60, maximumScore: 100, description: "" },
      ],
    }];
  }
  function findAmara(awards: Amara[], name: string) {
    return awards.find(
      (award) => award.name.trim().toLowerCase() === name.trim().toLowerCase(),
    );
  }
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending.current || locked) return;
    try {
      onSaved(await saveDraft(event.currentTarget));
    } catch (cause) {
      setError(cause as Error);
    }
  }
  async function saveDraft(form: HTMLFormElement) {
    const data = new FormData(form);
    const awards = questions
      .reduce(
        (items, question) => addQuestionAmara(items, question.amara ?? ""),
        amarat,
      )
      .map((amara) => ({
        ...amara,
        name: amara.name.trim(),
        version: amara.version || 1,
      }));
    const definition: ModuleDefinition = {
      amarat: awards,
      rubric: type === "recorded_video" ? rubric : undefined,
      library:
        codeModule &&
        (library?.problems?.length ||
          Object.keys(library?.difficulty_mix ?? {}).length)
          ? library
          : undefined,
      question_versions: questionVersions,
      name: String(data.get("name") || "").trim(),
      description: String(data.get("description") || ""),
      type,
      behavioral: type === "recorded_video" ? behavioralMode : undefined,
      minimum_tests_passed: codeModule
        ? Number(data.get("minimum_tests_passed")) || undefined
        : undefined,
      active_minutes:
        type === "recorded_video"
          ? undefined
          : Number(data.get("active_minutes")) || undefined,
      completion_window_days:
        Number(data.get("completion_window_days")) || undefined,
      threshold:
        type === "behavioral" ||
        (type === "recorded_video" && behavioralMode) ||
        data.get("threshold") === ""
          ? undefined
          : Number(data.get("threshold")),
      questions: questions.map((question) => ({
        ...question,
        sample_input: question.format === "code" ? question.sample_input : undefined,
        sample_output: question.format === "code" ? question.sample_output : undefined,
        amara:
          findAmara(awards, question.amara ?? "")?.name ||
          defaultAmara ||
          undefined,
      })),
    };
    pending.current = true;
    setBusy(true);
    setError(undefined);
    try {
      if (module) return await updateModule(module.id, definition);
      return await createModule(definition);
    } finally {
      pending.current = false;
      setBusy(false);
    }
  }
  const question = questions[selected];
  return (
    <>
      <form
        ref={formRef}
        onSubmit={submit}
        onInvalid={(event) =>
          setView(
            (event.target as HTMLElement).closest("[data-assessment-settings]")
              ? "settings"
              : "questions",
          )
        }
        aria-busy={busy}
        className={b.builder}
      >
        <nav className={b.tabs} aria-label="Assessment builder">
          {(["questions", "settings", "preview"] as const).map((tab) => (
            <button
              type="button"
              key={tab}
              aria-pressed={view === tab}
              onClick={() => setView(tab)}
            >
              {tab === "questions"
                ? "Questions"
                : tab === "settings"
                  ? "Assessment settings"
                  : "Candidate preview"}
            </button>
          ))}
        </nav>
        {view === "preview" && (
          <section className={b.preview} aria-label="Candidate preview">
            <h2>
              {questions[selected]?.prompt || "Write a question to preview it"}
            </h2>
            <p>{questions[selected]?.format.replaceAll("_", " ")}</p>
            {questions[selected]?.format === "multiple_choice" ? (
              questions[selected]?.options?.map((option, i) => (
                <label key={i}>
                  <input type="radio" name="preview-answer" /> {option}
                </label>
              ))
            ) : questions[selected]?.format === "video" ? (
              <p>Candidates record and review their video response here.</p>
            ) : (
              <textarea
                aria-label="Preview answer"
                placeholder="Candidate answer"
                rows={8}
              />
            )}
            <p>Preview responses are not saved.</p>
          </section>
        )}
        <div data-assessment-settings hidden={view !== "settings"}>
          <section className={e.panel}>
            <h2>Module settings</h2>
            {locked && (
              <p>
                This definition is locked. Its original questions and
                configuration are preserved.
              </p>
            )}
            <div className={e.grid}>
              <label className={e.field}>
                Module name (required)
                <input
                  name="name"
                  required
                  defaultValue={module?.name}
                  readOnly={locked}
                />
              </label>
              {codeModule && (
                <label className={e.field}>
                  Minimum questions passing
                  <input
                    name="minimum_tests_passed"
                    type="number"
                    min={1}
                    max={questions.length + (library?.problems?.length ?? 0)}
                    defaultValue={module?.minimum_tests_passed}
                    readOnly={locked}
                  />
                </label>
              )}
              <label className={e.field}>
                Type
                <select
                  value={type}
                  disabled={locked}
                  onChange={(event) =>
                    setType(event.target.value as ModuleDefinition["type"])
                  }
                >
                  {Object.entries(kinds).map(([value, label]) => (
                    <option key={value} value={value}>
                      {label}
                    </option>
                  ))}
                </select>
              </label>
              <label className={`${e.field} ${e.full}`}>
                Description
                <textarea
                  name="description"
                  defaultValue={module?.description}
                  readOnly={locked}
                />
              </label>
              {type !== "recorded_video" && (
                <label className={e.field}>
                  Active attempt limit (minutes)
                  <input
                    type="number"
                    min={1}
                    max={2147483647}
                    name="active_minutes"
                    defaultValue={module?.active_minutes}
                    readOnly={locked}
                  />
                </label>
              )}
              <label className={e.field}>
                Completion window (days)
                <input
                  type="number"
                  min={1}
                  max={3650}
                  name="completion_window_days"
                  defaultValue={module?.completion_window_days}
                  readOnly={locked}
                />
              </label>
              {type === "recorded_video" && <label className={e.check}><input type="checkbox" checked={behavioralMode} disabled={locked} onChange={event=>setBehavioralMode(event.target.checked)}/><span>Qualitative behavioral review (no numeric pass threshold)</span></label>}
              {type !== "behavioral" && !(type === "recorded_video" && behavioralMode) && <label className={e.field}>
                Pass threshold (%)
                <input
                  name="threshold"
                  type="number"
                  min={0}
                  max={100}
                  defaultValue={module?.threshold}
                  readOnly={locked}
                />
              </label>}
            </div>
          </section>
          {type === "recorded_video" && (
            <section className={e.panel}>
              <h2>Video rubric</h2>
              {rubric.map((criterion, index) => (
                <fieldset key={index} className={e.grid} disabled={locked}>
                  <legend>Criterion {index + 1}</legend>
                  <label className={e.field}>
                    Description
                    <input
                      value={criterion.description}
                      onChange={(event) =>
                        setRubric((items) =>
                          items.map((item, i) =>
                            i === index
                              ? { ...item, description: event.target.value }
                              : item,
                          ),
                        )
                      }
                    />
                  </label>
                  <label className={e.field}>
                    Amara
                    <input
                      value={criterion.amara}
                      onChange={(event) =>
                        setRubric((items) =>
                          items.map((item, i) =>
                            i === index
                              ? { ...item, amara: event.target.value }
                              : item,
                          ),
                        )
                      }
                    />
                  </label>
                  <button
                    type="button"
                    onClick={() =>
                      setRubric((items) => items.filter((_, i) => i !== index))
                    }
                  >
                    Remove criterion
                  </button>
                </fieldset>
              ))}
              <button
                type="button"
                disabled={locked}
                onClick={() =>
                  setRubric((items) => [
                    ...items,
                    { description: "", amara: "" },
                  ])
                }
              >
                Add criterion
              </button>
            </section>
          )}
          <section className={e.panel}>
            <h2>Amarat</h2>
            <p>
              Type a new Amara on a question to add it here, then fill in its
              crest, domain, and description before publishing.
            </p>
            {amarat.map((amara, index) => (
              <fieldset key={index} className={e.grid} disabled={locked}>
                <legend>Amara {index + 1}</legend>
                {(["name", "crest", "domain", "description"] as const).map(
                  (field) => (
                    <label key={field} className={e.field}>
                      {field[0].toUpperCase() + field.slice(1)}
                      <input
                        value={amara[field]}
                        onChange={(event) => {
                          const value = event.target.value;
                          setAmarat((items) =>
                            items.map((item, i) =>
                              i === index ? { ...item, [field]: value } : item,
                            ),
                          );
                        }}
                      />
                    </label>
                  ),
                )}
                <div className={`${e.grid} ${e.full}`}>
                  <strong>Proficiency levels</strong>
                  {(amara.levels ?? []).map((level, levelIndex) => (
                    <fieldset key={levelIndex} className={e.grid}>
                      <legend>Level {levelIndex + 1}</legend>
                      {(["label", "minimumScore", "maximumScore", "description"] as const).map((field) => (
                        <label key={field} className={e.field}>
                          {field === "minimumScore" ? "Minimum score" : field === "maximumScore" ? "Maximum score" : field[0].toUpperCase() + field.slice(1)}
                          <input
                            type={field === "minimumScore" || field === "maximumScore" ? "number" : "text"}
                            min={field === "minimumScore" || field === "maximumScore" ? 0 : undefined}
                            max={field === "minimumScore" || field === "maximumScore" ? 100 : undefined}
                            value={level[field]}
                            onChange={(event) => {
                              const value = field === "minimumScore" || field === "maximumScore" ? Number(event.target.value) : event.target.value;
                              setAmarat((items) => items.map((item, i) => i !== index ? item : {
                                ...item,
                                levels: (item.levels ?? []).map((current, j) => j === levelIndex ? { ...current, [field]: value } : current),
                              }));
                            }}
                          />
                        </label>
                      ))}
                    </fieldset>
                  ))}
                  {!locked && (
                    <button type="button" onClick={() => setAmarat((items) => items.map((item, i) => i !== index ? item : {
                      ...item,
                      levels: [...(item.levels ?? []), { label: `Level ${(item.levels?.length ?? 0) + 1}`, minimumScore: 0, maximumScore: 100, description: "" }],
                    }))}>
                      Add level
                    </button>
                  )}
                </div>
                {!locked && (
                  <button
                    type="button"
                    onClick={() => {
                      setAmarat((items) => items.filter((_, i) => i !== index));
                      setQuestions((items) =>
                        items.map((item) =>
                          item.amara && findAmara([amara], item.amara)
                            ? { ...item, amara: "" }
                            : item,
                        ),
                      );
                    }}
                  >
                    Remove Amara
                  </button>
                )}
              </fieldset>
            ))}
            {!locked && (
              <button
                type="button"
                onClick={() =>
                  setAmarat((items) => [
                    ...items,
                    {
                      name: "",
                      crest: "",
                      domain: "",
                      description: "",
                      version: 1,
                      levels: [
                        { label: "Emerging", minimumScore: 0, maximumScore: 59, description: "" },
                        { label: "Proficient", minimumScore: 60, maximumScore: 100, description: "" },
                      ],
                    },
                  ])
                }
              >
                Add Amara
              </button>
            )}
          </section>
          {type === "recorded_video" && (
            <p className={e.panel}>
              Candidates can retake before submitting; each saved recording
              replaces the previous response. Uploads are limited to 25 MB.
              Configure the review rubric here, then assign an interviewer
              from Assessment review after submission.
            </p>
          )}
        </div>
        <div className={b.questionLayout} hidden={view !== "questions"}>
          <aside className={b.outline} aria-label="Question outline">
            <h2>
              Questions <span>{questions.length}</span>
            </h2>
            {questions.map((q, index) => (
              <article className={b.outlineItem} key={index}>
                <button
                  type="button"
                  aria-pressed={index === selected}
                  onClick={() => setSelected(index)}
                >
                  <strong>
                    Question {String(index + 1).padStart(2, "0")} ·{" "}
                    {q.format.replaceAll("_", " ")}
                  </strong>
                </button>
                <p>{q.prompt || "Enter a question prompt"}</p>
                <p>
                  {q.amara || defaultAmara || "Skill not assigned"} ·{" "}
                  {q.difficulty || "Difficulty not assigned"}
                </p>
              </article>
            ))}
          </aside>
          {question && (
            <section className={b.questionEditor}>
              <h2>Question {selected + 1}</h2>
              <div className={e.grid}>
                <label className={`${e.field} ${e.full}`}>
                  Prompt (required)
                  <textarea
                    value={question.prompt}
                    readOnly={locked}
                    onChange={(event) => update({ prompt: event.target.value })}
                  />
                </label>
                <label className={e.field}>
                  Response format
                  <select
                    value={question.format}
                    disabled={locked}
                    onChange={(event) =>
                      update({
                        format: event.target.value as Question["format"],
                      })
                    }
                  >
                    {Array.from(
                      new Set([
                        question.format,
                        ...(type === "recorded_video"
                          ? ["video"]
                          : codeModule
                            ? ["code"]
                            : ["short_text", "long_text", "multiple_choice"]),
                      ]),
                    ).map((format) => (
                      <option value={format} key={format}>
                        {format.replaceAll("_", " ")}
                      </option>
                    ))}
                  </select>
                </label>
                {((type === "recorded_video" && question.format !== "video") ||
                  (codeModule && question.format !== "code") ||
                  (type === "behavioral" &&
                    !["short_text", "long_text", "multiple_choice"].includes(
                      question.format,
                    ))) && (
                  <p role="alert">
                    Choose a response format supported by this assessment type.
                  </p>
                )}
                {qualitative ? (
                  <>
                    <label className={e.field}>
                      Competency
                      <input
                        value={question.competency ?? ""}
                        readOnly={locked}
                        onChange={(event) => update({ competency: event.target.value })}
                        placeholder="Ownership, collaboration, judgment…"
                      />
                    </label>
                    <label className={`${e.field} ${e.full}`}>
                      Interviewer guidance
                      <textarea
                        maxLength={4000}
                        value={question.reviewer_guidance ?? ""}
                        readOnly={locked}
                        onChange={(event) => update({ reviewer_guidance: event.target.value })}
                        placeholder="Listen for specific actions, ownership, and a concrete outcome."
                      />
                    </label>
                    <label className={`${e.field} ${e.full}`}>
                      Evaluation criteria (one per line)
                      <textarea
                        value={question.evaluation_criteria?.join("\n") ?? ""}
                        readOnly={locked}
                        onChange={(event) => update({ evaluation_criteria: event.target.value.split("\n").slice(0, 12) })}
                        placeholder={
                          "Specific context and the candidate’s role\nActions that demonstrate the competency\nOutcome and learning supported by evidence"
                        }
                      />
                    </label>
                  </>
                ) : (
                  <label className={e.field}>
                    Amara skill
                    <input
                      list={amaraOptionsId}
                      placeholder={defaultAmara || "Choose or type an Amara"}
                      value={question.amara ?? ""}
                      readOnly={locked}
                      onChange={(event) => update({ amara: event.target.value })}
                      onBlur={(event) => {
                        const value = event.target.value;
                        if (!locked)
                          setAmarat((items) => addQuestionAmara(items, value));
                      }}
                    />
                    <datalist id={amaraOptionsId}>
                      {amarat.map(
                        (amara, index) =>
                          amara.name.trim() && (
                            <option key={index} value={amara.name.trim()} />
                          ),
                      )}
                    </datalist>
                  </label>
                )}
                {(question.format === "short_text" || question.format === "long_text") && (
                  <label className={e.field}>
                    Response limit (characters)
                    <input
                      type="number"
                      min={1}
                      max={20000}
                      required
                      value={question.max_response_length ?? 2000}
                      readOnly={locked}
                      onChange={(event) => update({ max_response_length: Number(event.target.value) })}
                    />
                  </label>
                )}
                <label className={e.field}>
                  Difficulty
                  <select
                    value={question.difficulty || ""}
                    disabled={locked}
                    onChange={(event) =>
                      update({ difficulty: event.target.value })
                    }
                  >
                    <option value="">Choose difficulty</option>
                    {["easy", "medium", "hard"].map((d) => (
                      <option key={d}>{d}</option>
                    ))}
                  </select>
                </label>
                {question.format === "multiple_choice" && (
                  <label className={`${e.field} ${e.full}`}>
                    Answer options (one per line)
                    <textarea
                      value={question.options?.join("\n") || ""}
                      readOnly={locked}
                      onChange={(event) =>
                        update({ options: event.target.value.split("\n") })
                      }
                    />
                  </label>
                )}
                {(type === "english" || type === "aptitude") &&
                  question.format === "multiple_choice" && (
                    <div className={e.full}>
                      <p>Answer key</p>
                      {(question.options ?? []).map((option, index) => (
                        <label className={e.check} key={`${index}:${option}`}>
                          <input
                            type="radio"
                            name={`answer-key-${selected}`}
                            checked={
                              question.correct_options?.includes(index) ?? false
                            }
                            disabled={locked}
                            onChange={() => update({ correct_options: [index] })}
                          />
                          {option || `Option ${index + 1}`}
                        </label>
                      ))}
                      <label className={e.field}>
                        Points
                        <input
                          type="number"
                          min={1}
                          value={question.points ?? 1}
                          disabled={locked}
                          onChange={(event) =>
                            update({ points: Number(event.target.value) })
                          }
                        />
                      </label>
                    </div>
                  )}
                {question.format === "code" && (
                  <div className={e.full}>
                    <CodingSampleFields question={question} update={update} readOnly={locked} />
                    <h3>Private test cases</h3>
                    <p>Add at least five weighted cases that use the same input and output format as the sample.</p>
                    {question.test_cases?.map((test, index) => (
                      <div className={e.grid} key={index}>
                        {(["input", "expected_output"] as const).map(
                          (key) => (
                            <label className={e.field} key={key}>
                              {key.replaceAll("_", " ")}
                              <textarea
                                value={test[key]}
                                readOnly={locked}
                                onChange={(event) =>
                                  update({
                                    test_cases: question.test_cases!.map(
                                      (row, i) =>
                                        i === index
                                          ? { ...row, [key]: event.target.value }
                                          : row,
                                    ),
                                  })
                                }
                              />
                            </label>
                          ),
                        )}
                        <label className={e.field}>
                          Weight
                          <input
                            type="number"
                            min={1}
                            value={test.weight}
                            readOnly={locked}
                            onChange={(event) =>
                              update({
                                test_cases: question.test_cases?.map((row, i) =>
                                  i === index ? { ...row, weight: Number(event.target.value) } : row,
                                ),
                              })
                            }
                          />
                        </label>
                        <button
                          type="button"
                          disabled={locked}
                          onClick={() => update({ test_cases: question.test_cases?.filter((_, i) => i !== index) })}
                        >
                          Remove test
                        </button>
                      </div>
                    ))}
                    <button
                      type="button"
                      disabled={locked}
                      onClick={() =>
                        update({
                          test_cases: [
                            ...(question.test_cases || []),
                            { input: "", expected_output: "", weight: 1 },
                          ],
                        })
                      }
                    >
                      Add test case
                    </button>
                    <label className={e.field}>
                      Minimum test cases passing
                      <input
                        type="number"
                        min={1}
                        max={question.test_cases?.length ?? 1}
                        value={question.minimum_cases_passed ?? ""}
                        disabled={locked}
                        onChange={(event) =>
                          update({
                            minimum_cases_passed:
                              Number(event.target.value) || undefined,
                          })
                        }
                      />
                    </label>
                  </div>
                )}
              </div>
            </section>
          )}
        </div>
        <ApiFeedback error={error} />
        <div className={e.actions}>
          <button
            type="button"
            disabled={locked}
            onClick={() => {
              setQuestions((items) => [
                ...items,
                { prompt: "", format: defaultFormat(type) },
              ]);
              setSelected(questions.length);
            }}
          >
            Add {type === "recorded_video" ? "prompt" : "question"}
          </button>
          <button
            type="button"
            disabled={locked || !question}
            onClick={() => {
              setQuestions((items) => [...items, structuredClone(question)]);
              setSelected(questions.length);
            }}
          >
            Duplicate
          </button>
          <button
            type="button"
            disabled={locked || !question}
            onClick={() => {
              setQuestions((items) =>
                items.filter((_, index) => index !== selected),
              );
              setSelected(0);
            }}
          >
            Remove question
          </button>
          <Link href="/employer/modules/questions">Question bank</Link>
          <label className={e.field}>
            Save selected question to bank
            <input
              value={questionTitle}
              disabled={locked || !question}
              onChange={(event) => { setQuestionTitle(event.target.value); setQuestionSaved(false); }}
              placeholder="Question title"
            />
          </label>
          <button
            type="button"
            disabled={locked || busy || !question || !questionTitle.trim()}
            onClick={async () => {
              if (!question || busy) return;
              setError(undefined);
              try {
                await createQuestion({
                  title: questionTitle.trim(),
                  type,
                  tags: question.competency
                    ? [question.competency]
                    : question.amara
                      ? [question.amara]
                      : [],
                  question,
                });
                setQuestionSaved(true);
              } catch (cause) {
                setError(toError(cause));
              }
            }}
          >
            {questionSaved ? "Saved to question bank" : "Save question"}
          </button>
          <button className={e.primary} type="submit" disabled={locked || busy}>
            {busy ? "Saving…" : "Save draft"}
          </button>
          <button
            type="button"
            className={e.primary}
            disabled={locked || !module || busy}
            onClick={() => {
              setView("settings");
              if (formRef.current?.reportValidity()) setPublish(true);
            }}
          >
            Publish module
          </button>
        </div>
        {codeModule && (
          <section className={e.panel}>
            <h2>Coding problem library</h2>
            <p>
              Choose published problems from your company to include in this
              assessment.
            </p>
            <BusyState loading={bank.loading} />
            <ApiFeedback error={bank.error} retry={bank.reload} />
            {bank.data?.length === 0 && (
              <p>No published coding problems are available yet.</p>
            )}
            {bank.data?.map((problem) => {
              const chosen =
                library?.problems?.some(
                  (ref) =>
                    ref.module_id === problem.module_id &&
                    ref.position === problem.position,
                ) ?? false;
              return (
                <label
                  className={e.check}
                  key={`${problem.module_id}:${problem.position}`}
                >
                  <input
                    type="checkbox"
                    disabled={locked}
                    checked={chosen}
                    onChange={(event) => {
                      const current = library?.problems ?? [];
                      const problems = event.target.checked
                        ? [
                            ...current,
                            {
                              module_id: problem.module_id,
                              position: problem.position,
                            },
                          ]
                        : current.filter(
                            (ref) =>
                              ref.module_id !== problem.module_id ||
                              ref.position !== problem.position,
                          );
                      setLibrary({
                        problems,
                        amara: library?.amara ?? defaultAmara,
                      });
                    }}
                  />
                  <span>
                    {problem.prompt} · {problem.difficulty}
                  </span>
                </label>
              );
            })}
            {!!library?.problems?.length && (
              <label className={e.field}>
                Skill for selected problems
                <select
                  disabled={locked}
                  value={library.amara}
                  onChange={(event) =>
                    setLibrary({ ...library, amara: event.target.value })
                  }
                >
                  <option value="">Choose a skill</option>
                  {amarat
                    .filter((amara) => amara.name.trim())
                    .map((amara, index) => (
                      <option key={index} value={amara.name.trim()}>
                        {amara.name.trim()}
                      </option>
                    ))}
                </select>
              </label>
            )}
          </section>
        )}
        <section className={e.panel}>
          {codeModule && assistanceCapabilities.data?.codingRecommendations && (
            <div className={e.panel} aria-labelledby="coding-ai-recommend-title">
              <h3 id="coding-ai-recommend-title">Find coding questions with AI</h3>
              <p>Gemini ranks published questions from your company bank. It receives only question titles, prompts, skills, and difficulty; private test cases stay in your workspace.</p>
              <div className={e.grid}>
                <label className={e.field}>
                  Skills
                  <input value={recommendationSkills} onChange={(event) => setRecommendationSkills(event.target.value)} placeholder="Arrays, SQL, problem solving" disabled={locked || recommendationBusy} />
                </label>
                <label className={e.field}>
                  Difficulty
                  <select value={recommendationDifficulty} onChange={(event) => setRecommendationDifficulty(event.target.value)} disabled={locked || recommendationBusy}>
                    <option value="easy">Easy</option><option value="medium">Medium</option><option value="hard">Hard</option>
                  </select>
                </label>
                <label className={e.field}>
                  Number to recommend
                  <input type="number" min={1} max={5} value={recommendationCount} onChange={(event) => { const value = Number(event.target.value); setRecommendationCount(Number.isFinite(value) ? Math.max(1, Math.min(5, value)) : 1); }} disabled={locked || recommendationBusy} />
                </label>
              </div>
              <label className={e.check}>
                <input type="checkbox" checked={recommendationConsent} onChange={(event) => setRecommendationConsent(event.target.checked)} disabled={locked || recommendationBusy} />
                Send these criteria and published question text to Google Gemini under the configured billing-enabled data-processing terms.
              </label>
              <div className={e.actions}>
                <button type="button" disabled={locked || recommendationBusy || !recommendationConsent} onClick={() => void getCodingRecommendations()}>
                  {recommendationBusy ? "Finding questions…" : "Recommend questions"}
                </button>
              </div>
              {recommendations.map((item) => {
                const bankItem = reusableQuestions.data?.find((question) => question.id === item.id && question.revision === item.revision);
                const selectedVersion = questionVersions.some((ref) => ref.id === item.id && ref.revision === item.revision);
                return (
                  <article className={e.panel} key={item.questionVersionId}>
                    <h4>{item.title}</h4>
                    <p>{item.reason}</p>
                    {bankItem && <p>{bankItem.question.prompt}</p>}
                    <button type="button" disabled={locked || !bankItem?.published} aria-pressed={selectedVersion} onClick={() => bankItem && toggleBankQuestion(bankItem, !selectedVersion)}>
                      {selectedVersion ? "Remove from module" : "Add to module draft"}
                    </button>
                  </article>
                );
              })}
            </div>
          )}
          <h2>Reuse questions from your bank</h2>
          <BusyState loading={reusableQuestions.loading} />
          <ApiFeedback
            error={reusableQuestions.error}
            retry={reusableQuestions.reload}
          />
          {reusableQuestions.data
            ?.filter((item) => item.type === type || (type === "programming_language" && item.type === "coding"))
            .map((item) => {
            const selectedVersion = questionVersions.some(
              (ref) => ref.id === item.id && ref.revision === item.revision,
            );
            return (
              <label className={e.check} key={`${item.id}:${item.revision}`}>
                <input
                  type="checkbox"
                  disabled={locked || !item.published}
                  checked={selectedVersion}
                  onChange={(event) => {
                    toggleBankQuestion(item, event.target.checked);
                  }}
                />
                <span>
                  {item.title} · {item.type.replaceAll("_", " ")} · rev{" "}
                  {item.revision}
                  {!item.published ? " · publish first" : ""}
                </span>
              </label>
            );
          })}
        </section>
      </form>
      {publish && module && (
        <ConfirmDialog
          title="Publish this module?"
          description="Your current changes will be saved before publishing. Publishing locks the definition."
          confirmLabel="Publish module"
          intent="success"
          onClose={() => setPublish(false)}
          onConfirm={async () => {
            const form = formRef.current;
            if (!form) throw new Error("The module form is unavailable.");
            const saved = await saveDraft(form);
            const result = await publishModule(saved.id);
            onSaved(result);
            setPublish(false);
          }}
        />
      )}
    </>
  );
}
export function ModuleStudio({ id }: { id?: string }) {
  const params = useSearchParams();
  const router = useRouter();
  const resource = useApiResource<AssessmentModule>(
    id ? `/v1/modules/${resourceId(id)}` : null,
  );
  const video =
    params.get("type") === "recorded_video" ||
    resource.data?.type === "recorded_video";
  const requestedType = params.get("type");
  const initialType =
    requestedType && requestedType in kinds
      ? (requestedType as ModuleDefinition["type"])
      : undefined;
  return (
    <>
      <ProductHeading
        title={
          video
            ? "Video response module"
            : id
              ? "Module question editor"
              : initialType
                ? `${kinds[initialType]} setup`
                : "Question module setup"
        }
        description={
          resource.data
            ? `${resource.data.name} · ${resource.data.published ? "Published" : "Draft"}`
            : "Build a reusable assessment definition."
        }
        className={video ? e.titleBanner : e.largeTitle}
      />
      <BusyState loading={resource.loading} />
      <ApiFeedback error={resource.error} retry={resource.reload} />
      {(!id || resource.data) && (
        <DefinitionEditor
          key={resource.data?.id || "new"}
          module={resource.data}
          video={video}
          initialType={initialType}
          onSaved={(saved) => {
            if (!id)
              router.push(
                `/employer/modules/${resourceId(saved.id)}/questions`,
              );
            else resource.reload();
          }}
        />
      )}
      <WorkspaceFooter />
    </>
  );
}

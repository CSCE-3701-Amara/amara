"use client";
import { useEffect, useState } from "react";
import { ApiError, apiRequest, resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { useUnsavedChanges } from "@/shared/lib/use-unsaved-changes";
import { ConfirmDialog } from "@/shared/ui/product-ui";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import type { PipelineDraft, ModuleSummary } from "../types/invw.types";
import type { PipelineMigrationPreview } from "@/shared/lib/contract.types";
import styles from "./dag-editor.module.css";
import { DagCanvas } from "./dag-canvas";
import { DagConnections } from "./dag-connections";
import { PipelineModulePicker } from "./pipeline-module-picker";
import {
  interviewCompetencies,
  selectInterviewCompetency,
} from "../lib/interview-competencies";
import {
  addConnection,
  normalizeGraph,
  removeConnection,
  removeStage,
  wouldCreateCycle,
  type DagNode,
  type PipelineGraph,
} from "./dag-graph";

type LiveInterviewSettings = NonNullable<DagNode["interview"]>;

function retainReferencedAmaras(
  interview: LiveInterviewSettings,
  rubric: LiveInterviewSettings["rubric"],
): LiveInterviewSettings {
  const used = new Set(rubric.map((criterion) => criterion.amara));
  return {
    ...interview,
    rubric,
    amarat: interview.amarat.filter((amara) => used.has(amara.name)),
  };
}

async function generateAndSaveAIGraph(
  pipeline: PipelineDraft,
  revision = 0,
  options = { seniorityLevels: [] as string[], instructions: "", interviewerIds: [] as string[] },
) {
  const result = await apiRequest<{ summary: string; graph: PipelineGraph }>(
    `/v1/jobs/${resourceId(pipeline.postingId)}/pipeline/ai-draft`,
    { method: "POST", body: { ...options, confirmThirdPartyUse: true } },
  );
  if (!Array.isArray(result.graph?.stages) || !Array.isArray(result.graph?.links))
    throw new Error("Gemini returned an incomplete graph.");
  const saved = await apiRequest<PipelineGraph>(
    `/v1/pipeline-versions/${resourceId(pipeline.versionId)}/graph`,
    { method: "PUT", body: { ...result.graph, revision } },
  );
  return { summary: result.summary, graph: saved };
}

export function DagEditor({
  postingId,
  onChanged,
}: {
  postingId: string;
  /** Called after the graph is saved or published on the server. */
  onChanged?: () => void;
}) {
  const pipeline = useApiResource<PipelineDraft>(
    `/v1/jobs/${resourceId(postingId)}/pipeline`,
  );
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<Error>();
  const assistance = useApiResource<{ pipelineGraphDrafting: boolean }>(
    pipeline.error?.status === 404 ? "/v1/modules/bank/assistance-capabilities" : null,
  );
  async function create(withAI = false) {
    setBusy(true);
    setError(undefined);
    try {
      const draft = await apiRequest<PipelineDraft>(`/v1/jobs/${resourceId(postingId)}/pipeline`, {
        method: "POST",
      });
      if (withAI) await generateAndSaveAIGraph(draft);
    } catch (e) {
      setError(e as Error);
    } finally {
      pipeline.reload();
      setBusy(false);
    }
  }
  return (
    <>
      {pipeline.error?.status === 404 && (
        <section aria-label="Create pipeline graph">
          <h2>Design the pipeline</h2>
          {assistance.data?.pipelineGraphDrafting && (
            <>
              <p>Create a saved draft from your job listing and ready-to-use assessments. This sends the listing and assessment descriptions to Google Gemini.</p>
              <button disabled={busy} onClick={() => void create(true)}>
                {busy ? "Creating pipeline…" : "Create pipeline with AI"}
              </button>
            </>
          )}
          <button disabled={busy} onClick={() => void create()}>
            {busy ? "Creating…" : "Create graph pipeline"}
          </button>
        </section>
      )}
      <BusyState loading={pipeline.loading} message="Loading pipeline…" />
      <ApiFeedback
        error={
          error || (pipeline.error?.status === 404 ? undefined : pipeline.error)
        }
        retry={error ? undefined : pipeline.reload}
      />
      {pipeline.data && (
        <Canvas
          key={pipeline.data.versionId}
          pipeline={pipeline.data}
          onDraftCreated={pipeline.reload}
          onChanged={onChanged}
        />
      )}
    </>
  );
}
function Canvas({
  pipeline,
  onDraftCreated,
  onChanged,
}: {
  pipeline: PipelineDraft;
  onDraftCreated: () => void;
  onChanged?: () => void;
}) {
  const path = `/v1/pipeline-versions/${resourceId(pipeline.versionId)}`;
  const [history, setHistory] = useState<{
    past: PipelineGraph[];
    present: PipelineGraph;
    future: PipelineGraph[];
    /** Last graph loaded from or saved to the server; null until loaded. */
    saved: PipelineGraph | null;
  }>({
    past: [],
    present: { stages: [], links: [] },
    future: [],
    saved: null,
  });
  const graph = history.present;
  const dirty = history.saved !== null && history.present !== history.saved;
  const [selected, select] = useState("");
  const [target, setTarget] = useState("");
  const [zoom, setZoom] = useState(100);
  const [message, setMessage] = useState("");
  const [error, setError] = useState<Error>();
  const [busy, setBusy] = useState(false);
  const [supported, setSupported] = useState(false);
  const [loadResult, setLoadResult] = useState<{
    key: string;
    error?: Error;
  } | null>(null);
  const [loadRetry, setLoadRetry] = useState(0);
  const loadKey = `${path}:${loadRetry}`;
  const loaded = loadResult?.key === loadKey;
  const loadError = loadResult?.key === loadKey ? loadResult.error : undefined;
  const [published, setPublished] = useState(false);
  const [reviewing, setReviewing] = useState(false);
  const [migrationPreview, setMigrationPreview] = useState<PipelineMigrationPreview>();
  const [touched, setTouched] = useState<Record<string, boolean>>({});
  const [validation, setValidation] = useState<{
    valid: boolean;
    issues: {
      code: string;
      message: string;
      stageId?: string;
      field?: string;
    }[];
  }>();
  const [validatedGraph, setValidatedGraph] = useState<PipelineGraph>();
  const [validationError, setValidationError] = useState(false);
  const [validationRetry, setValidationRetry] = useState(0);
  const [seniorityLevels, setSeniorityLevels] = useState("");
  const [aiInstructions, setAIInstructions] = useState("");
  const [interviewerIDs, setInterviewerIDs] = useState<string[]>([]);
  const [confirmAIGeneration, setConfirmAIGeneration] = useState(false);
  const [aiSummary, setAISummary] = useState("");
  useEffect(() => {
    if (!supported) return;
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      void apiRequest<{
        valid: boolean;
        issues: {
          code: string;
          message: string;
          stageId?: string;
          field?: string;
        }[];
      }>(path + "/graph/validate", {
        method: "POST",
        body: graph,
        signal: controller.signal,
      }).then(
        (result) => {
          if (!controller.signal.aborted) {
            setValidatedGraph(graph);
            setValidation(result);
            setValidationError(false);
          }
        },
        () => {
          if (!controller.signal.aborted) {
            setValidation(undefined);
            setValidationError(true);
          }
        },
      );
    }, 400);
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [graph, path, supported, validationRetry]);
  const team = useApiResource<{ data: { id: string; name: string; accountStatus?: string }[] }>(
    "/v1/companies/me/interviewers?limit=100",
  );
  const modules = useApiResource<ModuleSummary[]>("/v1/modules");
  const library = useApiResource<ModuleSummary[]>("/v1/modules/library");
  const assistanceCapabilities = useApiResource<{ pipelineGraphDrafting: boolean }>(
    "/v1/modules/bank/assistance-capabilities",
  );
  useEffect(() => {
    const controller = new AbortController();
    async function load() {
      let error: Error | undefined;
      try {
        const g = await apiRequest<PipelineGraph>(path + "/graph", {
          signal: controller.signal,
        });
        if (!Array.isArray(g.stages) || !Array.isArray(g.links))
          throw new Error("The server returned an invalid graph.");
        if (controller.signal.aborted) return;
        setSupported(true);
        // This effect also re-runs when a preserved route becomes visible
        // again; keep unsaved edits and their undo history in that case.
        const fresh = normalizeGraph(g);
        if (!controller.signal.aborted)
          setHistory((current) =>
            current.saved && current.present !== current.saved
              ? current
              : { past: [], present: fresh, future: [], saved: fresh },
          );
      } catch (e) {
        error = e as Error;
      } finally {
        if (!controller.signal.aborted) setLoadResult({ key: loadKey, error });
      }
    }
    void load();
    return () => controller.abort();
  }, [path, loadKey]);
  const node = graph.stages.find((s) => s.id === selected);
  function fieldIssues(field: string) {
    if (!node || validatedGraph !== graph || !touched[node.id + ":" + field])
      return [];
    return (validation?.issues ?? []).filter(
      (issue) => issue.stageId === node.id && issue.field === field,
    );
  }
  function fieldProps(field: string) {
    const issues = fieldIssues(field);
    return {
      "data-validation-field": field,
      "aria-invalid": issues.length > 0 || undefined,
      "aria-describedby": issues.length ? `pipeline-issue-${field}` : undefined,
      onBlur: () => {
        if (node)
          setTouched((previous) => ({
            ...previous,
            [node.id + ":" + field]: true,
          }));
      },
    };
  }
  function fieldMessages(field: string) {
    const issues = fieldIssues(field);
    return issues.length ? (
      <span id={`pipeline-issue-${field}`}>
        {issues.map((issue) => issue.message).join(" ")}
      </span>
    ) : null;
  }
  function showIssue(stageId: string, field?: string) {
    select(stageId);
    if (!field) return;
    setTouched((previous) => ({ ...previous, [stageId + ":" + field]: true }));
    window.requestAnimationFrame(() =>
      window.requestAnimationFrame(() => {
        document
          .querySelector<HTMLElement>(`[data-validation-field="${field}"]`)
          ?.focus();
      }),
    );
  }

  const locked = pipeline.published || published;
  useUnsavedChanges(dirty && !locked);
  function resetGraph(present: PipelineGraph) {
    setHistory({ past: [], present, future: [], saved: present });
  }
  function setGraph(change: (current: PipelineGraph) => PipelineGraph) {
    setValidation(undefined);
    setHistory((current) => {
      const next = change(current.present);
      if (next === current.present) return current;
      return {
        ...current,
        past: [...current.past.slice(-49), current.present],
        present: next,
        future: [],
      };
    });
  }
  function restore(redo: boolean) {
    setValidation(undefined);
    setHistory((current) => {
      if (redo) {
        if (!current.future.length) return current;
        return {
          ...current,
          past: [...current.past.slice(-49), current.present],
          present: current.future[0],
          future: current.future.slice(1),
        };
      }
      if (!current.past.length) return current;
      return {
        ...current,
        past: current.past.slice(0, -1),
        present: current.past[current.past.length - 1],
        future: [current.present, ...current.future],
      };
    });
    select("");
    setMessage(
      redo ? "Graph change redone locally." : "Graph change undone locally.",
    );
  }
  function update(id: string, patch: Partial<DagNode>) {
    setGraph((g) => ({
      ...g,
      stages: g.stages.map((s) => (s.id === id ? { ...s, ...patch } : s)),
    }));
  }
  function connect() {
    if (!node || !target) return;
    if (wouldCreateCycle(graph, selected, target)) {
      setMessage("This connection would create a cycle.");
      return;
    }
    setGraph((current) => addConnection(current, selected, target));
    setMessage("");
  }
  async function save() {
    setBusy(true);
    setError(undefined);
    try {
      resetGraph(
        await apiRequest<PipelineGraph>(path + "/graph", {
          method: "PUT",
          body: graph,
        }),
      );
      select("");
      setMessage("Graph saved.");
      onChanged?.();
    } catch (e) {
      setError(e as Error);
    } finally {
      setBusy(false);
    }
  }
  async function openPublishReview() {
    setBusy(true);
    setError(undefined);
    try {
      if (dirty || !history.saved) {
        const saved = await apiRequest<PipelineGraph>(path + "/graph", {
          method: "PUT",
          body: graph,
        });
        resetGraph(saved);
      }
      const preview = await apiRequest<PipelineMigrationPreview>(
        path + "/migration-preview",
      );
      setMigrationPreview(preview);
      setReviewing(true);
    } catch (cause) {
      setError(cause as Error);
    } finally {
      setBusy(false);
    }
  }

  async function generateAIGraph() {
    if (busy || locked) return;
    setBusy(true);
    setError(undefined);
    setMessage("Gemini is reading the listing and assembling a complete pipeline graph…");
    try {
      const result = await generateAndSaveAIGraph(pipeline, graph.revision, {
        seniorityLevels: seniorityLevels
          .split(",")
          .map((level) => level.trim())
          .filter(Boolean),
        instructions: aiInstructions.trim(),
        interviewerIds: interviewerIDs,
      });
      resetGraph(result.graph);
      select(result.graph.stages[0]?.id ?? "");
      setAISummary(result.summary);
      setMessage(`Created and saved ${result.graph.stages.length} stages. Review the graph before publishing.`);
      onChanged?.();
      setConfirmAIGeneration(false);
    } catch (cause) {
      setError(cause as Error);
      setMessage("");
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      {!loaded && <BusyState loading message="Loading pipeline graph…" />}
      {loadError && (
        <ApiFeedback
          error={loadError}
          retry={() => {
            setLoadRetry((attempt) => attempt + 1);
          }}
        />
      )}
      {loaded && !loadError && !supported && !locked && (
        <p className={styles.notice}>
          Graph editing is unavailable for this pipeline. You can view its
          stages below.
        </p>
      )}
      <section
        aria-label="Pipeline graph"
        className={styles.designer}
        hidden={!loaded || !supported}
      >
      <div className={styles.heading}>
        <div>
          <h2>Design the pipeline</h2>
          <p>
            Build the path candidates follow, from their first stage to their
            last.
          </p>
        </div>
        <span className={styles.status}>{locked ? "Published" : "Draft"}</span>
      </div>
      <div className={styles.guide}>
        <span>
          <b>1</b> Add a stage
        </span>
        <span>
          <b>2</b> Select and set it up
        </span>
        <span>
          <b>3</b> Connect stages
        </span>
      </div>
      {!locked && assistanceCapabilities.data?.pipelineGraphDrafting && (
        <section className={styles.aiBuilder} aria-labelledby="pipeline-ai-title">
          <div className={styles.aiBuilderHeading}>
            <div>
              <h3 id="pipeline-ai-title">Build a first draft with AI</h3>
              <p>
                Create a complete graph from your job listing using ready-to-use assessments.
                Your graph is saved as a draft. Review and adjust the stages before publishing.
              </p>
            </div>
            <span>{modules.data?.length ?? 0} available assessments</span>
          </div>
          <details>
            <summary>Customize your pipeline (optional)</summary>
            <div className={styles.aiBuilderFields}>
              <label>
                Seniority levels
                <input
                  value={seniorityLevels}
                  onChange={(event) => setSeniorityLevels(event.target.value)}
                  placeholder="Entry, mid, senior"
                  disabled={busy}
                  aria-describedby="pipeline-ai-level-hint"
                />
                <small id="pipeline-ai-level-hint">Separate levels with commas. Leave blank to use the listing or let AI suggest an appropriate level.</small>
              </label>
              <label className={styles.aiInstructions}>
                What should this pipeline focus on? <span>(optional)</span>
                <textarea
                  value={aiInstructions}
                  onChange={(event) => setAIInstructions(event.target.value)}
                  placeholder="For example: include a practical coding screen, then a collaboration interview. Keep the process to four stages."
                  maxLength={1500}
                  disabled={busy}
                />
                <small>Gemini also reads the job description and seniority levels. You can adjust every generated stage before saving.</small>
              </label>
              <fieldset>
                <legend>Interviewers for any live interview stages</legend>
                {team.data?.data.filter((person) => person.accountStatus === "active").map((person) => (
                  <label key={person.id}>
                    <input
                      type="checkbox"
                      checked={interviewerIDs.includes(person.id)}
                      disabled={busy || team.loading}
                      onChange={(event) => setInterviewerIDs((current) => event.target.checked
                        ? [...current, person.id]
                        : current.filter((id) => id !== person.id))}
                    />
                    {person.name}
                  </label>
                ))}
                {!team.loading && !team.data?.data.some((person) => person.accountStatus === "active") && (
                  <small>You can create assessment stages now and add live interviews later.</small>
                )}
              </fieldset>
            </div>
          </details>
          <p className={styles.aiConsent}>
            Creating a pipeline sends the job listing, assessment descriptions, and any optional instructions to Google Gemini.
            Candidate advancement stays under your team’s control. Assign reviewers before publishing assessments that need human grading.
          </p>
          <div className={styles.aiBuilderActions}>
            <button
              type="button"
              className={styles.aiButton}
              disabled={busy || modules.loading || team.loading || !!modules.error}
              onClick={() => graph.stages.length ? setConfirmAIGeneration(true) : void generateAIGraph()}
            >
              {busy ? "Creating pipeline…" : "Create pipeline with AI"}
            </button>
            {busy && <span role="status">The graph will appear here as soon as Gemini returns a validated draft.</span>}
          </div>
          {aiSummary && <p className={styles.aiSummary}>{aiSummary}</p>}
          <ApiFeedback error={modules.error} retry={modules.reload} />
          <ApiFeedback error={assistanceCapabilities.error} retry={assistanceCapabilities.reload} />
        </section>
      )}
      <div className={styles.toolbar}>
        <div className={styles.historyActions}>
          <button
            type="button"
            aria-label="Undo graph change"
            disabled={locked || busy || !history.past.length}
            onClick={() => restore(false)}
          >
            Undo
          </button>
          <button
            type="button"
            aria-label="Redo graph change"
            disabled={locked || busy || !history.future.length}
            onClick={() => restore(true)}
          >
            Redo
          </button>
          <button
            disabled={locked || busy || !supported}
            onClick={() => {
              const id = crypto.randomUUID();
              setGraph((g) => ({
                ...g,
                stages: [
                  ...g.stages,
                  {
                    id,
                    name: (() => {
                      const names = new Set(
                        g.stages.map((stage) => stage.name.trim()),
                      );
                      let number = 1;
                      while (names.has(`Assessment ${number}`)) number++;
                      return `Assessment ${number}`;
                    })(),
                    type: "assessment",
                    scheduledStartAt: "",
                    scheduledEndAt: "",
                    advancementRule: "completion",
                    feedbackMode: "ai_with_approval",
                    moduleIds: [],
                    x: 40 + (g.stages.length % 3) * 260,
                    y: 40 + Math.floor(g.stages.length / 3) * 200,
                  },
                ],
              }));
              select(id);
            }}
          >
            <span aria-hidden="true">＋ </span>Add stage
          </button>
        </div>
        <div className={styles.zoom} aria-label="Canvas zoom">
          <button
            aria-label="Zoom out"
            onClick={() => setZoom((z) => Math.max(30, z - 10))}
          >
            −
          </button>
          <output>{zoom}%</output>
          <button
            aria-label="Zoom in"
            onClick={() => setZoom((z) => Math.min(150, z + 10))}
          >
            +
          </button>
        </div>
        <span className={styles.toolbarSpacer} />
        <div className={styles.graphActions}>
          <button
            disabled={locked || busy || !supported || !dirty}
            onClick={() => void save()}
          >
            Save graph draft
          </button>
          <button
            className={styles.publish}
            disabled={
              locked ||
              busy ||
              !supported ||
              validatedGraph !== graph ||
              !validation?.valid
            }
            onClick={() => void openPublishReview()}
          >
            Publish graph
          </button>
        </div>
      </div>
      {locked && (
        <p className={styles.notice}>
          Existing applications keep this version and their progress.
          <button
            disabled={busy}
            onClick={async () => {
              setBusy(true);
              setError(undefined);
              try {
                await apiRequest(
                  `/v1/jobs/${resourceId(pipeline.postingId)}/pipeline/draft`,
                  { method: "POST" },
                );
                onDraftCreated();
              } catch (cause) {
                setError(cause as Error);
              } finally {
                setBusy(false);
              }
            }}
          >
            Create editable copy
          </button>
        </p>
      )}
      <section aria-label="Pipeline validation">
        <h3>Pipeline readiness</h3>
        {validationError ? (
          <p role="alert">
            Validation is unavailable.{" "}
            <button
              type="button"
              onClick={() => {
                setValidationError(false);
                setValidationRetry((value) => value + 1);
              }}
            >
              Try again
            </button>
          </p>
        ) : !validation || validatedGraph !== graph ? (
          <p role="status">Checking pipeline…</p>
        ) : validation.valid ? (
          <p role="status">Ready to publish</p>
        ) : (
          <>
            <p role="status">
              {validation.issues.length}{" "}
              {validation.issues.length === 1 ? "issue" : "issues"} to resolve
              before publishing
            </p>
            <ul>
              {validation.issues.map((issue, index) => (
                <li key={index}>
                  {issue.stageId ? (
                    <button
                      type="button"
                      onClick={() => showIssue(issue.stageId!, issue.field)}
                    >
                      {graph.stages.find((stage) => stage.id === issue.stageId)
                        ?.name || "Stage"}
                      : {issue.message}
                    </button>
                  ) : (
                    issue.message
                  )}
                </li>
              ))}
            </ul>
          </>
        )}
      </section>
      <div className={styles.canvasHeading}>
        <div>
          <strong>Candidate journey</strong>
          <span>
            {graph.stages.length} stages · {graph.links.length} connections
          </span>
        </div>
        <p>Drag stages to arrange them. Select a stage to edit it.</p>
      </div>
      <div className={styles.layout}>
        <DagCanvas
          graph={graph}
          selectedStageId={selected}
          issueCounts={
            validatedGraph === graph
              ? (validation?.issues ?? []).reduce<Record<string, number>>(
                  (counts, issue) => {
                    if (issue.stageId)
                      counts[issue.stageId] = (counts[issue.stageId] ?? 0) + 1;
                    return counts;
                  },
                  {},
                )
              : {}
          }
          zoom={zoom}
          disabled={locked || busy}
          onSelect={select}
          onUpdate={update}
        />
        <aside className={styles.inspector} aria-label="Stage editor">
          {node ? (
            <fieldset disabled={locked || busy}>
              <legend>Stage settings</legend>
              <p className={styles.inspectorIntro}>
                Editing <strong>{node.name}</strong>. Changes are saved with the
                graph draft.
              </p>
              <label>
                Advancement rule
                <select
                  {...fieldProps("advancementRule")}
                  value={node.advancementRule || "completion"}
                  onChange={(e) =>
                    update(node.id, {
                      advancementRule: e.target
                        .value as DagNode["advancementRule"],
                      scoreThreshold:
                        e.target.value === "threshold"
                          ? (node.scoreThreshold ?? 70)
                          : undefined,
                    })
                  }
                >
                  <option value="completion">On completion</option>
                  <option value="manual">Hiring manager decision</option>
                  <option value="threshold">Score threshold</option>
                </select>
                {fieldMessages("advancementRule")}
              </label>
              <label>
                Candidate feedback
                <select
                  {...fieldProps("feedbackMode")}
                  value={node.feedbackMode || "ai_with_approval"}
                  onChange={(event) =>
                    update(node.id, {
                      feedbackMode: event.target.value as DagNode["feedbackMode"],
                    })
                  }
                >
                  <option value="human">Human written</option>
                  <option value="ai">AI generated</option>
                  <option value="ai_with_approval">AI generated, manager approval</option>
                </select>
              </label>
              {node.advancementRule === "threshold" && (
                <>
                  <label>
                    Stage score threshold
                    <input
                      {...fieldProps("scoreThreshold")}
                      type="number"
                      min="0"
                      max="100"
                      value={node.scoreThreshold ?? 70}
                      onChange={(e) =>
                        update(node.id, {
                          scoreThreshold: Number(e.target.value),
                        })
                      }
                    />
                  </label>
                  <label>
                    Below threshold
                    <select
                      {...fieldProps("belowThresholdAction")}
                      value={node.belowThresholdAction || "hold"}
                      onChange={(e) =>
                        update(node.id, {
                          belowThresholdAction: e.target.value as
                            "hold" | "reject",
                        })
                      }
                    >
                      <option value="hold">Hold for review</option>
                      <option value="reject">Reject application</option>
                    </select>
                  </label>
                </>
              )}

              <label>
                Stage type
                <select
                  {...fieldProps("type")}
                  value={node.type}
                  onChange={(e) =>
                    update(
                      node.id,
                      e.target.value === "assessment"
                        ? {
                            type: "assessment",
                            interview: undefined,
                            moduleIds: [],
                          }
                        : {
                            type: "live_interview",
                            advancementRule: "threshold",
                            scoreThreshold: 70,
                            moduleIds: [],
                            interview: {
                              durationMinutes: 30,
                              interviewerIds: [],
                              threshold: 70,
                              rubric: [
                                {
                                  description: "Explain reasoning",
                                  amara: "Communication",
                                },
                              ],
                              amarat: [
                                {
                                  name: "Communication",
                                  crest: "speech",
                                  domain: "Communication",
                                  description: "Clear reasoning",
                                },
                              ],
                            },
                          },
                    )
                  }
                >
                  <option value="assessment">Assessment</option>
                  <option value="live_interview">Live interview</option>
                </select>
              </label>
              {node.type === "assessment" && (
                <div tabIndex={-1} {...fieldProps("graderIds")}>
                  <strong>Assessment graders</strong>
                  <p className={styles.inspectorIntro}>
                    Only active interviewers selected here can be assigned to
                    review written answers from this stage.
                  </p>
                  {team.data?.data
                    .filter((person) => person.accountStatus === "active")
                    .map((person) => (
                      <label key={person.id}>
                        <input
                          type="checkbox"
                          checked={(node.graderIds ?? []).includes(person.id)}
                          onChange={(event) =>
                            update(node.id, {
                              graderIds: event.target.checked
                                ? [...(node.graderIds ?? []), person.id]
                                : (node.graderIds ?? []).filter(
                                    (id) => id !== person.id,
                                  ),
                            })
                          }
                        />
                        {person.name}
                      </label>
                    ))}
                  {team.error && (
                    <p role="alert">Could not load available graders.</p>
                  )}
                  {fieldMessages("graderIds")}
                </div>
              )}
              {node.interview && (
                <>
                  <div>
                    <strong>Video meeting: Google Meet</strong>
                    <p>A meeting link and calendar invitations are created automatically when the candidate confirms an available time.</p>
                  </div>
                  <label>
                    Interview duration (minutes)
                    <input
                      {...fieldProps("interview.durationMinutes")}
                      type="number"
                      min="1"
                      value={node.interview.durationMinutes}
                      onChange={(e) =>
                        update(node.id, {
                          interview: {
                            ...node.interview!,
                            durationMinutes: Number(e.target.value),
                          },
                        })
                      }
                    />
                  </label>
                  <label>
                    <span>Interview format</span>
                    <span>
                      <input
                        type="checkbox"
                        checked={Boolean(node.interview.behavioral)}
                        onChange={(event) => {
                          const behavioral = event.target.checked;
                          update(node.id, {
                            advancementRule: behavioral
                              ? "manual"
                              : node.advancementRule === "manual"
                                ? "threshold"
                                : node.advancementRule,
                            scoreThreshold: behavioral
                              ? undefined
                              : node.scoreThreshold,
                            interview: {
                              ...node.interview!,
                              behavioral,
                              threshold: behavioral
                                ? null
                                : (node.interview!.threshold ?? 70),
                            },
                          });
                        }}
                      />
                      Qualitative behavioral interview (hiring manager makes
                      the advancement decision; no numeric threshold)
                    </span>
                  </label>
                  {!node.interview.behavioral && (
                    <label>
                      Interview pass threshold
                      <input
                        {...fieldProps("interview.threshold")}
                        type="number"
                        min="0"
                        max="100"
                        value={node.interview.threshold ?? ""}
                        onChange={(e) =>
                          update(node.id, {
                            interview: {
                              ...node.interview!,
                              threshold:
                                e.target.value === ""
                                  ? null
                                  : Number(e.target.value),
                            },
                          })
                        }
                      />
                      {fieldMessages("interview.threshold")}
                    </label>
                  )}
                  <div
                    tabIndex={-1}
                    {...fieldProps("interview.interviewerIds")}
                  >
                    <strong>Interviewers</strong>
                    <p className={styles.inspectorIntro}>
                      Everyone selected must publish availability before
                      candidates can book a shared time.
                    </p>
                    <label>
                      <input
                        type="checkbox"
                        checked={node.interview.hiringManagerAssigned ?? false}
                        onChange={(event) =>
                          update(node.id, {
                            interview: {
                              ...node.interview!,
                              hiringManagerAssigned: event.target.checked,
                            },
                          })
                        }
                      />
                      Assign me as the hiring manager
                    </label>
                    {team.data?.data.map((person) => (
                      <label key={person.id}>
                        <input
                          type="checkbox"
                          checked={node.interview!.interviewerIds.includes(
                            person.id,
                          )}
                          onChange={(e) =>
                            update(node.id, {
                              interview: {
                                ...node.interview!,
                                interviewerIds: e.target.checked
                                  ? [
                                      ...node.interview!.interviewerIds,
                                      person.id,
                                    ]
                                  : node.interview!.interviewerIds.filter(
                                      (id) => id !== person.id,
                                    ),
                              },
                            })
                          }
                        />
                        {person.name}
                      </label>
                    ))}
                    {team.error && (
                      <p role="alert">Could not load interviewers.</p>
                    )}
                    {fieldMessages("interview.interviewerIds")}
                  </div>
                  <div className={styles.connectionHeading}>
                    <h3>Scorecard rubric</h3>
                    <p>
                      Add the criteria interviewers will rate. Every criterion
                      must map to a competency. Choose technical or behavioral
                      competencies that match the role and interview focus.
                    </p>
                  </div>
                  {node.interview.rubric.map((criterion, index) => (
                    <div
                      key={`criterion-${index}`}
                      className={styles.rubricItem}
                    >
                      <strong>Criterion {index + 1}</strong>
                      <label>
                        What should interviewers assess?
                        <input
                          {...fieldProps("interview.rubric")}
                          aria-label={`Rubric criterion ${index + 1}`}
                          value={criterion.description}
                          onChange={(event) =>
                            update(node.id, {
                              interview: {
                                ...node.interview!,
                                rubric: node.interview!.rubric.map((item, i) =>
                                  i === index
                                    ? { ...item, description: event.target.value }
                                    : item,
                                ),
                              },
                            })
                          }
                        />
                      </label>
                      <label>
                        Competency
                        <select
                          value={criterion.amara}
                          aria-label={`Competency for criterion ${index + 1}`}
                          onChange={(event) =>
                            update(node.id, {
                              interview: selectInterviewCompetency(
                                node.interview!,
                                index,
                                event.target.value,
                              ),
                            })
                          }
                        >
                          {node.interview?.amarat.map((amara) => (
                            <option key={amara.name} value={amara.name}>
                              {amara.name}
                            </option>
                          ))}
                          {([
                            "Core competencies",
                            "Technical competencies",
                            "Behavioral competencies",
                          ] as const).map((group) => (
                            <optgroup key={group} label={group}>
                              {interviewCompetencies
                                .filter((preset) => preset.group === group &&
                                  !node.interview!.amarat.some((amara) => amara.name === preset.name))
                                .map((preset) => (
                                  <option key={preset.name} value={preset.name}>
                                    {preset.name}
                                  </option>
                                ))}
                            </optgroup>
                          ))}
                        </select>
                      </label>
                      <button
                        type="button"
                        disabled={!node.interview || node.interview.rubric.length <= 1}
                        onClick={() => {
                          const rubric = node.interview!.rubric.filter(
                            (_, i) => i !== index,
                          );
                          update(node.id, {
                            interview: retainReferencedAmaras(
                              node.interview!,
                              rubric,
                            ),
                          });
                        }}
                      >
                        Remove criterion
                      </button>
                    </div>
                  ))}
                  <button
                    type="button"
                    onClick={() => {
                      const nextIndex = node.interview!.rubric.length + 1;
                      update(node.id, {
                        interview: {
                          ...node.interview!,
                          rubric: [
                            ...node.interview!.rubric,
                            {
                              description: `Criterion ${nextIndex}`,
                              amara: node.interview!.amarat[0]?.name ?? "",
                            },
                          ],
                        },
                      });
                    }}
                  >
                    Add rubric criterion
                  </button>
                  <div className={styles.connectionHeading}>
                    <h3>Competency mappings</h3>
                    <p>
                      Each competency needs a name and description so submitted
                      ratings can be credited accurately.
                    </p>
                  </div>
                  {node.interview.amarat.map((amara, index) => (
                    <fieldset
                      key={`amara-${index}`}
                      className={styles.competencyCard}
                    >
                      <legend>{amara.name || `Competency ${index + 1}`}</legend>
                      <label>
                        Name
                        <input
                          value={amara.name}
                          aria-label={`Competency ${index + 1} name`}
                          onChange={(event) => {
                            const name = event.target.value;
                            update(node.id, {
                              interview: {
                                ...node.interview!,
                                amarat: node.interview!.amarat.map((item, i) =>
                                  i === index ? { ...item, name } : item,
                                ),
                                rubric: node.interview!.rubric.map((item) =>
                                  item.amara === amara.name
                                    ? { ...item, amara: name }
                                    : item,
                                ),
                              },
                            });
                          }}
                        />
                      </label>
                      <label>
                        Domain
                        <input
                          value={amara.domain}
                          aria-label={`Competency ${index + 1} domain`}
                          onChange={(event) =>
                            update(node.id, {
                              interview: {
                                ...node.interview!,
                                amarat: node.interview!.amarat.map((item, i) =>
                                  i === index
                                    ? { ...item, domain: event.target.value }
                                    : item,
                                ),
                              },
                            })
                          }
                        />
                      </label>
                      <label>
                        Crest
                        <input
                          value={amara.crest}
                          aria-label={`Competency ${index + 1} crest`}
                          onChange={(event) =>
                            update(node.id, {
                              interview: {
                                ...node.interview!,
                                amarat: node.interview!.amarat.map((item, i) =>
                                  i === index
                                    ? { ...item, crest: event.target.value }
                                    : item,
                                ),
                              },
                            })
                          }
                        />
                      </label>
                      <label>
                        Description
                        <input
                          value={amara.description}
                          aria-label={`Competency ${index + 1} description`}
                          onChange={(event) =>
                            update(node.id, {
                              interview: {
                                ...node.interview!,
                                amarat: node.interview!.amarat.map((item, i) =>
                                  i === index
                                    ? { ...item, description: event.target.value }
                                    : item,
                                ),
                              },
                            })
                          }
                        />
                      </label>
                      <button
                        type="button"
                        disabled={!node.interview || node.interview.amarat.length <= 1}
                        onClick={() => {
                          const replacement = node.interview!.amarat.find(
                            (item) => item.name !== amara.name,
                          );
                          if (!replacement) return;
                          update(node.id, {
                            interview: {
                              ...node.interview!,
                              amarat: node.interview!.amarat.filter(
                                (_, i) => i !== index,
                              ),
                              rubric: node.interview!.rubric.map((item) =>
                                item.amara === amara.name
                                  ? { ...item, amara: replacement.name }
                                  : item,
                              ),
                            },
                          });
                        }}
                      >
                        Remove competency
                      </button>
                    </fieldset>
                  ))}
                  <button
                    type="button"
                    onClick={() => {
                      let number = node.interview!.amarat.length + 1;
                      const currentNames = new Set(
                        node.interview!.amarat.map((item) => item.name),
                      );
                      while (currentNames.has(`Competency ${number}`)) number++;
                      const name = `Competency ${number}`;
                      update(node.id, {
                        interview: {
                          ...node.interview!,
                          amarat: [
                            ...node.interview!.amarat,
                            {
                              name,
                              crest: "spark",
                              domain: "Interview",
                              description: `Demonstrates ${name.toLowerCase()}`,
                            },
                          ],
                          rubric: [
                            ...node.interview!.rubric,
                            { description: `Assess ${name.toLowerCase()}`, amara: name },
                          ],
                        },
                      });
                    }}
                  >
                    Add competency and rubric criterion
                  </button>
                  {fieldMessages("interview.rubric")}
                </>
              )}
              <label>
                Name
                <input
                  aria-label="Name"
                  {...fieldProps("name")}
                  value={node.name}
                  onChange={(e) => update(node.id, { name: e.target.value })}
                />
                {fieldMessages("name")}
              </label>
              {(["scheduledStartAt", "scheduledEndAt"] as const).map(
                (field) => (
                  <label key={field}>
                    {field === "scheduledStartAt" ? "Opens at" : "Deadline"}
                    <input
                      {...fieldProps(field)}
                      type="datetime-local"
                      value={
                        node[field]
                          ? new Date(
                              Date.parse(node[field]) -
                                new Date(node[field]).getTimezoneOffset() *
                                  60000,
                            )
                              .toISOString()
                              .slice(0, 16)
                          : ""
                      }
                      onChange={(e) =>
                        update(node.id, {
                          [field]: e.target.value
                            ? new Date(e.target.value).toISOString()
                            : "",
                        })
                      }
                    />
                    {fieldMessages(field)}
                  </label>
                ),
              )}
              {node.type === "assessment" && (
                <div tabIndex={-1} {...fieldProps("moduleIds")}>
                  <PipelineModulePicker
                    key={node.id}
                    modules={modules.data ?? []}
                    library={library.data ?? []}
                    selected={node.moduleIds ?? []}
                    disabled={locked || busy}
                    onToggle={(id, checked) =>
                      update(node.id, {
                        moduleIds: checked
                          ? [...(node.moduleIds ?? []), id]
                          : node.moduleIds?.filter((value) => value !== id),
                      })
                    }
                    onCopyingChange={setBusy}
                    onCopy={(module) => {
                      update(node.id, {
                        moduleIds: [...(node.moduleIds ?? []), module.id],
                      });
                      modules.reload();
                    }}
                  />
                  {fieldMessages("moduleIds")}
                </div>
              )}
              {[
                "scoreThreshold",
                "belowThresholdAction",
                "type",
                "interview.durationMinutes",
                "interview.threshold",
                "interview.rubric",
                "interview.interviewerIds",
              ].map((field) => (
                <div key={field}>{fieldMessages(field)}</div>
              ))}
              <DagConnections
                graph={graph}
                node={node}
                target={target}
                onTargetChange={setTarget}
                onConnect={connect}
                onRemoveConnection={(edge) =>
                  setGraph((current) => removeConnection(current, edge))
                }
                onRemoveStage={() => {
                  setGraph((current) => removeStage(current, node.id));
                  select("");
                }}
              />
            </fieldset>
          ) : (
            <div className={styles.emptyInspector}>
              <span aria-hidden="true">◇</span>
              <h3>Select a stage</h3>
              <p>
                Choose a stage on the canvas to edit its details and connect it
                to the next step.
              </p>
            </div>
          )}
        </aside>
      </div>
      {message && <p role="status">{message}</p>}
      <ApiFeedback error={error} />
      {error &&
        (!supported ||
          (error instanceof ApiError && error.code === "graph_conflict")) && (
          <div>
            {dirty && (
              <button
                type="button"
                onClick={() => {
                  const url = URL.createObjectURL(
                    new Blob([JSON.stringify(graph, null, 2)], {
                      type: "application/json",
                    }),
                  );
                  const link = document.createElement("a");
                  link.href = url;
                  link.download = "pipeline-draft.json";
                  link.click();
                  URL.revokeObjectURL(url);
                }}
              >
                Download my draft
              </button>
            )}
            {dirty && supported && (
              <button
                type="button"
                disabled={busy}
                onClick={async () => {
                  if (
                    !window.confirm(
                      "Keeping your draft will replace the latest saved graph the next time you save. Continue?",
                    )
                  )
                    return;
                  setBusy(true);
                  try {
                    const latest = await apiRequest<PipelineGraph>(
                      path + "/graph",
                    );
                    setHistory((current) => ({
                      ...current,
                      present: {
                        ...current.present,
                        revision: latest.revision ?? 0,
                      },
                    }));
                    setError(undefined);
                    setMessage(
                      "Your draft is ready to save over the latest version.",
                    );
                  } catch (cause) {
                    setError(cause as Error);
                  } finally {
                    setBusy(false);
                  }
                }}
              >
                Keep my draft
              </button>
            )}
            <button
              type="button"
              disabled={busy}
              onClick={async () => {
                if (
                  dirty &&
                  !window.confirm(
                    "Replace your local edits with the latest saved graph? Download your draft first if you want to keep a copy.",
                  )
                )
                  return;
                setBusy(true);
                try {
                  const latest = normalizeGraph(
                    await apiRequest<PipelineGraph>(path + "/graph"),
                  );
                  resetGraph(latest);
                  setSupported(true);
                  setError(undefined);
                  select("");
                } catch (cause) {
                  setError(cause as Error);
                } finally {
                  setBusy(false);
                }
              }}
            >
              Load latest saved graph
            </button>
          </div>
        )}
      {confirmAIGeneration && (
        <ConfirmDialog
          title="Replace the graph in this editor?"
          description="Gemini will create and save a new draft graph, replacing the current graph. Review it before publishing."
          confirmLabel="Generate new graph"
          intent="warning"
          onConfirm={generateAIGraph}
          onClose={() => {
            setConfirmAIGeneration(false);
          }}
        />
      )}
      {reviewing && migrationPreview && (
        <ConfirmDialog
          title="Publish this pipeline?"
          description={`Version ${migrationPreview.versionNumber} will be used for new applications. Existing applications remain pinned to their assigned version. Review this read-only impact preview before publishing.`}
          confirmLabel="Publish pipeline"
          onClose={() => {
            setReviewing(false);
            setMigrationPreview(undefined);
          }}
          onConfirm={async () => {
            setBusy(true);
            try {
              await apiRequest<void>(path + "/publish", {
                method: "POST",
                body: { revision: history.saved?.revision ?? 0 },
              });
              setPublished(true);
              setReviewing(false);
              setMigrationPreview(undefined);
              onChanged?.();
              setMessage("Pipeline published.");
            } catch (e) {
              setError(e as Error);
              if (e instanceof ApiError && e.code === "graph_validation") {
                setReviewing(false);
                setValidation(undefined);
                setValidationRetry((value) => value + 1);
                return;
              }
              throw e;
            } finally {
              setBusy(false);
            }
          }}
        >
          <section
            className={styles.publishPreview}
            aria-label="Pipeline impact preview"
          >
            <h3>Impact preview</h3>
            {migrationPreview.previousVersionNumber ? (
              <p>
                {migrationPreview.activeCandidateCount} active{" "}
                {migrationPreview.activeCandidateCount === 1
                  ? "application"
                  : "applications"}{" "}
                on version {migrationPreview.previousVersionNumber} will stay there.
              </p>
            ) : (
              <p>This is the first published version.</p>
            )}
            {migrationPreview.sourceStages.length > 0 && (
              <ul>
                {migrationPreview.sourceStages.map((stage) => (
                  <li key={stage.sourceStageId}>
                    <strong>{stage.sourceStageName}</strong>:{" "}
                    {stage.activeCandidateCount} active{" "}
                    {stage.activeCandidateCount === 1
                      ? "application"
                      : "applications"}
                    {stage.suggestedDestinationStageName ? (
                      <>
                        {" · matching stage in this version: "}
                        {stage.suggestedDestinationStageName}
                      </>
                    ) : (
                      " · no matching stage in this version"
                    )}
                  </li>
                ))}
              </ul>
            )}
            {migrationPreview.addedStages.length > 0 && (
              <p>
                New stages for applications using this version:{" "}
                {migrationPreview.addedStages
                  .map((stage) => stage.name)
                  .join(", ")}.
              </p>
            )}
          </section>
        </ConfirmDialog>
      )}
      </section>
    </>
  );
}

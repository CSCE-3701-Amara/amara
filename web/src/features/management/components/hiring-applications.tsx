"use client";
import { EvaluationReportDownload } from "@/features/ana/components/evaluation-report-download";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useMemo, useState } from "react";
import { apiRequest, resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import type {
  ApplicationScorecard,
  FinalistPage,
  ManagedApplicationPage,
} from "@/shared/lib/contract.types";
import type { RuntimePipelineDashboard } from "@/features/invw/types/runtime.types";
import type { PipelineDraft } from "@/features/invw/types/invw.types";
import { ThresholdReview } from "@/features/invw/components/threshold-review";
import {
  ConfirmDialog,
  EmptyState,
  ProductHeading,
  Stats,
  UnavailableNotice,
  WorkspaceFooter,
} from "@/shared/ui/product-ui";
import e from "@/shared/ui/editor.module.css";
import { PlannedRead } from "./planned-read";
import { PipelineDashboardGraph } from "./pipeline-dashboard-graph";
import { ReportEntity } from "@/features/auth/components/report-entity";
import s from "./hiring-applications.module.css";

const MAX_COMPARISON_SIZE = 4;

function identity(row: ApplicationScorecard) {
  return row.identity?.name || `Candidate ${row.anonymousIdentifier}`;
}

function stageStatus(status: string) {
  return status
    .replaceAll("_", " ")
    .replace(/\b\w/g, (letter) => letter.toUpperCase());
}

function buildDashboardInsights(dashboard?: RuntimePipelineDashboard) {
  const evidence = new Map<
    string,
    {
      stageId: string;
      stageName: string;
      score: number;
      percentile: number | null;
    }[]
  >();
  for (const stage of dashboard?.stages ?? []) {
    for (const candidate of stage.candidates) {
      if (
        candidate.score === null ||
        !["passed", "rejected", "held"].includes(candidate.status)
      )
        continue;
      evidence.set(candidate.candidate, [
        ...(evidence.get(candidate.candidate) ?? []),
        {
          stageId: stage.id,
          stageName: stage.name,
          score: candidate.score,
          percentile: candidate.percentile,
        },
      ]);
    }
  }
  return [...evidence.entries()]
    .map(([candidate, stages]) => {
      const mean =
        stages.reduce((total, stage) => total + stage.score, 0) / stages.length;
      return {
        candidate,
        mean,
        strengths: stages.filter((stage) => stage.score >= mean),
        areasForDevelopment: stages.filter((stage) => stage.score < mean),
        stages,
      };
    })
    .sort((a, b) => a.candidate.localeCompare(b.candidate));
}

export function HiringApplications({
  id,
  view = "applications",
}: {
  id: string;
  view?:
    "applications" | "finalists" | "comparison" | "scorecard" | "dashboard";
}) {
  const params = useSearchParams();
  const selectionKey = `${view}:${params.getAll("applicationId").join(",")}`;
  const [selectionState, setSelectionState] = useState<{
    key: string;
    ids: string[];
  }>({ key: "", ids: [] });
  const selectionFromUrl =
    view === "finalists"
      ? [...new Set(params.getAll("applicationId"))].slice(
          0,
          MAX_COMPARISON_SIZE,
        )
      : [];
  const selected =
    selectionState.key === selectionKey
      ? selectionState.ids
      : selectionFromUrl;
  const [showRejected, setShowRejected] = useState(false);
  const [screenedOutOnly, setScreenedOutOnly] = useState(false);
  const [dialog, setDialog] = useState<string | null>(null);
  const [dashboardStageId, setDashboardStageId] = useState("");
  const [dashboardVersionId, setDashboardVersionId] = useState("");
  const [dashboardDecisionTarget, setDashboardDecisionTarget] = useState<{
    id: string;
    candidate: string;
    decision: "pass" | "reject";
    expectedStatus: string;
  } | null>(null);
  const [finalistStageSort, setFinalistStageSort] = useState(
    () => params.get("stageId") ?? "",
  );
  // The comparison page is its own route, so the finalists chosen elsewhere
  // arrive in its URL (at most four, matching the comparison layout).
  const compared = view === "comparison" ? params.getAll("applicationId") : [];
  const validComparison =
    compared.length >= 2 &&
    compared.length <= MAX_COMPARISON_SIZE &&
    new Set(compared).size === compared.length;
  const comparisonRouteQuery = new URLSearchParams();
  selected.slice(0, MAX_COMPARISON_SIZE).forEach((applicationId) =>
    comparisonRouteQuery.append("applicationId", applicationId),
  );
  const shortlistRouteQuery = new URLSearchParams();
  compared.forEach((applicationId) =>
    shortlistRouteQuery.append("applicationId", applicationId),
  );
  const comparisonApiQuery = new URLSearchParams({
    applicationIds: compared.join(","),
  }).toString();
  const [offset, setOffset] = useState(0);
  const pipeline = useApiResource<PipelineDraft>(
    view === "comparison" && validComparison
      ? `/v1/jobs/${resourceId(id)}/pipeline`
      : null,
  );
  const list = useApiResource<ManagedApplicationPage>(
    view === "applications"
      ? `/v1/jobs/${resourceId(id)}/applications?limit=20&offset=${offset}${screenedOutOnly ? "&screenedOut=true" : ""}`
      : null,
  );
  const finalistQuery = new URLSearchParams({
    limit: "20",
    offset: String(offset),
  });
  if (showRejected) finalistQuery.set("rejected", "true");
  if (finalistStageSort) finalistQuery.set("stageId", finalistStageSort);
  const finalists = useApiResource<FinalistPage>(
    view === "finalists"
      ? `/v1/jobs/${resourceId(id)}/finalists?${finalistQuery}`
      : null,
  );
  const scorecard = useApiResource<ApplicationScorecard>(
    view === "scorecard"
      ? `/v1/applications/${resourceId(id)}/scorecard`
      : null,
  );
  const comparisons = useApiResource<ApplicationScorecard[]>(
    view === "comparison" && validComparison && pipeline.data
      ? `/v1/pipelines/${resourceId(pipeline.data.id)}/comparison?${comparisonApiQuery}`
      : null,
  );
  const dashboard = useApiResource<RuntimePipelineDashboard>(
    view === "dashboard"
      ? `/v1/jobs/${resourceId(id)}/pipeline/dashboard${dashboardVersionId ? `?versionId=${resourceId(dashboardVersionId)}` : ""}`
      : null,
  );
  const dashboardInsights = useMemo(
    () => buildDashboardInsights(dashboard.data),
    [dashboard.data],
  );
  const selectedDashboardStage =
    dashboard.data?.stages.find((stage) => stage.id === dashboardStageId) ??
    dashboard.data?.stages[0];
  const activeDashboardCandidates =
    selectedDashboardStage?.candidates.filter((candidate) => candidate.active) ??
    [];
  const scoredActiveCandidates = (selectedDashboardStage?.candidates ?? [])
    .filter((candidate) => candidate.active && candidate.score !== null)
    .map((candidate) => candidate.score as number)
    .sort((a, b) => b - a);
  const finalistTarget = dashboard.data?.finalistTarget;
  const activeOutsideScoredGroup =
    (dashboard.data?.active ?? 0) - scoredActiveCandidates.length;
  const desiredStagePasses =
    finalistTarget == null ? null : finalistTarget - Math.max(0, activeOutsideScoredGroup);
  const suggestedCutoff =
    dashboard.data?.currentVersion !== false &&
    selectedDashboardStage?.rule === "threshold" &&
    desiredStagePasses !== null &&
    desiredStagePasses > 0 &&
    desiredStagePasses < scoredActiveCandidates.length
      ? (scoredActiveCandidates[desiredStagePasses - 1] ?? null)
      : null;
  const suggestedPassCount =
    suggestedCutoff === null
      ? null
      : scoredActiveCandidates.filter((score) => score >= suggestedCutoff).length;
  const ranking = params.get("state") === "ranking";
  const cards =
    view === "finalists"
      ? finalists.data?.data
      : view === "comparison"
        ? comparisons.data
        : undefined;
  const title =
    view === "applications"
      ? "Applications"
      : view === "finalists"
        ? ranking
          ? "Finalist ranking"
          : "Finalists"
        : view === "comparison"
          ? "Compare applications"
          : view === "scorecard"
            ? "Application scorecard"
            : "Pipeline dashboard";
  const resources = [
    pipeline,
    list,
    finalists,
    scorecard,
    comparisons,
    dashboard,
  ];
  const error = resources.find((r) => r.error)?.error;
  const loading = resources.some((r) => r.loading);
  const page = list.data?.pagination || finalists.data?.pagination;
  function toggleFinalist(applicationId: string, checked: boolean) {
    const next = checked
      ? selected.length < MAX_COMPARISON_SIZE &&
        !selected.includes(applicationId)
        ? [...selected, applicationId]
        : selected
      : selected.filter((candidateId) => candidateId !== applicationId);
    setSelectionState({ key: selectionKey, ids: next });
  }
  function changePage(nextOffset: number) {
    setSelectionState({ key: selectionKey, ids: [] });
    setOffset(nextOffset);
  }
  const stageNames = [
    ...new Set(
      cards?.flatMap((row) => row.stages.map((stage) => stage.stageName)) || [],
    ),
  ];
  const finalistStages = [
    ...new Map(
      (view === "finalists" ? finalists.data?.data ?? [] : []).flatMap((row) =>
        row.stages.map((stage) => [stage.stageId, stage.stageName] as const),
      ),
    ),
  ];
  return (
    <>
      <ProductHeading
        title={title}
        description={
          view === "comparison"
            ? "Compare up to four shortlisted candidates"
            : view === "scorecard"
              ? scorecard.data
                ? identity(scorecard.data)
                : "Hiring manager workspace"
              : undefined
        }
        compact

        className={
          view === "applications" || view === "finalists"
            ? e.titleBanner
            : undefined
        }
      />
      {view === "dashboard" && (
        <UnavailableNotice>
          Offer counts are not available yet. Pipeline stage activity is shown
          below.
        </UnavailableNotice>
      )}
      {view !== "dashboard" && error?.status === 404 && (
        <UnavailableNotice>
          This hiring view isn’t available yet. Candidate identity stays hidden
          until the server authorizes its release.
        </UnavailableNotice>
      )}
      <PlannedRead
        loading={loading}
        error={error}
        retry={() => resources.forEach((r) => r.reload())}
      />
      {view === "scorecard" && (
        <EvaluationReportDownload key={id} applicationId={id} />
      )}
      {view === "applications" && (
        <label className={e.check}>
          <input
            type="checkbox"
            checked={screenedOutOnly}
            onChange={(event) => {
              setOffset(0);
              setScreenedOutOnly(event.target.checked);
            }}
          />
          Screened-out applications only
        </label>
      )}
      <div className={`${e.tableWrap} ${s.tableWrap}`}>
        {view === "applications" && (
          <table className={`${e.table} ${s.mobileCards}`}>
            <thead>
              <tr>
                <th scope="col">Application</th>
                <th scope="col">Screening</th>
                <th scope="col">Pipeline</th>
              </tr>
            </thead>
            <tbody>
              {list.data?.data.map((row) => (
                <tr key={row.application.id}>
                  <td data-label="Applicant">
                    <Link
                      href={`/employer/applications/${resourceId(row.application.id)}/scorecard`}
                    >
                      {row.identity?.name ||
                        `Candidate ${row.anonymousIdentifier || row.application.referenceNumber}`}
                    </Link>
                    {row.identity?.candidateId && (
                      <ReportEntity
                        targetType="candidate"
                        targetId={row.identity.candidateId}
                        targetLabel={row.identity.name}
                      />
                    )}
                  </td>
                  <td data-label="Screening">
                    {row.application.screenedOut && <strong>Screened out. </strong>}
                    {row.screeningSummary || stageStatus(row.application.status)}
                  </td>
                  <td data-label="Pipeline">
                    <div className={e.actions}>
                      <Link
                        href={`/employer/applications/${resourceId(row.application.id)}/scorecard`}
                      >
                        View scorecard
                      </Link>
                      <Link
                        href={`/employer/applications/${resourceId(row.application.id)}/candidate-profile`}
                      >
                        View candidate profile
                      </Link>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        {view === "finalists" && finalists.data && (
          <button type="button" onClick={() => {
            setSelectionState({ key: selectionKey, ids: [] });
            setOffset(0);
            setShowRejected(!showRejected);
          }}>
            {showRejected ? "Show finalists" : "Show rejected finalists"}
          </button>
        )}
        {view === "finalists" && (
          <label className={e.field}>
            Rank by
            <select
              value={finalistStageSort}
              onChange={(event) => {
                setSelectionState({ key: selectionKey, ids: [] });
                setOffset(0);
                setFinalistStageSort(event.target.value);
              }}
            >
              <option value="">Mean score</option>
              {finalistStages.map(([stageId, stageName]) => (
                <option key={stageId} value={stageId}>
                  {stageName}
                </option>
              ))}
            </select>
          </label>
        )}
        {view === "finalists" && cards?.length ? (
          <table className={`${e.table} ${s.mobileCards}`}>
            <thead>
              <tr>
                {ranking && <th scope="col">Display order</th>}
                <th scope="col">{showRejected ? "Rejected finalist" : "Finalist"}</th>
                <th scope="col">Mean score</th>
                {finalistStageSort && (
                  <th scope="col">Selected-stage score</th>
                )}
                {showRejected ? <th scope="col">Feedback</th> : <><th scope="col">Selection</th><th scope="col">Offer</th></>}
              </tr>
            </thead>
            <tbody>
              {cards?.map((row, index) => (
                <tr key={row.applicationId}>
                  {ranking && (
                    <td data-label="Display order">{offset + index + 1}</td>
                  )}
                  <td data-label="Finalist">
                    {identity(row)}
                    <details>
                      <summary>Score history and insights</summary>
                      {row.insightsAreSystemGenerated ? (
                        <p>
                          System-generated from this candidate’s scored
                          completed stages; use it to support human review.
                        </p>
                      ) : (
                        <p>
                          Insights are unavailable until scored completed stages
                          are available.
                        </p>
                      )}
                      {row.strengths?.length ? (
                        <>
                          <strong>Strengths</strong>
                          <ul>
                            {row.strengths.map((insight) => (
                              <li key={insight}>{insight}</li>
                            ))}
                          </ul>
                        </>
                      ) : null}
                      {row.areasForDevelopment?.length ? (
                        <>
                          <strong>Areas for development</strong>
                          <ul>
                            {row.areasForDevelopment.map((insight) => (
                              <li key={insight}>{insight}</li>
                            ))}
                          </ul>
                        </>
                      ) : null}
                      <strong>Completed stage scores</strong>
                      <ul>
                        {row.stages.map((stage) => (
                          <li key={stage.stageId}>
                            {stage.stageName}: {stage.score ?? stageStatus(stage.status)}
                            {stage.score === null || stage.score === undefined
                              ? ""
                              : " / 100"}
                            {stage.percentile === null || stage.percentile === undefined
                              ? ""
                              : ` · percentile ${stage.percentile}`}
                          </li>
                        ))}
                      </ul>
                    </details>
                  </td>
                  <td data-label="Mean score">
                    {row.meanScore === null || row.meanScore === undefined
                      ? "Pending"
                      : `${row.meanScore} / 100`}
                  </td>
                  {finalistStageSort && (
                    <td data-label="Selected-stage score">
                      {row.stages.find((stage) => stage.stageId === finalistStageSort)?.score ?? "—"}
                      {row.stages.some(
                        (stage) =>
                          stage.stageId === finalistStageSort &&
                          stage.score !== null &&
                          stage.score !== undefined,
                      )
                        ? " / 100"
                        : ""}
                    </td>
                  )}
                  {showRejected ? (
                    <td>{row.rejectionExecutionId && (
                      <Link href={`/employer/feedback/${resourceId(row.rejectionExecutionId)}?state=rejection`}>
                        Review rejection feedback
                      </Link>
                    )}</td>
                  ) : <>
                  <td data-label="Selection">
                    <label className={e.check}>
                      <input
                        type="checkbox"
                        aria-label={`Select ${identity(row)}`}
                        checked={selected.includes(row.applicationId)}
                        disabled={
                          !selected.includes(row.applicationId) &&
                          selected.length >= MAX_COMPARISON_SIZE
                        }
                        onChange={(event) =>
                          toggleFinalist(row.applicationId, event.target.checked)
                        }
                      />
                      Select
                    </label>
                  </td>
                  <td data-label="Offer">
                    <Link
                      href={`/employer/offers/new?application=${resourceId(row.applicationId)}`}
                    >
                      Create offer
                    </Link>
                  </td>
                  </>}
                </tr>
              ))}
            </tbody>
          </table>
        ) : null}
        {view === "comparison" && validComparison && comparisons.data?.length ? (
          <>
            <p className={s.comparisonHint}>
              On smaller screens, scroll sideways to view every selected
              candidate.
            </p>
            <table className={`${e.table} ${s.comparisonTable}`}>
              <thead>
                <tr>
                  <th scope="col">Stage / measure</th>
                  {cards?.map((row) => (
                    <th scope="col" key={row.applicationId}>
                      {identity(row)}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {stageNames.map((name) => (
                  <tr key={name}>
                    <th scope="row">{name}</th>
                    {cards?.map((row) => {
                      const stage = row.stages.find(
                        (item) => item.stageName === name,
                      );
                      return (
                        <td key={row.applicationId}>
                          {stage?.score === null || stage?.score === undefined
                            ? stage?.status
                              ? stageStatus(stage.status)
                              : "Not available"
                            : `${stage.score} / 100`}
                        </td>
                      );
                    })}
                  </tr>
                ))}
              </tbody>
            </table>
          </>
        ) : null}
        {view === "scorecard" && scorecard.data?.stages.length ? (
          <table className={`${e.table} ${s.mobileCards}`}>
            <thead>
              <tr>
                <th scope="col">Stage</th>
                <th scope="col">Outcome</th>
                <th scope="col">Score</th>
              </tr>
            </thead>
            <tbody>
              {scorecard.data?.stages.map((stage) => (
                <tr key={stage.stageId}>
                  <td data-label="Stage">{stage.stageName}</td>
                  <td data-label="Outcome">{stageStatus(stage.status)}</td>
                  <td data-label="Score">{stage.score ?? "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : null}
        {view === "dashboard" && dashboard.data?.stages.length ? (
          <>
            <section className={e.section}>
              <h2>Pipeline progress</h2>
              {!!dashboard.data.versions?.length && (
                <label className={e.field}>
                  Pipeline version
                  <select
                    value={dashboard.data.versionId}
                    onChange={(event) => {
                      setDashboardVersionId(event.target.value);
                      setDashboardStageId("");
                    }}
                  >
                    {dashboard.data.versions.map((version) => (
                      <option key={version.id} value={version.id}>
                        Version {version.number}{version.current ? " (current)" : ""}
                      </option>
                    ))}
                  </select>
                </label>
              )}
              <PipelineDashboardGraph postingId={id} dashboard={dashboard.data} />
            </section>
            <table className={`${e.table} ${s.mobileCards}`}>
              <thead>
                <tr>
                  <th scope="col">Stage</th>
                  <th scope="col">Active</th>
                  <th scope="col">Passed</th>
                  <th scope="col">Rejected</th>
                </tr>
              </thead>
              <tbody>
                {dashboard.data?.stages.map((stage) => (
                  <tr key={stage.id}>
                    <td data-label="Stage">
                      <Link
                        href={`/employer/pipelines/${resourceId(id)}/candidates?stage=${resourceId(stage.id)}${dashboard.data?.versionId ? `&versionId=${resourceId(dashboard.data.versionId)}` : ""}`}
                      >
                        {stage.name}
                      </Link>
                    </td>
                    <td data-label="Active">{stage.active}</td>
                    <td data-label="Passed">{stage.passed}</td>
                    <td data-label="Rejected">{stage.rejected}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          {selectedDashboardStage && (
            <section className={e.section}>
              <h2>Stage review</h2>
              <label className={e.field}>
                Selected stage
                <select
                  value={selectedDashboardStage.id}
                  onChange={(event) => setDashboardStageId(event.target.value)}
                >
                  {dashboard.data.stages.map((stage) => (
                    <option key={stage.id} value={stage.id}>
                      {stage.name}
                    </option>
                  ))}
                </select>
              </label>
              {selectedDashboardStage.rule === "manual" ? (
                <>
                  <p>
                    Pass or reject active candidates from this stage after
                    entering a decision reason.
                  </p>
                  {activeDashboardCandidates.length ? (
                    <ul>
                      {activeDashboardCandidates.map((candidate) => (
                        <li key={candidate.id}>
                          Candidate {candidate.candidate} ·{" "}
                          {stageStatus(candidate.status)} · Score{" "}
                          {candidate.score ?? "pending"}
                          <div className={e.actions}>
                            <button
                              type="button"
                              onClick={() => {
                                setDashboardDecisionTarget({
                                  id: candidate.id,
                                  candidate: candidate.candidate,
                                  decision: "pass",
                                  expectedStatus: candidate.status,
                                });
                                setDialog("dashboard-decision");
                              }}
                            >
                              Pass
                            </button>
                            <button
                              type="button"
                              onClick={() => {
                                setDashboardDecisionTarget({
                                  id: candidate.id,
                                  candidate: candidate.candidate,
                                  decision: "reject",
                                  expectedStatus: candidate.status,
                                });
                                setDialog("dashboard-decision");
                              }}
                            >
                              Reject
                            </button>
                          </div>
                        </li>
                      ))}
                    </ul>
                  ) : (
                    <p>
                      No active candidates are waiting for a manual decision in
                      this stage.
                    </p>
                  )}
                </>
              ) : (
                <p>
                  This stage advances by{" "}
                  {selectedDashboardStage.rule === "threshold"
                    ? "score threshold"
                    : "completion"}
                  ; manual pass and reject actions are unavailable.
                </p>
              )}
              {finalistTarget !== null && finalistTarget !== undefined && (
                <div className={e.panel}>
                  <h3>Finalist target planning</h3>
                  {suggestedCutoff === null ? (
                    <p>
                      The target is {finalistTarget}. There are{" "}
                      {scoredActiveCandidates.length} scored active candidates at
                      this stage, so no score cutoff is suggested from the
                      available results.
                    </p>
                  ) : (
                    <p>
                      A cutoff of {suggestedCutoff}/100 would allow{" "}
                      {suggestedPassCount} of {scoredActiveCandidates.length}{" "}
                      scored active candidates at this stage to pass. This is a
                      planning estimate. It treats everyone outside this scored
                      group as still active. Parallel stages and tied scores can
                      affect how close the result comes to the target.
                    </p>
                  )}
                </div>
              )}
            </section>
          )}
          {dashboardInsights.length > 0 && (
            <section className={e.section}>
              <h2>Candidate performance insights</h2>
              <p>
                System-generated from scores in completed stages. Each summary
                includes the scores it uses and supports human review.
              </p>
              {dashboardInsights.map((insight) => (
                <details key={insight.candidate}>
                  <summary>
                    Candidate {insight.candidate} · Mean {insight.mean.toFixed(1)}/100
                  </summary>
                  {insight.strengths.length > 0 && (
                    <>
                      <h3>Strengths</h3>
                      <ul>
                        {insight.strengths.map((stage) => (
                          <li key={stage.stageId}>
                            {stage.stageName}: {stage.score}/100 (at or above
                            this candidate’s mean
                            {stage.percentile === null
                              ? ""
                              : `; percentile ${stage.percentile}`}
                            )
                          </li>
                        ))}
                      </ul>
                    </>
                  )}
                  {insight.areasForDevelopment.length > 0 && (
                    <>
                      <h3>Areas for development</h3>
                      <ul>
                        {insight.areasForDevelopment.map((stage) => (
                          <li key={stage.stageId}>
                            {stage.stageName}: {stage.score}/100 (below this
                            candidate’s mean
                            {stage.percentile === null
                              ? ""
                              : `; percentile ${stage.percentile}`}
                            )
                          </li>
                        ))}
                      </ul>
                    </>
                  )}
                  <h3>Completed stage scores</h3>
                  <ul>
                    {insight.stages.map((stage) => (
                      <li key={stage.stageId}>
                        {stage.stageName}: {stage.score}/100
                        {stage.percentile === null
                          ? ""
                          : ` · percentile ${stage.percentile}`}
                      </li>
                    ))}
                  </ul>
                </details>
              ))}
            </section>
          )}
          {dashboard.data.currentVersion !== false &&
            selectedDashboardStage?.rule === "threshold" &&
            selectedDashboardStage.threshold !== null && (
              <ThresholdReview
                key={`${selectedDashboardStage.id}-${selectedDashboardStage.threshold}`}
                stageId={selectedDashboardStage.id}
                current={selectedDashboardStage.threshold}
                suggested={suggestedCutoff}
                onSaved={dashboard.reload}
              />
            )}
          </>
        ) : null}
      </div>
      {view === "applications" &&
        !loading &&
        !error &&
        list.data &&
        !list.data.data.length && (
          <EmptyState
            title="No applications yet"
            description="Applications for this posting will appear here when candidates apply."
          />
        )}
      {view === "finalists" &&
        !loading &&
        !error &&
        finalists.data &&
        !finalists.data.data.length && (
          <EmptyState
            title="No finalists yet"
            description="Candidates appear here after passing every path in the hiring pipeline."
          />
        )}
      {view === "comparison" && !validComparison && (
        <EmptyState
          title="Choose finalists to compare"
          description="Select between two and four finalists to compare their completed stage results."
        >
          <Link href={`/employer/jobs/${resourceId(id)}/finalists`}>
            Open finalist shortlist
          </Link>
        </EmptyState>
      )}
      {view === "comparison" &&
        validComparison &&
        !loading &&
        !error &&
        comparisons.data &&
        !comparisons.data.length && (
          <EmptyState
            title="No comparison data available"
            description="These finalists do not have completed stage results to compare yet."
          />
        )}
      {view === "comparison" &&
        validComparison &&
        !loading &&
        !error &&
        comparisons.data?.length &&
        !stageNames.length && (
          <EmptyState
            title="No stage results yet"
            description="Completed stage results will appear here as candidates move through the pipeline."
          />
        )}
      {view === "scorecard" &&
        !loading &&
        !error &&
        scorecard.data &&
        !scorecard.data.stages.length && (
          <EmptyState
            title="No stage results yet"
            description="This application has no completed pipeline stages to review."
          />
        )}
      {view === "dashboard" &&
        !loading &&
        !error &&
        dashboard.data &&
        !dashboard.data.stages.length && (
          <EmptyState
            title="No pipeline stages yet"
            description="Publish a pipeline to review candidate progress by stage."
          />
        )}
      {view === "scorecard" && scorecard.data && (
        <section className={e.section}>
          <h2>Application record</h2>
          <p>
            {scorecard.data.identity?.name
              ? "Candidate identity is available to this hiring team."
              : "Candidate identity stays hidden until the configured reveal point."}
          </p>
          {scorecard.data?.insightsAreSystemGenerated && (
            <p>These insights are system generated and support human review.</p>
          )}
          {scorecard.data.strengths?.length ? (
            <>
              <h3>Strengths</h3>
              <ul>
                {scorecard.data.strengths.map((text) => (
                  <li key={text}>{text}</li>
                ))}
              </ul>
            </>
          ) : null}
          {scorecard.data.areasForDevelopment?.length ? (
            <>
              <h3>Areas for development</h3>
              <ul>
                {scorecard.data.areasForDevelopment.map((text) => (
                  <li key={text}>{text}</li>
                ))}
              </ul>
            </>
          ) : null}
        </section>
      )}
      {view === "dashboard" && dashboard.data && (
        <>
          <h2>Offers</h2>
          <Stats
            items={[
              {
                label: "Active candidates",
                value: dashboard.data?.active ?? "—",
              },
              {
                label: "Active / finalist target",
                value:
                  finalistTarget === null || finalistTarget === undefined
                    ? "Target not configured"
                    : `${dashboard.data.active} / ${finalistTarget}`,
              },
              {
                label: "Pending offers",
                value: "Unavailable",
              },
              {
                label: "Accepted offers",
                value: "Unavailable",
              },
            ]}
          />
        </>
      )}
      {page && page.total > page.limit && (
        <nav className={`${e.actions} ${s.pagination}`} aria-label="Result pages">
          <span>
            Page {Math.floor(page.offset / page.limit) + 1} of{" "}
            {Math.ceil(page.total / page.limit)}
          </span>
          <button
            disabled={page.offset === 0}
            onClick={() => changePage(Math.max(0, offset - page.limit))}
          >
            Previous page
          </button>
          <button
            disabled={offset + page.limit >= page.total}
            onClick={() => changePage(offset + page.limit)}
          >
            Next page
          </button>
        </nav>
      )}
      {view === "finalists" && !showRejected && finalists.data?.data.length ? (
        <>
          <p className={s.selectionStatus} role="status">
            {selected.length === 0
              ? "Select 2–4 finalists to compare."
              : selected.length === 1
                ? "1 finalist selected. Select one more to compare."
                : selected.length === MAX_COMPARISON_SIZE
                  ? `${MAX_COMPARISON_SIZE} finalists selected. Remove one to select another.`
                  : `${selected.length} finalists selected. You can select up to ${MAX_COMPARISON_SIZE}.`}
          </p>
        </>
      ) : null}
      {view === "finalists" && ranking && (
        <p className={s.actionNote} role="note">
          This ranking follows the selected score history. It supports human
          review and does not change candidate decisions.
        </p>
      )}
      <div className={e.actions}>
        <Link href="/employer/jobs">Back to postings</Link>
        {view === "applications" && (
          <Link href={`/employer/jobs/${resourceId(id)}/finalists`}>
            View finalists
          </Link>
        )}
        {view === "finalists" && (
          <>
            <Link href={`/employer/jobs/${resourceId(id)}/applications`}>
              View applications
            </Link>
            <Link
              href={`/employer/jobs/${resourceId(id)}/finalists${ranking ? "" : "?state=ranking"}`}
            >
              {ranking ? "Back to shortlist" : "View score ranking"}
            </Link>
            {selected.length >= 2 && (
              <Link
                href={`/employer/jobs/${resourceId(id)}/comparison?${comparisonRouteQuery}`}
              >
                Compare {selected.length} finalists
              </Link>
            )}
          </>
        )}
        {view === "comparison" && validComparison && (
          <Link
            href={`/employer/jobs/${resourceId(id)}/finalists?${shortlistRouteQuery}`}
          >
            Back to finalist shortlist
          </Link>
        )}
        {view === "dashboard" && (
          <>
            <Link href={`/employer/jobs/${resourceId(id)}/applications`}>
              View applications
            </Link>
            <Link href={`/employer/jobs/${resourceId(id)}/finalists`}>
              View finalists
            </Link>
          </>
        )}
        {view === "finalists" && !showRejected && (
          <button
            disabled={!selected.length}
            onClick={() => setDialog(selected.length === 1 ? "reject" : "bulk-reject")}
          >
            Review rejection
          </button>
        )}
      </div>
      <WorkspaceFooter />
      {dialog && (
        <ConfirmDialog
          title={
            dialog === "dashboard-decision"
              ? `${dashboardDecisionTarget?.decision === "pass" ? "Pass" : "Reject"} this candidate?`
              : dialog === "bulk-reject"
                ? "Reject selected finalists?"
                : "Reject this finalist?"
          }
          description={
            dialog === "dashboard-decision"
              ? `${dashboardDecisionTarget?.decision === "pass" ? "Passing" : "Rejecting"} Candidate ${dashboardDecisionTarget?.candidate} records a manual stage decision.`
              : `Rejection closes ${selected.length} selected application(s): ${cards?.filter((row) => selected.includes(row.applicationId)).map(identity).join(", ")}.`
          }
          confirmLabel={
            dialog === "dashboard-decision"
              ? dashboardDecisionTarget?.decision === "pass" ? "Pass candidate" : "Reject candidate"
              : "Reject finalist"
          }
          intent={
            dialog === "dashboard-decision" && dashboardDecisionTarget?.decision === "pass"
              ? "success"
              : "danger"
          }
          reason
          onConfirm={async (reason) => {
            if (dialog === "dashboard-decision" && dashboardDecisionTarget) {
              await apiRequest(
                `/v1/stage-executions/${resourceId(dashboardDecisionTarget.id)}/decisions`,
                {
                  method: "POST",
                  body: {
                    decision: dashboardDecisionTarget.decision,
                    decisionType: "manual",
                    reason,
                    expectedStatus: dashboardDecisionTarget.expectedStatus,
                  },
                },
              );
              setDialog(null);
              setDashboardDecisionTarget(null);
              dashboard.reload();
              return;
            }
            if (selected.length === 1) {
              await apiRequest(
                `/v1/applications/${resourceId(selected[0])}/rejection`,
                { method: "POST", body: { reason } },
              );
            } else {
              await apiRequest(
                `/v1/jobs/${resourceId(id)}/finalist-rejections`,
                { method: "POST", body: { applicationIds: selected, reason } },
              );
            }
            setSelectionState({ key: selectionKey, ids: [] });
            setOffset(0);
            setShowRejected(true);
          }}
          onClose={() => {
            setDialog(null);
            setDashboardDecisionTarget(null);
          }}
        />
      )}
    </>
  );
}

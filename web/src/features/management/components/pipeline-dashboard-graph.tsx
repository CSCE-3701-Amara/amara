import { resourceId } from "@/shared/lib/api-client";
import type { RuntimePipelineDashboard } from "@/features/invw/types/runtime.types";

const nodeWidth = 216;
const nodeHeight = 132;
const columnGap = 272;
const rowGap = 176;

export function PipelineDashboardGraph({
  postingId,
  dashboard,
}: {
  postingId: string;
  dashboard: RuntimePipelineDashboard;
}) {
  const orders = [
    ...new Set(dashboard.stages.map((stage) => stage.stage_order)),
  ].sort((a, b) => a - b);
  const orderIndex = new Map(
    orders.map((order, index) => [order, index] as const),
  );
  const stagesByOrder = new Map<number, typeof dashboard.stages>();
  for (const stage of dashboard.stages) {
    stagesByOrder.set(stage.stage_order, [
      ...(stagesByOrder.get(stage.stage_order) ?? []),
      stage,
    ]);
  }
  const positions = new Map<string, { x: number; y: number }>();
  for (const order of orders) {
    const stages = stagesByOrder.get(order) ?? [];
    stages.forEach((stage, index) => {
      positions.set(stage.id, {
        x: 24 + (orderIndex.get(order) ?? 0) * columnGap,
        y: 24 + index * rowGap,
      });
    });
  }
  const width = Math.max(1, orders.length) * columnGap + 16;
  const maxRows = Math.max(
    1,
    ...[...stagesByOrder.values()].map((group) => group.length),
  );
  const height = maxRows * rowGap + 8;

  return (
    <div style={{ overflowX: "auto", maxWidth: "100%" }}>
      <svg
        aria-label="Published pipeline stages and candidate counts"
        role="group"
        viewBox={`0 0 ${width} ${height}`}
        style={{ display: "block", minWidth: width, maxWidth: "none" }}
      >
        <title>Published pipeline stages and candidate counts</title>
        <defs>
          <marker
            id="pipeline-dashboard-arrow"
            viewBox="0 0 10 10"
            refX="8"
            refY="5"
            markerWidth="7"
            markerHeight="7"
            orient="auto-start-reverse"
          >
            <path d="M 0 0 L 10 5 L 0 10 z" fill="#78849a" />
          </marker>
        </defs>
        <g aria-hidden="true" fill="none" stroke="#78849a" strokeWidth="2">
          {dashboard.links.map((link) => {
            const from = positions.get(link.from);
            const to = positions.get(link.to);
            if (!from || !to) return null;
            const startX = from.x + nodeWidth;
            const startY = from.y + nodeHeight / 2;
            const endX = to.x;
            const endY = to.y + nodeHeight / 2;
            const bend = Math.max(36, (endX - startX) / 2);
            return (
              <path
                key={`${link.from}-${link.to}`}
                d={`M ${startX} ${startY} C ${startX + bend} ${startY}, ${endX - bend} ${endY}, ${endX} ${endY}`}
                markerEnd="url(#pipeline-dashboard-arrow)"
              />
            );
          })}
        </g>
        {dashboard.stages.map((stage) => {
          const position = positions.get(stage.id);
          if (!position) return null;
          return (
            <a
              key={stage.id}
              href={`/employer/pipelines/${resourceId(postingId)}/candidates?${new URLSearchParams({
                stage: stage.id,
                ...(dashboard.versionId ? { versionId: dashboard.versionId } : {}),
              })}`}
              aria-label={`${stage.name}: ${stage.active} active, ${stage.passed} passed, ${stage.rejected} rejected. Review stage candidates.`}
            >
              <rect
                x={position.x}
                y={position.y}
                width={nodeWidth}
                height={nodeHeight}
                rx="12"
                fill="#ffffff"
                stroke="#cbd5e1"
                strokeWidth="1.5"
              />
              <text
                x={position.x + 16}
                y={position.y + 28}
                fill="#182230"
                fontSize="15"
                fontWeight="700"
              >
                {stage.name.length > 24
                  ? `${stage.name.slice(0, 21)}…`
                  : stage.name}
              </text>
              <text
                x={position.x + 16}
                y={position.y + 58}
                fill="#39465a"
                fontSize="13"
              >
                Active {stage.active} · Passed {stage.passed}
              </text>
              <text
                x={position.x + 16}
                y={position.y + 82}
                fill="#39465a"
                fontSize="13"
              >
                Rejected {stage.rejected}
              </text>
              <text
                x={position.x + 16}
                y={position.y + 111}
                fill="#176b68"
                fontSize="12"
                fontWeight="700"
                textDecoration="underline"
              >
                Review stage candidates
              </text>
            </a>
          );
        })}
      </svg>
    </div>
  );
}

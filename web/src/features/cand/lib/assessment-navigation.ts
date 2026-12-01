export function assessmentNavigation(status: string) {
  if (status === "in_progress")
    return { state: "availability", label: "Continue assessment" } as const;
  if (status === "available")
    return { state: "availability", label: "Open assessment" } as const;
  if (["submitted", "pending_grading", "scored"].includes(status))
    return { state: "result", label: "View result" } as const;
  if (status === "missed")
    return { state: "availability", label: "Review status" } as const;
  return { state: "availability", label: "View assessment status" } as const;
}

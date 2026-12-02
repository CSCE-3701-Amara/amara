export const employmentOptions = [
  { code: "full-time", label: "Full-time" },
  { code: "part-time", label: "Part-time" },
] as const;

export function employmentChoice(value?: string | null) {
  if (value === "full-time" || value === "on-site full-time" || value === "remote full-time") return "full-time";
  if (value === "part-time" || value === "on-site part-time" || value === "remote part-time") return "part-time";
  return "";
}

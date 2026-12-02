import type { Amara, PipelineStage } from "../types/invw.types";

type InterviewSettings = NonNullable<PipelineStage["interview"]>;

type InterviewCompetency = Amara & {
  group: "Core competencies" | "Technical competencies" | "Behavioral competencies";
};

export const interviewCompetencies: InterviewCompetency[] = [
  {
    name: "Communication",
    group: "Core competencies",
    crest: "speech",
    domain: "Communication",
    description: "Explains ideas and decisions clearly, checks understanding, and adapts to the audience.",
  },
  {
    name: "Problem solving",
    group: "Core competencies",
    crest: "spark",
    domain: "Reasoning",
    description: "Clarifies the problem, breaks it into manageable steps, and compares practical solutions.",
  },
  {
    name: "Critical thinking",
    group: "Core competencies",
    crest: "spark",
    domain: "Reasoning",
    description: "Tests assumptions, evaluates evidence, and explains trade-offs before reaching a conclusion.",
  },
  {
    name: "Technical knowledge",
    group: "Technical competencies",
    crest: "code",
    domain: "Engineering",
    description: "Applies relevant technical concepts accurately and explains when and why to use them.",
  },
  {
    name: "Coding",
    group: "Technical competencies",
    crest: "code",
    domain: "Engineering",
    description: "Produces correct, readable code and explains its complexity, edge cases, and implementation choices.",
  },
  {
    name: "System design",
    group: "Technical competencies",
    crest: "code",
    domain: "Engineering",
    description: "Translates requirements into a coherent design and discusses scalability, reliability, and architectural trade-offs.",
  },
  {
    name: "Debugging",
    group: "Technical competencies",
    crest: "code",
    domain: "Engineering",
    description: "Reproduces a failure, forms testable hypotheses, isolates the cause, and verifies the fix.",
  },
  {
    name: "Testing and quality",
    group: "Technical competencies",
    crest: "code",
    domain: "Engineering",
    description: "Chooses meaningful tests, covers failure paths and edge cases, and explains how to validate correctness.",
  },
  {
    name: "Security awareness",
    group: "Technical competencies",
    crest: "code",
    domain: "Engineering",
    description: "Identifies relevant threats and explains practical controls for protecting data and access.",
  },
  {
    name: "Collaboration",
    group: "Behavioral competencies",
    crest: "speech",
    domain: "Teamwork",
    description: "Works constructively with others, incorporates feedback, and resolves disagreements respectfully.",
  },
  {
    name: "Ownership",
    group: "Behavioral competencies",
    crest: "spark",
    domain: "Execution",
    description: "Takes responsibility for decisions and outcomes, follows through, and explains lessons learned.",
  },
  {
    name: "Adaptability",
    group: "Behavioral competencies",
    crest: "spark",
    domain: "Learning",
    description: "Adjusts to changing requirements, learns unfamiliar concepts, and uses feedback to improve.",
  },
  {
    name: "Leadership",
    group: "Behavioral competencies",
    crest: "speech",
    domain: "Leadership",
    description: "Sets clear priorities, supports others, and explains decisions and their impact on the team.",
  },
];

export function selectInterviewCompetency(
  interview: InterviewSettings,
  criterionIndex: number,
  name: string,
): InterviewSettings {
  const existing = interview.amarat.find((item) => item.name === name);
  const preset = interviewCompetencies.find((item) => item.name === name);
  if ((!existing && !preset) || !interview.rubric[criterionIndex]) return interview;
  const previous = interview.rubric[criterionIndex];
  const previousPreset = interviewCompetencies.find((item) => item.name === previous.amara);
  // Keep authored criteria while providing useful guidance for an untouched row.
  const useSuggestedDescription = !previous.description.trim()
    || previous.description === previousPreset?.description
    || previous.description === "Explain reasoning"
    || /^Criterion \d+$/.test(previous.description);
  const rubric = interview.rubric.map((item, index) => index === criterionIndex
    ? { ...item, amara: name, description: useSuggestedDescription && preset ? preset.description : item.description }
    : item);
  const mappings = [...interview.amarat];
  if (!existing && preset) {
    mappings.push({ name: preset.name, crest: preset.crest, domain: preset.domain, description: preset.description });
  }
  const used = new Set(rubric.map((item) => item.amara));
  return { ...interview, rubric, amarat: mappings.filter((item) => used.has(item.name)) };
}

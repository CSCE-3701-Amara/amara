export interface Amara {
  name: string;
  crest: string;
  domain: string;
  description: string;
  version?: number;
  levels?: {
    label: string;
    minimumScore: number;
    maximumScore: number;
    description?: string;
  }[];
}
export interface Criterion {
  description: string;
  amara: string;
}
export interface Question {
  prompt: string;
  format: "code" | "multiple_choice" | "short_text" | "long_text" | "video";
  options?: string[];
  amara?: string;
  competency?: string;
  reviewer_guidance?: string;
  evaluation_criteria?: string[];
  difficulty?: string;
  minimum_cases_passed?: number;
  correct_options?: number[];
  points?: number;
  max_response_length?: number;
  sample_input?: string;
  sample_output?: string;
  test_cases?: { input: string; expected_output: string; weight: number }[];
}
export interface ProblemReference {
  module_id: string;
  position: number;
}
export interface ModuleDefinition {
  name: string;
  description?: string;
  type:
    | "coding"
    | "programming_language"
    | "behavioral"
    | "recorded_video"
    | "english"
    | "aptitude";
  behavioral?: boolean;
  minimum_tests_passed?: number;
  active_minutes?: number;
  completion_window_days?: number;
  threshold?: number;
  questions?: Question[];
  amarat?: Amara[];
  rubric?: Criterion[];
  library?: {
    problems?: ProblemReference[];
    difficulty_mix?: Record<string, number>;
    amara: string;
  };
  question_versions?: { id: string; revision: number }[];
}
export interface AssessmentModule extends ModuleDefinition {
  id: string;
  company_id: string;
  copied_from_module_id?: string;
  published: boolean;
  shared?: boolean;
}
export interface LibraryProblem extends ProblemReference {
  difficulty: string;
  prompt: string;
}
export interface BankQuestion {
  id: string;
  company_id: string;
  title: string;
  type: ModuleDefinition["type"];
  tags: string[];
  revision: number;
  published: boolean;
  current: boolean;
  question: Question;
  shared?: boolean;
}
export interface PipelineDraft {
  id: string;
  postingId: string;
  versionId: string;
  versionNumber: number;
  published: boolean;
}
export interface PipelineStage {
  advancementRule?: "manual" | "completion" | "threshold";
  scoreThreshold?: number;
  belowThresholdAction?: "hold" | "reject";
  feedbackMode?: "human" | "ai" | "ai_with_approval";
  id?: string;
  name: string;
  type: "assessment" | "live_interview";
  scheduledStartAt: string;
  scheduledEndAt: string;
  moduleIds?: string[];
  graderIds?: string[];
  interview?: {
    behavioral?: boolean;
    hiringManagerAssigned?: boolean;
    durationMinutes: number;
    interviewerIds: string[];
    threshold: number | null;
    rubric: Criterion[];
    amarat: Amara[];
  };
}
export type ModuleSummary = Pick<
  AssessmentModule,
  "id" | "name" | "description" | "type" | "published"
> & { amaratTitles?: string[]; shared?: boolean };

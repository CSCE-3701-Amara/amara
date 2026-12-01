export type EmploymentType = string;
export type WorkMode = "onsite" | "hybrid" | "remote";
export type TaxonomyKind = "job-grades" | "job-types";
export interface TaxonomyValue {
  id: string;
  code: string;
  label: string;
  retiredAt?: string;
}
export interface TaxonomyList {
  values: TaxonomyValue[];
}
export interface PostingInput {
  title: string;
  description?: string | null;
  language?: string | null;
  currency?: string | null;
  seniority_level: string;
  employment_type: EmploymentType;
  work_mode?: WorkMode | "" | null;
  location?: string | null;
  tags?: string[];
  salary_min?: number | null;
  salary_max?: number | null;
  salary_visible?: boolean | null;
  open_positions?: number | null;
  application_opening?: string | null;
  application_deadline?: string | null;
  max_applications?: number | null;
  minimum_years_of_experience?: number | null;
  finalist_target?: number | null;
  requirements: {
    id?: string;
    text: string;
    requirement_type: "must_have" | "nice_to_have";
  }[];
  amarat: { id?: string; title: string; description?: string | null }[];
}
export interface Posting extends PostingInput {
  id: string;
  company_id: string;
  status: "draft" | "published" | "archived";
  created_at: string;
  updated_at: string;
}
export interface PostingList {
  items: Posting[] | null;
}
export interface CompanyPostingPage {
  items: {
    id: string;
    title: string;
    status: string;
    published_at: string | null;
  }[];
  next_cursor?: string;
}
export interface ApplicationSubmission {
  id: string;
  reference_number: number;
  posting_id: string;
  status: "admitted" | "screened_out";
  submitted_at: string;
  screened_out: boolean;
  failed_amarat: string[] | null;
  failed_screening_criteria?: string[] | null;
}

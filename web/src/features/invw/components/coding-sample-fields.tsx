import e from "@/shared/ui/editor.module.css";
import type { Question } from "../types/invw.types";

export function CodingSampleFields({
  question,
  update,
  readOnly = false,
}: {
  question: Question;
  update: (patch: Partial<Question>) => void;
  readOnly?: boolean;
}) {
  return (
    <fieldset className={e.grid}>
      <legend>Candidate-visible example</legend>
      <label className={e.field}>
        Sample input
        <textarea
          readOnly={readOnly}
          value={question.sample_input ?? ""}
          onChange={(event) => update({ sample_input: event.target.value, sample_output: question.sample_output ?? "" })}
        />
      </label>
      <label className={e.field}>
        Sample output
        <textarea
          readOnly={readOnly}
          value={question.sample_output ?? ""}
          onChange={(event) => update({ sample_input: question.sample_input ?? "", sample_output: event.target.value })}
        />
      </label>
    </fieldset>
  );
}

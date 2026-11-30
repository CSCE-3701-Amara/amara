package pdf

import (
	"bytes"
	"fmt"
	"time"

	"codeberg.org/go-pdf/fpdf"
	"github.com/CSCE-3701-Amara/amara/internal/ana/domain"
)

func RenderEvaluationReport(report domain.EvaluationReport) ([]byte, error) {
	doc := fpdf.New("P", "mm", "A4", "")
	doc.SetTitle("Candidate evaluation report", false)
	doc.SetAuthor("Amara", false)
	doc.SetMargins(20, 18, 20)
	doc.SetAutoPageBreak(true, 20)
	doc.SetFooterFunc(func() {
		doc.SetY(-15)
		doc.SetFont("Helvetica", "", 9)
		doc.SetTextColor(85, 90, 105)
		doc.CellFormat(0, 7, fmt.Sprintf("Amara | Private hiring report | Page %d", doc.PageNo()), "", 0, "C", false, 0, "")
	})
	doc.AddPage()
	doc.SetTextColor(28, 38, 59)
	doc.SetFont("Helvetica", "B", 24)
	doc.CellFormat(0, 13, "Candidate evaluation report", "", 1, "L", false, 0, "")
	doc.SetFont("Helvetica", "", 11)
	subject := "Anonymous candidate"
	if report.IdentityRevealed {
		subject = "Candidate ID"
	}
	doc.CellFormat(0, 6, subject+"  "+report.CandidateReference, "", 1, "L", false, 0, "")
	doc.CellFormat(0, 6, "Application  "+report.ApplicationID, "", 1, "L", false, 0, "")
	doc.Ln(5)
	reportLine(doc, "Behavioral score", "Unavailable")
	for i, attempt := range report.Attempts {
		doc.Ln(8)
		doc.SetFont("Helvetica", "B", 15)
		doc.CellFormat(0, 8, fmt.Sprintf("Coding assessment %d", i+1), "", 1, "L", false, 0, "")
		doc.SetFont("Helvetica", "", 10)
		doc.CellFormat(0, 6, "Attempt "+attempt.ID+" | "+attempt.SubmittedAt.UTC().Format(time.DateTime)+" UTC", "", 1, "L", false, 0, "")
		reportLine(doc, "Technical pass rate", fmt.Sprintf("%d%% (%d of %d cases passed)", attempt.PassRateScore, attempt.PassedCases, attempt.TotalCases))
		reportLine(doc, "Slowest measured case", measurement(attempt.SlowestRuntimeMs, "ms"))
		reportLine(doc, "Peak measured memory", measurement(attempt.PeakMemoryBytes, "bytes"))
		reportLine(doc, "Integrity risk score", measurement(attempt.IntegrityScore, "/ 100"))
		var timeouts, crashes int
		for j, question := range attempt.Questions {
			reportLine(doc, fmt.Sprintf("Question %d complexity", j+1), question.ComplexityEstimate)
			for _, run := range question.Cases {
				if run.TimedOut {
					timeouts++
				}
				if run.RuntimeErrorStatus != 0 {
					crashes++
				}
			}
		}
		if timeouts > 0 || crashes > 0 {
			reportLine(doc, "Sandbox failures", fmt.Sprintf("%d timeouts, %d runtime errors", timeouts, crashes))
		}
	}
	var data bytes.Buffer
	if err := doc.Output(&data); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

func reportLine(doc *fpdf.Fpdf, label, value string) {
	doc.SetFont("Helvetica", "B", 10)
	doc.CellFormat(60, 7, label, "", 0, "L", false, 0, "")
	doc.SetFont("Helvetica", "", 10)
	doc.CellFormat(0, 7, value, "", 1, "L", false, 0, "")
}

func measurement[T ~int | ~int64](value *T, unit string) string {
	if value == nil {
		return "Unavailable"
	}
	return fmt.Sprintf("%d %s", *value, unit)
}

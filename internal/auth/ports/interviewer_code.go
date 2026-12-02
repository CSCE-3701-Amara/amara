package ports

import "context"

// InterviewerCodeRepository stores only a digest of the company's sign-up code.
type InterviewerCodeRepository interface {
	SetCompanyInterviewerCode(context.Context, string, []byte) error
}

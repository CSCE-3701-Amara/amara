package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"fmt"

	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
)

type InterviewerCodeService struct {
	repository ports.InterviewerCodeRepository
}

func NewInterviewerCodeService(repository ports.InterviewerCodeRepository) *InterviewerCodeService {
	return &InterviewerCodeService{repository: repository}
}

func (s *InterviewerCodeService) Generate(ctx context.Context, companyID string) (string, error) {
	var random [20]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", fmt.Errorf("generate interviewer invitation code: %w", err)
	}
	code := "AMARA-" + base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(random[:])
	digest := sha256.Sum256([]byte(code))
	if err := s.repository.SetCompanyInterviewerCode(ctx, companyID, digest[:]); err != nil {
		return "", fmt.Errorf("save interviewer invitation code: %w", err)
	}
	return code, nil
}

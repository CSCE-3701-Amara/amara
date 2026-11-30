package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
)

const interviewerMFAEnrollmentLifetime = 10 * time.Minute

func (s *MFAService) ConfigureInterviewerEnrollment(repository ports.InterviewerMFAEnrollmentRepository) {
	s.interviewerEnrollment = repository
}

func (s *LoginService) BeginInterviewerMFAEnrollment(ctx context.Context, input domain.Login) (domain.InterviewerMFAEnrollment, error) {
	credentials, err := s.verifyCredentials(ctx, input)
	if err != nil {
		return domain.InterviewerMFAEnrollment{}, err
	}
	if credentials.AccountType != domain.AccountTypeInterviewer {
		return domain.InterviewerMFAEnrollment{}, domain.ErrAccountForbidden
	}
	return s.mfa.beginInterviewerEnrollment(ctx, credentials, input.MFACode)
}

func (s *MFAService) beginInterviewerEnrollment(ctx context.Context, credentials ports.Credentials, emailCode string) (domain.InterviewerMFAEnrollment, error) {
	var result domain.InterviewerMFAEnrollment
	if s.interviewerEnrollment == nil {
		return result, errors.New("interviewer MFA enrollment is unavailable")
	}
	existing, err := s.repository.GetMFASecret(ctx, credentials.ID, credentials.AccountType)
	if err == nil && existing.Enabled {
		return result, domain.ErrMFAAlreadyEnabled
	}
	if err != nil && !errors.Is(err, ports.ErrMFANotConfigured) {
		return result, fmt.Errorf("load interviewer MFA: %w", err)
	}
	if err := s.verifyEmailChallenge(ctx, credentials.ID, credentials.AccountType, credentials.Email, emailCode); err != nil {
		return result, err
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return result, fmt.Errorf("generate MFA enrollment token: %w", err)
	}
	record, enrollment, err := s.newEnrollment(credentials.ID, credentials.AccountType, credentials.Email)
	if err != nil {
		return result, err
	}
	proof := ports.InterviewerMFAEnrollmentProof{
		TokenDigest: sha256.Sum256(random), PasswordDigest: sha256.Sum256(credentials.PasswordHash),
	}
	if err := s.interviewerEnrollment.SaveInterviewerMFAEnrollment(ctx, record, proof, record.CreatedAt.Add(interviewerMFAEnrollmentLifetime)); err != nil {
		return result, err
	}
	return domain.InterviewerMFAEnrollment{ProvisioningURI: enrollment.ProvisioningURI, EnrollmentToken: hex.EncodeToString(random)}, nil
}

func (s *MFAService) ConfirmInterviewerMFAEnrollment(ctx context.Context, token, code string) error {
	decoded, err := hex.DecodeString(token)
	if err != nil || len(decoded) != 32 || !emailLoginCode.MatchString(code) {
		return domain.ErrInvalidMFAEnrollmentProof
	}
	if s.interviewerEnrollment == nil {
		return errors.New("interviewer MFA enrollment is unavailable")
	}
	digest := sha256.Sum256(decoded)
	accountID, encrypted, err := s.interviewerEnrollment.ClaimInterviewerMFAEnrollmentAttempt(ctx, digest)
	if err != nil {
		return err
	}
	secret, err := s.decrypt(encrypted)
	if err != nil {
		return fmt.Errorf("decrypt interviewer MFA secret: %w", err)
	}
	if !verifyTOTP(secret, code, s.now()) {
		return domain.ErrInvalidMFACode
	}
	return s.interviewerEnrollment.ConfirmInterviewerMFAEnrollment(ctx, accountID, digest)
}

package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/job/domain"
	"github.com/CSCE-3701-Amara/amara/internal/job/ports"
)

type postingCreateRepositoryStub struct {
	ports.PostingManagementRepository
	calls int
}

func (s *postingCreateRepositoryStub) Create(_ context.Context, _ string, posting domain.Posting) (domain.Posting, error) {
	s.calls++
	return posting, nil
}

type postingPublishRepositoryStub struct {
	ports.PostingManagementRepository
	posting           domain.Posting
	getCalls          int
	companyCheckCalls int
	publishCalls      int
}

func (s *postingPublishRepositoryStub) Get(_ context.Context, _ string, _ string) (domain.Posting, error) {
	s.getCalls++
	return s.posting, nil
}

func (s *postingPublishRepositoryStub) CompanyCanPublish(_ context.Context, _ string) (bool, error) {
	s.companyCheckCalls++
	return true, nil
}

func (s *postingPublishRepositoryStub) Publish(_ context.Context, _ string, _ string) (domain.Posting, error) {
	s.publishCalls++
	return s.posting, nil
}

func TestPostingManagementCreateRequiresApplicationOpening(t *testing.T) {
	workMode := "remote"
	positions := int32(1)
	repository := &postingCreateRepositoryStub{}
	service := NewPostingManagement(repository)
	posting := domain.Posting{
		Title:          "Engineer",
		SeniorityLevel: "junior",
		EmploymentType: "full-time",
		WorkMode:       &workMode,
		OpenPositions:  &positions,
	}

	if _, err := service.Create(context.Background(), "company", posting); !errors.Is(err, domain.ErrInvalidPosting) {
		t.Fatalf("Create() error = %v, want invalid posting", err)
	}
	if repository.calls != 0 {
		t.Fatalf("repository calls = %d, want 0", repository.calls)
	}

	opening := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	posting.ApplicationOpening = &opening
	if _, err := service.Create(context.Background(), "company", posting); err != nil {
		t.Fatalf("Create() with application opening error = %v", err)
	}
	if repository.calls != 1 {
		t.Fatalf("repository calls = %d, want 1", repository.calls)
	}
}

func TestPostingManagementPublishRequiresApplicationOpening(t *testing.T) {
	workMode := "remote"
	positions := int32(1)
	repository := &postingPublishRepositoryStub{
		posting: domain.Posting{
			Title:          "Engineer",
			SeniorityLevel: "junior",
			EmploymentType: "full-time",
			WorkMode:       &workMode,
			OpenPositions:  &positions,
		},
	}
	service := NewPostingManagement(repository)

	if _, err := service.Publish(context.Background(), "company", "posting"); !errors.Is(err, domain.ErrInvalidPosting) {
		t.Fatalf("Publish() error = %v, want invalid posting", err)
	}
	if repository.companyCheckCalls != 0 {
		t.Fatalf("company publishing eligibility calls = %d, want 0", repository.companyCheckCalls)
	}
	if repository.publishCalls != 0 {
		t.Fatalf("repository publish calls = %d, want 0", repository.publishCalls)
	}

	opening := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	repository.posting.ApplicationOpening = &opening
	if _, err := service.Publish(context.Background(), "company", "posting"); err != nil {
		t.Fatalf("Publish() with application opening error = %v", err)
	}
	if repository.getCalls != 2 {
		t.Fatalf("repository get calls = %d, want 2", repository.getCalls)
	}
	if repository.companyCheckCalls != 1 {
		t.Fatalf("company publishing eligibility calls = %d, want 1", repository.companyCheckCalls)
	}
	if repository.publishCalls != 1 {
		t.Fatalf("repository publish calls = %d, want 1", repository.publishCalls)
	}
}

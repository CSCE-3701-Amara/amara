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

func TestPostingManagementCreateRequiresApplicationOpening(t *testing.T) {
	repository := &postingCreateRepositoryStub{}
	service := NewPostingManagement(repository)
	posting := domain.Posting{
		Title:          "Engineer",
		SeniorityLevel: "junior",
		EmploymentType: "full-time",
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

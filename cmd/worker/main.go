package main

import (
	"context"
	"encoding/json"
	"fmt"
	anadatabase "github.com/CSCE-3701-Amara/amara/internal/ana/adapters/database"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	authdatabase "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/database"
	authemail "github.com/CSCE-3701-Amara/amara/internal/integration/email"
	llmadapter "github.com/CSCE-3701-Amara/amara/internal/integration/llm"
	"github.com/CSCE-3701-Amara/amara/internal/integration/meetings"
	invwdatabase "github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/judge0"
	jobdatabase "github.com/CSCE-3701-Amara/amara/internal/job/adapters/database"
	notifydatabase "github.com/CSCE-3701-Amara/amara/internal/notify/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/platform/config"
	"github.com/CSCE-3701-Amara/amara/internal/platform/database"
	"github.com/CSCE-3701-Amara/amara/internal/platform/logging"
)

func main() {
	if err := run(); err != nil {
		logging.New(os.Stderr, slog.LevelError, "text").Error("Worker stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	logger := logging.New(os.Stdout, cfg.LogLevel, cfg.LogFormat).With(
		"service", "amara-worker",
		"environment", cfg.Environment,
	)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dbSvc, err := database.NewService(ctx, cfg.Database)
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer dbSvc.Close()
	mailer, err := authemail.NewSMTPSender(authemail.SMTPConfig{
		Host: cfg.Email.SMTPHost, Port: cfg.Email.SMTPPort,
		Username: cfg.Email.SMTPUsername, Password: cfg.Email.SMTPPassword, From: cfg.Email.SMTPFrom,
	})
	if err != nil {
		return fmt.Errorf("create notification email sender: %w", err)
	}
	notifications := notifydatabase.New(dbSvc.Pool())
	postingLifecycle := jobdatabase.NewPostingLifecycleRepository(dbSvc.Pool())
	appURL := strings.TrimRight(strings.TrimSpace(os.Getenv("WEB_APP_URL")), "/")
	if appURL == "" && cfg.Environment == "development" {
		appURL = "http://localhost:3000"
	}
	if appURL == "" {
		return fmt.Errorf("WEB_APP_URL is required outside development so notification emails can link to the workspace")
	}
	if err := authemail.ValidateNotificationAppURL(appURL); err != nil {
		return fmt.Errorf("validate WEB_APP_URL: %w", err)
	}
	if cfg.Environment == "staging" || cfg.Environment == "production" {
		parsedAppURL, err := url.Parse(appURL)
		if err != nil || !strings.EqualFold(parsedAppURL.Scheme, "https") {
			return fmt.Errorf("WEB_APP_URL must use HTTPS in staging and production")
		}
	}
	reviewRepository, err := authdatabase.NewRegistrationRepository(dbSvc.Pool())
	if err != nil {
		return fmt.Errorf("create company registration review repository: %w", err)
	}
	reviewSender, err := authemail.NewSMTPSender(authemail.SMTPConfig{
		Host: cfg.Email.SMTPHost, Port: cfg.Email.SMTPPort,
		Username: cfg.Email.SMTPUsername, Password: cfg.Email.SMTPPassword,
		From: cfg.Email.SMTPFrom,
	})
	if err != nil {
		return fmt.Errorf("create company registration review sender: %w", err)
	}

	var workers sync.WaitGroup
	defer func() {
		stop()
		workers.Wait()
	}()
	repo := invwdatabase.NewAssessmentRepository(dbSvc.Pool())
	workers.Go(func() { gradeObjective(ctx, logger, repo) })
	if cfg.AIAssistance.Enabled {
		provider, err := llmadapter.NewGemini(llmadapter.GeminiConfig{
			APIKey: cfg.AIAssistance.APIKey, Model: cfg.AIAssistance.Model,
			ModelsEndpoint: cfg.AIAssistance.ModelsEndpoint, Timeout: cfg.AIAssistance.Timeout,
		})
		if err != nil {
			return fmt.Errorf("configure assessment AI assistance: %w", err)
		}
		workers.Go(func() { reviewAssessmentResponses(ctx, logger, repo, provider) })
	}
	if baseURL := strings.TrimSpace(os.Getenv("JUDGE0_URL")); baseURL != "" {
		var languages map[string]int
		if raw := os.Getenv("JUDGE0_LANGUAGE_IDS"); raw != "" {
			if err := json.Unmarshal([]byte(raw), &languages); err != nil || len(languages) == 0 {
				return fmt.Errorf("JUDGE0_LANGUAGE_IDS must be a JSON object mapping languages to IDs")
			}
		}
		allowLocalHTTP := cfg.Environment == "development" && os.Getenv("JUDGE0_ALLOW_LOCAL_HTTP") == "true"
		runner, err := judge0.New(baseURL, os.Getenv("JUDGE0_AUTH_TOKEN"), languages, allowLocalHTTP)
		if err != nil {
			return err
		}
		workers.Go(func() {
			gradeCode(ctx, logger, repo, runner)
		})
	}

	googleCalendar, err := meetings.GoogleFromEnvironment()
	if err != nil {
		logger.Error("Google Calendar worker configuration failed", "error", err)
	}
	workers.Go(func() {
		bookInterviews(ctx, logger, invwdatabase.NewInterviewRepository(dbSvc.Pool()), googleCalendar)
	})

	workers.Go(func() {
		deliverCompanyRegistrationReviews(ctx, logger, reviewRepository, reviewSender)
	})

	telemetry := anadatabase.NewIDETelemetry(dbSvc.Pool())
	var nextTelemetryPurge, nextOAuthPurge time.Time
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		if now := time.Now(); !now.Before(nextOAuthPurge) {
			if err := reviewRepository.PurgeExpiredOAuthFlows(ctx); err != nil && ctx.Err() == nil {
				logger.Error("Provider sign-in retention sweep failed", "error", err)
			} else {
				nextOAuthPurge = now.Add(time.Hour)
			}
		}
		if now := time.Now(); !now.Before(nextTelemetryPurge) {
			if err := telemetry.PurgeExpired(ctx); err != nil && ctx.Err() == nil {
				logger.Error("IDE telemetry retention sweep failed", "error", err)
			} else {
				nextTelemetryPurge = now.Add(time.Hour)
			}
		}
		if err := telemetry.EvaluatePendingIntegrity(ctx, 32); err != nil && ctx.Err() == nil {
			logger.Error("assessment integrity sweep failed", "error", err)
		}
		if err := invwdatabase.SpawnAssessmentInstances(ctx, dbSvc.Pool()); err != nil && ctx.Err() == nil {
			logger.Error("assessment instance sweep failed", "error", err)
		}
		if err := invwdatabase.ReconcileAdvancement(ctx, dbSvc.Pool()); err != nil && ctx.Err() == nil {
			logger.Error("stage advancement sweep failed", "error", err)
		}
		if err := postingLifecycle.ArchiveExpired(ctx); err != nil && ctx.Err() == nil {
			logger.Error("expired posting archive failed", "error", err)
		}
		if err := notifications.ExpireOffers(ctx); err != nil && ctx.Err() == nil {
			logger.Error("offer expiry sweep failed", "error", err)
		}
		if err := notifications.Sweep(ctx); err != nil && ctx.Err() == nil {
			logger.Error("notification scheduling sweep failed", "error", err)
		}
		for delivered := 0; delivered < 50 && ctx.Err() == nil; delivered++ {
			worked, deliveryErr := notifications.DeliverNext(ctx, mailer, appURL)
			if deliveryErr != nil {
				logger.Error("notification email delivery failed", "error", deliveryErr)
			}
			if !worked {
				break
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}

}

func gradeObjective(ctx context.Context, logger *slog.Logger, repo *invwdatabase.AssessmentRepository) {
	for ctx.Err() == nil {
		claimed, err := repo.GradeNextObjectiveAttempt(ctx)
		if err != nil && ctx.Err() == nil {
			logger.Error("objective assessment grading failed", "error", err)
		}
		if claimed {
			continue
		}
		timer := time.NewTimer(5 * time.Second)
		select {
		case <-ctx.Done():
		case <-timer.C:
		}
		timer.Stop()
	}
}

func gradeCode(ctx context.Context, logger *slog.Logger, repo *invwdatabase.AssessmentRepository, runner invwdatabase.CodeRunner) {
	for ctx.Err() == nil {
		claimed, err := repo.GradeNextCodeAttempt(ctx, runner)
		if err != nil && ctx.Err() == nil {
			logger.Error("code grading failed", "error", err)
		}
		if claimed {
			continue
		}
		timer := time.NewTimer(5 * time.Second)
		select {
		case <-ctx.Done():
		case <-timer.C:
		}
		timer.Stop()
	}
}

func deliverCompanyRegistrationReviews(ctx context.Context, logger *slog.Logger, repo *authdatabase.RegistrationRepository, sender authdatabase.CompanyRegistrationReviewSender) {
	for ctx.Err() == nil {
		claimed, err := repo.SendNextCompanyRegistrationReview(ctx, sender)
		if err != nil && ctx.Err() == nil {
			logger.Error("company registration review email delivery failed", "error", err)
		}
		if claimed {
			continue
		}
		timer := time.NewTimer(5 * time.Second)
		select {
		case <-ctx.Done():
		case <-timer.C:
		}
		timer.Stop()
	}
}

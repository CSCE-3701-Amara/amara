package main

import (
	"context"
	"encoding/json"
	"fmt"
	anadatabase "github.com/CSCE-3701-Amara/amara/internal/ana/adapters/database"
	anahttp "github.com/CSCE-3701-Amara/amara/internal/ana/adapters/http"
	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/judge0"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	authdatabase "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/database"
	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	authocr "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/ocr"
	authpassword "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/password"
	authapplication "github.com/CSCE-3701-Amara/amara/internal/auth/application"
	canddatabase "github.com/CSCE-3701-Amara/amara/internal/cand/adapters/database"
	candhttp "github.com/CSCE-3701-Amara/amara/internal/cand/adapters/http"
	candapplication "github.com/CSCE-3701-Amara/amara/internal/cand/application"
	authemail "github.com/CSCE-3701-Amara/amara/internal/integration/email"
	llmadapter "github.com/CSCE-3701-Amara/amara/internal/integration/llm"
	"github.com/CSCE-3701-Amara/amara/internal/integration/meetings"

	invwdatabase "github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	invwhttp "github.com/CSCE-3701-Amara/amara/internal/invw/adapters/http"
	invwapplication "github.com/CSCE-3701-Amara/amara/internal/invw/application"
	invwports "github.com/CSCE-3701-Amara/amara/internal/invw/ports"
	jobdatabase "github.com/CSCE-3701-Amara/amara/internal/job/adapters/database"
	jobhttp "github.com/CSCE-3701-Amara/amara/internal/job/adapters/http"
	jobapplication "github.com/CSCE-3701-Amara/amara/internal/job/application"
	notifydatabase "github.com/CSCE-3701-Amara/amara/internal/notify/adapters/database"
	notifyhttp "github.com/CSCE-3701-Amara/amara/internal/notify/adapters/http"
	"github.com/CSCE-3701-Amara/amara/internal/platform/config"
	"github.com/CSCE-3701-Amara/amara/internal/platform/database"
	httpserver "github.com/CSCE-3701-Amara/amara/internal/platform/http"
	"github.com/CSCE-3701-Amara/amara/internal/platform/logging"
)

func main() {
	if err := run(); err != nil {
		// Configuration may be unreadable; aggregation still parses JSON.
		logging.New(os.Stderr, slog.LevelError, "text").Error("API stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	logger := logging.New(os.Stdout, cfg.LogLevel, cfg.LogFormat).With(
		"service", "amara-api",
		"environment", cfg.Environment,
	)
	slog.SetDefault(logger)

	gin.SetMode(gin.ReleaseMode)
	if cfg.Environment == "development" {
		gin.SetMode(gin.DebugMode)
	}

	// Construct module services and pass their HTTP route registrars here.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Fail fast: the API must not accept traffic it cannot serve.
	dbSvc, err := database.NewService(ctx, cfg.Database)
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer dbSvc.Close()
	logger.Info("database connection ready")

	authRepo, err := authdatabase.NewRegistrationRepository(dbSvc.Pool())
	if err != nil {
		return fmt.Errorf("create auth repository: %w", err)
	}
	configureCompanyBanPostingEffects(authRepo)
	passwordChecker, err := authpassword.NewHIBPChecker(&http.Client{Timeout: 10 * time.Second})
	if err != nil {
		return fmt.Errorf("create password compromise checker: %w", err)
	}
	verificationSender, err := authemail.NewSMTPSender(authemail.SMTPConfig{
		Host: cfg.Email.SMTPHost, Port: cfg.Email.SMTPPort,
		Username: cfg.Email.SMTPUsername, Password: cfg.Email.SMTPPassword,
		From: cfg.Email.SMTPFrom,
	})
	if err != nil {
		return fmt.Errorf("create verification sender: %w", err)
	}
	managedCredentials, err := authapplication.NewManagedCredentialService(authRepo, passwordChecker, verificationSender)
	if err != nil {
		return fmt.Errorf("create managed credential service: %w", err)
	}
	registration, err := authapplication.NewRegistrationService(authRepo, passwordChecker, verificationSender)
	if err != nil {
		return fmt.Errorf("create registration service: %w", err)
	}
	registrationHandler, err := authhttp.NewRegistrationHandler(registration)
	if err != nil {
		return fmt.Errorf("create registration handler: %w", err)
	}
	verification, err := authapplication.NewVerificationService(authRepo)
	if err != nil {
		return fmt.Errorf("create verification service: %w", err)
	}
	verificationHandler, err := authhttp.NewVerificationHandler(verification)
	if err != nil {
		return fmt.Errorf("create verification handler: %w", err)
	}
	companyRegistration, err := authapplication.NewCompanyRegistrationService(authRepo, passwordChecker)
	if err != nil {
		return fmt.Errorf("create company registration service: %w", err)
	}
	companyRegistrationHandler, err := authhttp.NewCompanyRegistrationHandler(companyRegistration)
	if err != nil {
		return fmt.Errorf("create company registration handler: %w", err)
	}
	mfaService, err := authapplication.NewMFAService(authRepo, cfg.Auth.MFAEncryptionKey)
	if err != nil {
		return fmt.Errorf("create MFA service: %w", err)
	}
	mfaService.ConfigureEmailLogin(authRepo, verificationSender)
	mfaService.ConfigureInterviewerEnrollment(authRepo)
	loginService, err := authapplication.NewLoginService(authRepo, authRepo, mfaService)
	if err != nil {
		return fmt.Errorf("create login service: %w", err)
	}
	loginHandler, err := authhttp.NewLoginHandlerWithLogger(loginService, logger)
	if err != nil {
		return fmt.Errorf("create login handler: %w", err)
	}
	oauthHandler := authhttp.NewOAuthHandler(loginService, authRepo, authRepo)
	mfaEnrollmentHandler, err := authhttp.NewMFAEnrollmentHandler(mfaService, authRepo, authRepo)
	if err != nil {
		return fmt.Errorf("create MFA enrollment handler: %w", err)
	}
	logoutService, err := authapplication.NewLogoutService(authRepo)
	if err != nil {
		return fmt.Errorf("create logout service: %w", err)
	}
	logoutHandler, err := authhttp.NewLogoutHandler(logoutService, authRepo, logger)
	if err != nil {
		return fmt.Errorf("create logout handler: %w", err)
	}
	accountActionService, err := authapplication.NewAccountActionService(authRepo)
	if err != nil {
		return fmt.Errorf("create account action service: %w", err)
	}
	accountActionHandler, err := authhttp.NewAccountActionHandler(accountActionService, authRepo, logger)
	if err != nil {
		return fmt.Errorf("create account action handler: %w", err)
	}
	profileRepo, err := authdatabase.NewProfileRepository(dbSvc.Pool())
	if err != nil {
		return fmt.Errorf("create profile repository: %w", err)
	}
	profileService, err := authapplication.NewProfileService(profileRepo)
	if err != nil {
		return fmt.Errorf("create profile service: %w", err)
	}
	profileHandler, err := authhttp.NewProfileHandler(profileService, authRepo)
	if err != nil {
		return fmt.Errorf("create profile handler: %w", err)
	}
	entityReports, err := authapplication.NewEntityReports(authdatabase.NewEntityReportRepository(dbSvc.Pool()))
	if err != nil {
		return fmt.Errorf("create entity report service: %w", err)
	}
	entityReportHandler, err := authhttp.NewEntityReportHandler(entityReports, authRepo)
	if err != nil {
		return fmt.Errorf("create entity report handler: %w", err)
	}
	supportingDocuments, err := authapplication.NewSupportingDocuments(authdatabase.NewSupportingDocumentRepository(dbSvc.Pool()), authocr.NewPDF())
	if err != nil {
		return fmt.Errorf("create supporting document service: %w", err)
	}
	supportingDocumentHandler, err := authhttp.NewSupportingDocumentHandler(supportingDocuments, authRepo)
	if err != nil {
		return fmt.Errorf("create supporting document handler: %w", err)
	}

	jobLifecycleRepo := jobdatabase.NewPostingLifecycleRepository(dbSvc.Pool())
	jobLifecycle := jobapplication.NewPostingLifecycle(jobLifecycleRepo)

	postingListRepo := jobdatabase.NewCompanyPostingListRepository(dbSvc.Pool())
	postingListHandler := jobhttp.NewPostingListHandler(jobapplication.NewCompanyPostingList(postingListRepo, jobLifecycle), authRepo)
	postingRepo := jobdatabase.NewPostingManagementRepository(dbSvc.Pool())
	postingService := jobapplication.NewPostingManagement(postingRepo)
	postingHandler := jobhttp.NewPostingHandler(postingService, authhttp.AuthenticatedAuth(authRepo))
	postingReportRepo := jobdatabase.NewPostingReportRepository(dbSvc.Pool())
	postingReportHandler := jobhttp.NewPostingReportHandler(jobapplication.NewPostingReport(postingReportRepo), authhttp.SystemAdminAuth(authRepo))
	applicationRepo := jobdatabase.NewApplicationRepository(dbSvc.Pool())
	applicationService := jobapplication.NewApplicationAdmission(applicationRepo)
	candidateAuth := authhttp.CandidateAuth(authRepo)
	applicationHandler := jobhttp.NewApplicationHandler(applicationService, candidateAuth)
	feedRepo := canddatabase.NewJobFeedRepository(dbSvc.Pool())
	feed := candapplication.NewJobFeed(feedRepo, jobLifecycle)
	feedHandler := candhttp.NewJobFeedHandler(feed, candidateAuth)
	jobInterestRepo := canddatabase.NewJobInterestRepository(dbSvc.Pool())
	jobInterestHandler := candhttp.NewJobInterestHandler(
		candapplication.NewJobInterests(jobInterestRepo), feed,
		candidateAuth,
	)
	assessmentProgressRepo := canddatabase.NewAssessmentProgressRepository(dbSvc.Pool())
	assessmentProgressHandler := candhttp.NewAssessmentProgressHandler(
		candapplication.NewAssessmentProgress(assessmentProgressRepo),
		candidateAuth,
	)
	assessmentResultRepo := canddatabase.NewAssessmentResultRepository(dbSvc.Pool())
	assessmentResultHandler := candhttp.NewAssessmentResultHandler(
		candapplication.NewAssessmentResults(assessmentResultRepo),
		candidateAuth,
	)
	moduleRepo := invwdatabase.NewModuleRepository(dbSvc.Pool())
	pipelineRepo := invwdatabase.NewPipelineRepository(dbSvc.Pool())
	var assistance invwports.AssistanceProvider
	if cfg.AIAssistance.Enabled {
		provider, err := llmadapter.NewGemini(llmadapter.GeminiConfig{
			APIKey: cfg.AIAssistance.APIKey, Model: cfg.AIAssistance.Model,
			ModelsEndpoint: cfg.AIAssistance.ModelsEndpoint, Timeout: cfg.AIAssistance.Timeout,
		})
		if err != nil {
			return fmt.Errorf("configure assessment AI assistance: %w", err)
		}
		assistance = provider
	}
	pipelineHandler := invwhttp.NewPipelineHandlerWithAssistance(pipelineRepo, moduleRepo, authRepo, assistance)
	moduleHandler := invwhttp.NewModuleHandlerWithAssistance(moduleRepo, authRepo, assistance)
	assessmentHandler := invwhttp.NewAssessmentHandlerWithAssistance(
		invwdatabase.NewAssessmentRepository(dbSvc.Pool()), authRepo, assistance, cfg.AIAssistance.ConsentVersion,
	)
	offerHandler := invwhttp.NewOfferHandler(invwdatabase.NewOfferRepository(dbSvc.Pool()), authRepo)
	googleMeetingProvider, err := meetings.GoogleFromEnvironment()
	if err != nil {
		return err
	}
	interviewHandler := invwhttp.NewInterviewHandler(invwdatabase.NewInterviewRepository(dbSvc.Pool()), authRepo, googleMeetingProvider, nil)
	notificationHandler := notifyhttp.NewHandler(notifydatabase.New(dbSvc.Pool()), authRepo)
	if baseURL := strings.TrimSpace(os.Getenv("JUDGE0_URL")); baseURL != "" {
		var languages map[string]int
		if raw := os.Getenv("JUDGE0_LANGUAGE_IDS"); raw != "" {
			if err := json.Unmarshal([]byte(raw), &languages); err != nil || len(languages) == 0 {
				return fmt.Errorf("invalid JUDGE0_LANGUAGE_IDS")
			}
		}
		runner, err := judge0.New(baseURL, os.Getenv("JUDGE0_AUTH_TOKEN"), languages, cfg.Environment == "development" && os.Getenv("JUDGE0_ALLOW_LOCAL_HTTP") == "true")
		if err != nil {
			return err
		}
		assessmentHandler.ConfigureRunner(runner)
	}

	taxonomyService := jobapplication.NewTaxonomies(jobdatabase.NewTaxonomyRepository(dbSvc.Pool()))
	taxonomyHandler := jobhttp.NewTaxonomyHandler(taxonomyService, authhttp.SystemAdminAuth(authRepo))

	trackingRepo := canddatabase.NewApplicationTrackingRepository(dbSvc.Pool())
	trackingHandler := candhttp.NewApplicationTrackingHandler(trackingRepo, authRepo)
	credentialHandler := candhttp.NewCredentialHandler(canddatabase.NewCredentialRepository(dbSvc.Pool()), authRepo)

	pipelineProgressRepo := invwdatabase.NewCandidatePipelineProgressRepository(dbSvc.Pool())
	pipelineProgressHandler := invwhttp.NewCandidatePipelineProgressHandler(
		invwapplication.NewCandidatePipelineProgress(pipelineProgressRepo),
		candidateAuth,
	)

	server, err := httpserver.New(cfg.HTTP, logger, dbSvc,
		registrationHandler.RegisterRoutes,
		verificationHandler.RegisterRoutes,
		companyRegistrationHandler.RegisterRoutes,
		authhttp.NewCompanyRegistrationReviewHandler(authRepo, authRepo).RegisterRoutes,
		loginHandler.RegisterRoutes,
		oauthHandler.RegisterRoutes,
		func(group *gin.RouterGroup) {
			authhttp.RegisterInterviewerMFAEnrollmentRoutes(group, loginService, mfaService)
		},
		mfaEnrollmentHandler.RegisterRoutes,
		func(group *gin.RouterGroup) { authhttp.RegisterCurrentSessionRoutes(group, authRepo) },
		logoutHandler.RegisterRoutes,
		accountActionHandler.RegisterRoutes,
		func(group *gin.RouterGroup) { registerManagedAccountRoutes(group, authRepo, managedCredentials) },
		func(group *gin.RouterGroup) {
			authhttp.RegisterManagedCredentialRoutes(group, authRepo, managedCredentials)
		},
		profileHandler.RegisterRoutes,
		authhttp.NewInterviewerCodeHandler(authapplication.NewInterviewerCodeService(authRepo), authRepo).RegisterRoutes,
		entityReportHandler.RegisterRoutes,
		supportingDocumentHandler.RegisterRoutes,
		func(group *gin.RouterGroup) {
			admin := group.Group("/admin", authhttp.SystemAdminAuth(authRepo))
			profileHandler.RegisterAdminRoutes(admin)
			postingHandler.RegisterAdminRoutes(admin)
			moduleHandler.RegisterAdminRoutes(admin)
		},
		feedHandler.RegisterRoutes,
		jobInterestHandler.RegisterRoutes,
		assessmentProgressHandler.RegisterRoutes,
		assessmentResultHandler.RegisterRoutes,
		postingHandler.RegisterRoutes,
		func(group *gin.RouterGroup) { jobhttp.RegisterPostingPreviewRoutes(group, postingService, authRepo) },
		postingListHandler.RegisterRoutes,
		postingReportHandler.RegisterRoutes,
		func(group *gin.RouterGroup) {
			registerEvaluationReportRoutes(group, dbSvc.Pool(), authRepo)
		},
		applicationHandler.RegisterRoutes,
		func(group *gin.RouterGroup) {
			jobhttp.RegisterPostingApplicationRoutes(group, applicationRepo, authhttp.AuthenticatedAuth(authRepo))
		},
		moduleHandler.RegisterRoutes,
		assessmentHandler.RegisterRoutes,
		offerHandler.RegisterRoutes,
		interviewHandler.RegisterRoutes,
		notificationHandler.RegisterRoutes,
		func(group *gin.RouterGroup) {
			telemetry := anadatabase.NewIDETelemetry(dbSvc.Pool())
			anahttp.RegisterIDETelemetry(group, telemetry, authRepo)
			anahttp.RegisterIntegrityReviews(group, telemetry, authRepo)
		},
		taxonomyHandler.RegisterRoutes,
		trackingHandler.RegisterRoutes,
		credentialHandler.RegisterRoutes,
		pipelineHandler.RegisterRoutes,
		pipelineProgressHandler.RegisterRoutes,
	)
	if err != nil {
		return fmt.Errorf("create HTTP server: %w", err)
	}

	return server.Run(ctx)
}

func configureCompanyBanPostingEffects(repo *authdatabase.RegistrationRepository) {
	repo.ConfigureCompanyBanPostingEffects(jobdatabase.ApplyCompanyBanPostings)
}

func registerManagedAccountRoutes(group *gin.RouterGroup, repo *authdatabase.RegistrationRepository, credentials *authapplication.ManagedCredentialService) {
	authhttp.RegisterManagedAccountRoutes(group, repo, repo, credentials)
}

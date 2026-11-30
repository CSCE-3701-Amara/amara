package main

import (
	anadatabase "github.com/CSCE-3701-Amara/amara/internal/ana/adapters/database"
	anahttp "github.com/CSCE-3701-Amara/amara/internal/ana/adapters/http"
	anapdf "github.com/CSCE-3701-Amara/amara/internal/ana/adapters/pdf"
	"github.com/CSCE-3701-Amara/amara/internal/ana/application"
	authports "github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

func registerEvaluationReportRoutes(v1 *gin.RouterGroup, pool *pgxpool.Pool, sessions authports.SessionValidator) {
	reports := application.NewEvaluationReports(anadatabase.NewEvaluationReportRepository(pool), anapdf.RenderEvaluationReport)
	anahttp.RegisterEvaluationReports(v1, reports, sessions)
}

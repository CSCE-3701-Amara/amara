package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/auth/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/auth/application"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
	"github.com/gin-gonic/gin"
)

func TestCompanyDocumentsHTTPPrivacy(t *testing.T) {
	pool := testutil.Postgres(t)
	const company = "10000000-0000-0000-0000-000000000001"
	_, err := pool.Exec(t.Context(), `INSERT INTO companies(id,email,password_hash,salt,legal_name,approved) VALUES($1,'company@example.test','','','Company',true)`, company)
	if err != nil {
		t.Fatal(err)
	}
	service, err := application.NewSupportingDocuments(database.NewSupportingDocumentRepository(pool), nil)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewSupportingDocumentHandler(service, sessionValidatorFunc(func(_ context.Context, token string) (ports.Identity, error) {
		if token == "owner" {
			return ports.Identity{AccountID: company, AccountType: domain.AccountTypeCompany}, nil
		}
		return ports.Identity{}, domain.ErrInvalidSession
	}))
	if err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler.RegisterRoutes(router.Group("/v1"))
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("document", "company.pdf")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.Write([]byte("%PDF-1.4\n%%EOF"))
	_ = writer.WriteField("visibility", domain.DocumentPublic)
	_ = writer.Close()
	request := httptest.NewRequest(http.MethodPost, "/v1/auth/documents", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "owner"})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != 201 {
		t.Fatalf("upload %d %s", response.Code, response.Body)
	}
	var document domain.SupportingDocument
	if err := json.Unmarshal(response.Body.Bytes(), &document); err != nil {
		t.Fatal(err)
	}
	if document.Visibility != domain.DocumentPublic {
		t.Fatalf("uploaded visibility: %s", document.Visibility)
	}
	downloadURL := fmt.Sprintf("/v1/companies/%s/documents/%s", company, document.ID)
	download := httptest.NewRecorder()
	router.ServeHTTP(download, httptest.NewRequest(http.MethodGet, downloadURL, nil))
	if download.Code != 200 || download.Header().Get("Cache-Control") != "no-store" || download.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("public download: %d %s", download.Code, download.Body)
	}
	patchURL := "/v1/auth/documents/" + document.ID
	patch := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPatch, patchURL, bytes.NewBufferString(`{"visibility":"company_only"}`))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		return response
	}
	if response := patch(""); response.Code != 401 {
		t.Fatalf("anonymous privacy update: %d", response.Code)
	}
	if response := patch("owner"); response.Code != 200 {
		t.Fatalf("privacy update: %d %s", response.Code, response.Body)
	}
	denied := httptest.NewRecorder()
	router.ServeHTTP(denied, httptest.NewRequest(http.MethodGet, downloadURL, nil))
	if denied.Code != 404 {
		t.Fatalf("public link should stop working after revocation: %d", denied.Code)
	}
}

func TestCandidateDocumentsArePublicWithoutPrivacyOptions(t *testing.T) {
	pool := testutil.Postgres(t)
	const candidate = "10000000-0000-0000-0000-000000000002"
	const token = "10000000-0000-0000-0000-000000000003"
	const other = "10000000-0000-0000-0000-000000000004"
	_, err := pool.Exec(t.Context(), `INSERT INTO candidates(id,name,email,password_hash,salt,created_at,account_status,profile_share_token)
 VALUES($1,'Candidate','candidate@example.test','','',now(),'active',$2)`, candidate, token)
	if err != nil {
		t.Fatal(err)
	}
	service, err := application.NewSupportingDocuments(database.NewSupportingDocumentRepository(pool), nil)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewSupportingDocumentHandler(service, sessionValidatorFunc(func(_ context.Context, value string) (ports.Identity, error) {
		if value == "candidate" {
			return ports.Identity{AccountID: candidate, AccountType: domain.AccountTypeCandidate}, nil
		}
		return ports.Identity{}, domain.ErrInvalidSession
	}))
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	handler.RegisterRoutes(router.Group("/v1"))
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("document", "resume.pdf")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.Write([]byte("%PDF-1.4\n%%EOF"))
	_ = writer.Close()
	upload := httptest.NewRequest(http.MethodPost, "/v1/auth/documents", &body)
	upload.Header.Set("Content-Type", writer.FormDataContentType())
	upload.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "candidate"})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, upload)
	if response.Code != 201 {
		t.Fatalf("candidate upload %d %s", response.Code, response.Body)
	}
	var document domain.SupportingDocument
	if err := json.Unmarshal(response.Body.Bytes(), &document); err != nil {
		t.Fatal(err)
	}
	if document.Visibility != domain.DocumentPublic {
		t.Fatalf("candidate visibility: %s", document.Visibility)
	}
	for _, base := range []string{"/v1/candidates/" + candidate + "/documents", "/v1/candidates/shared/" + token + "/documents"} {
		list := httptest.NewRecorder()
		router.ServeHTTP(list, httptest.NewRequest(http.MethodGet, base, nil))
		var result struct {
			Data []domain.SupportingDocument `json:"data"`
		}
		if err := json.Unmarshal(list.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if list.Code != 200 || len(result.Data) != 1 || result.Data[0].ID != document.ID {
			t.Fatalf("public list %d %s", list.Code, list.Body)
		}
		download := httptest.NewRecorder()
		router.ServeHTTP(download, httptest.NewRequest(http.MethodGet, base+"/"+document.ID, nil))
		if download.Code != 200 || download.Body.String() != "%PDF-1.4\n%%EOF" || download.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("public download %d %s", download.Code, download.Body)
		}
	}
	for _, method := range []string{http.MethodDelete, http.MethodPatch} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(method, "/v1/auth/documents/"+document.ID, nil))
		if response.Code != 401 {
			t.Fatalf("anonymous %s: %d", method, response.Code)
		}
	}
	mismatch := httptest.NewRecorder()
	router.ServeHTTP(mismatch, httptest.NewRequest(http.MethodGet, "/v1/candidates/"+other+"/documents/"+document.ID, nil))
	if mismatch.Code != 404 {
		t.Fatalf("cross-candidate document path: %d", mismatch.Code)
	}
	// Stopping profile sharing revokes the share URL, while candidate documents
	// remain public through their candidate URL as required.
	if _, err := pool.Exec(t.Context(), `UPDATE candidates SET profile_share_token=NULL WHERE id=$1`, candidate); err != nil {
		t.Fatal(err)
	}
	revoked := httptest.NewRecorder()
	router.ServeHTTP(revoked, httptest.NewRequest(http.MethodGet, "/v1/candidates/shared/"+token+"/documents/"+document.ID, nil))
	if revoked.Code != 404 {
		t.Fatalf("revoked profile link: %d", revoked.Code)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE candidates SET deactivated_at=now() WHERE id=$1`, candidate); err != nil {
		t.Fatal(err)
	}
	inactive := httptest.NewRecorder()
	router.ServeHTTP(inactive, httptest.NewRequest(http.MethodGet, "/v1/candidates/"+candidate+"/documents/"+document.ID, nil))
	if inactive.Code != 404 {
		t.Fatalf("inactive candidate download: %d", inactive.Code)
	}
}

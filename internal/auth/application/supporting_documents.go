package application

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"context"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
)

const (
	pdfMediaType        = "application/pdf"
	docxMediaType       = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	maxPDFTextBytes     = 1 << 20
	maxPDFInflatedBytes = 8 << 20
	maxPDFStreams       = 128
)

type PDFTextExtractor interface {
	ExtractText(context.Context, []byte) (string, error)
}

type SupportingDocuments struct {
	repository ports.SupportingDocumentRepository
	pdf        PDFTextExtractor
}

func NewSupportingDocuments(repository ports.SupportingDocumentRepository, pdf PDFTextExtractor) (*SupportingDocuments, error) {
	if repository == nil {
		return nil, errors.New("supporting document repository must not be nil")
	}
	return &SupportingDocuments{repository: repository, pdf: pdf}, nil
}

func (s *SupportingDocuments) Upload(ctx context.Context, accountID string, accountType domain.AccountType, filename string, content []byte, visibility string) (domain.SupportingDocument, error) {
	filename = filepath.Base(strings.ReplaceAll(strings.TrimSpace(filename), "\\", "/"))
	if !validDocumentAccount(accountType) || filename == "." || filename == "" || len([]rune(filename)) > 255 || len(content) == 0 || len(content) > domain.MaxSupportingDocumentBytes {
		return domain.SupportingDocument{}, domain.ErrInvalidSupportingDocument
	}
	mediaType, ok := inspectSupportingDocument(filename, content)
	if !ok {
		return domain.SupportingDocument{}, domain.ErrInvalidSupportingDocument
	}
	if accountType == domain.AccountTypeCandidate {
		visibility = domain.DocumentPublic
	}
	access := visibility
	if !domain.ValidDocumentVisibility(accountType, access) {
		return domain.SupportingDocument{}, domain.ErrInvalidDocumentVisibility
	}
	return s.repository.CreateSupportingDocument(ctx, accountID, accountType, filename, mediaType, content, access)
}

func (s *SupportingDocuments) List(ctx context.Context, accountID string, accountType domain.AccountType) ([]domain.SupportingDocument, error) {
	if !validDocumentAccount(accountType) {
		return nil, domain.ErrInvalidSupportingDocument
	}
	return s.repository.ListSupportingDocuments(ctx, accountID, accountType)
}

func (s *SupportingDocuments) Get(ctx context.Context, accountID string, accountType domain.AccountType, documentID string) (domain.SupportingDocumentContent, error) {
	if !validDocumentAccount(accountType) {
		return domain.SupportingDocumentContent{}, domain.ErrSupportingDocumentNotFound
	}
	return s.repository.GetSupportingDocument(ctx, accountID, accountType, documentID)
}

func (s *SupportingDocuments) Delete(ctx context.Context, accountID string, accountType domain.AccountType, documentID string) error {
	if !validDocumentAccount(accountType) {
		return domain.ErrSupportingDocumentNotFound
	}
	return s.repository.DeleteSupportingDocument(ctx, accountID, accountType, documentID)
}

func (s *SupportingDocuments) ExtractProfileSuggestions(ctx context.Context, accountID string, accountType domain.AccountType, documentID string) (domain.ProfileFieldSuggestions, error) {
	if accountType != domain.AccountTypeCandidate {
		return domain.ProfileFieldSuggestions{}, domain.ErrInvalidSupportingDocument
	}
	document, err := s.repository.GetSupportingDocument(ctx, accountID, accountType, documentID)
	if err != nil {
		return domain.ProfileFieldSuggestions{}, err
	}
	var text string
	switch document.MediaType {
	case pdfMediaType:
		text = strings.TrimSpace(extractPDFText(document.Content))
		if text == "" && s.pdf != nil {
			text, err = s.pdf.ExtractText(ctx, document.Content)
			if err != nil {
				return domain.ProfileFieldSuggestions{}, err
			}
		}
	case docxMediaType:
		text, err = extractDOCXText(document.Content)
		if err != nil {
			return domain.ProfileFieldSuggestions{}, domain.ErrInvalidSupportingDocument
		}
	default:
		return domain.ProfileFieldSuggestions{}, domain.ErrInvalidSupportingDocument
	}
	return suggestProfileFields(text), nil
}

func validDocumentAccount(accountType domain.AccountType) bool {
	return accountType == domain.AccountTypeCandidate || accountType == domain.AccountTypeCompany || accountType == domain.AccountTypeInterviewer
}

func inspectSupportingDocument(filename string, content []byte) (string, bool) {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == ".pdf" && bytes.HasPrefix(content, []byte("%PDF-")) && bytes.Contains(content, []byte("%%EOF")) {
		return pdfMediaType, true
	}
	if ext != ".docx" || len(content) < 4 || !bytes.Equal(content[:4], []byte{'P', 'K', 3, 4}) {
		return "", false
	}
	r, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return "", false
	}
	contentTypes, document := false, false
	var total uint64
	for _, file := range r.File {
		total += file.UncompressedSize64
		if total > 32<<20 {
			return "", false
		}
		switch file.Name {
		case "[Content_Types].xml":
			contentTypes = true
		case "word/document.xml":
			document = true
		}
	}
	return docxMediaType, contentTypes && document
}

func extractDOCXText(content []byte) (string, error) {
	r, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return "", err
	}
	for _, file := range r.File {
		if file.Name != "word/document.xml" {
			continue
		}
		if file.UncompressedSize64 > 8<<20 {
			return "", domain.ErrInvalidSupportingDocument
		}
		reader, err := file.Open()
		if err != nil {
			return "", err
		}
		decoder := xml.NewDecoder(io.LimitReader(reader, 8<<20))
		var text strings.Builder
		for {
			token, tokenErr := decoder.Token()
			if tokenErr == io.EOF {
				break
			}
			if tokenErr != nil {
				_ = reader.Close()
				return "", tokenErr
			}
			if value, ok := token.(xml.CharData); ok {
				if value = bytes.TrimSpace(value); len(value) > 0 {
					text.Write(value)
					text.WriteByte(' ')
					if text.Len() > 1<<20 {
						break
					}
				}
			}
		}
		_ = reader.Close()
		return text.String(), nil
	}
	return "", domain.ErrInvalidSupportingDocument
}

var pdfLiteralPattern = regexp.MustCompile(`\(((?:\\.|[^\\)])*)\)\s*(?:Tj|'|")`)
var pdfHexPattern = regexp.MustCompile(`<([0-9A-Fa-f\s]{2,})>\s*Tj`)
var pdfTextArrayPattern = regexp.MustCompile(`\[((?:[^\]]|\([^)]*\))*)\]\s*TJ`)
var profileEmailPattern = regexp.MustCompile(`(?i)\b[A-Z0-9._%+\-]+@[A-Z0-9.\-]+\.[A-Z]{2,}\b`)
var profilePhonePattern = regexp.MustCompile(`(?i)(?:\+?\d[\d .()\-]{7,}\d)`)
var profileYearsPattern = regexp.MustCompile(`(?i)(\d{1,2})\s*\+?\s+years?\s+(?:of\s+)?experience`)
var profileNamePattern = regexp.MustCompile(`(?i)(?:name|candidate)\s*[:\-]\s*([\p{L}][\p{L}'’-]+(?:\s+[\p{L}][\p{L}'’-]+){1,3})`)
var profileURLPattern = regexp.MustCompile(`(?i)https?://[^\s<>]+`)

func extractPDFText(content []byte) string {
	var out strings.Builder
	decompressedBytes := 0
	streamCount := 0
	for offset := 0; offset < len(content); {
		if out.Len() >= maxPDFTextBytes || streamCount >= maxPDFStreams {
			break
		}
		start := bytes.Index(content[offset:], []byte("stream"))
		if start < 0 {
			break
		}
		start += offset + len("stream")
		if start < len(content) && content[start] == '\r' {
			start++
		}
		if start < len(content) && content[start] == '\n' {
			start++
		}
		end := bytes.Index(content[start:], []byte("endstream"))
		if end < 0 {
			break
		}
		end += start
		streamCount++
		stream := content[start:end]
		if len(stream) > 0 && stream[len(stream)-1] == '\n' {
			stream = stream[:len(stream)-1]
		}
		if len(stream) > 0 && stream[len(stream)-1] == '\r' {
			stream = stream[:len(stream)-1]
		}
		if remaining := maxPDFInflatedBytes - decompressedBytes; remaining > 0 {
			if decoded, ok := inflatePDFStream(content, start, stream, remaining); ok {
				stream = decoded
				decompressedBytes += len(decoded)
			}
		}
		remainingText := maxPDFTextBytes - out.Len()
		if len(stream) > remainingText {
			stream = stream[:remainingText]
		}
		if len(stream) > 0 {
			out.WriteString(pdfTextOperators(string(stream), remainingText))
			if out.Len() < maxPDFTextBytes {
				out.WriteByte(' ')
			}
		}
		offset = end + len("endstream")
	}
	if out.Len() == 0 {
		input := content
		if len(input) > maxPDFTextBytes {
			input = input[:maxPDFTextBytes]
		}
		return pdfTextOperators(string(input), maxPDFTextBytes)
	}
	return out.String()
}

func inflatePDFStream(content []byte, streamStart int, stream []byte, maxBytes int) ([]byte, bool) {
	lookbehind := content[:streamStart]
	if len(lookbehind) > 512 {
		lookbehind = lookbehind[len(lookbehind)-512:]
	}
	if !bytes.Contains(lookbehind, []byte("FlateDecode")) {
		return nil, false
	}
	reader, err := zlib.NewReader(bytes.NewReader(stream))
	if err != nil {
		return nil, false
	}
	decoded, err := io.ReadAll(io.LimitReader(reader, int64(maxBytes)))
	_ = reader.Close()
	return decoded, err == nil
}

func pdfTextOperators(stream string, maxOutput int) string {
	var out strings.Builder
	write := func(value string) {
		remaining := maxOutput - out.Len()
		if remaining <= 0 {
			return
		}
		if len(value) > remaining {
			value = value[:remaining]
		}
		out.WriteString(value)
	}
	for _, match := range pdfLiteralPattern.FindAllStringSubmatch(stream, -1) {
		if out.Len() >= maxOutput {
			break
		}
		write(unescapePDFLiteral(match[1]))
		write(" ")
	}
	for _, match := range pdfHexPattern.FindAllStringSubmatch(stream, -1) {
		if out.Len() >= maxOutput {
			break
		}
		encoded := strings.Join(strings.Fields(match[1]), "")
		if len(encoded)%2 == 1 {
			encoded += "0"
		}
		if decoded, err := hex.DecodeString(encoded); err == nil {
			write(string(decoded))
			write(" ")
		}
	}
	for _, match := range pdfTextArrayPattern.FindAllStringSubmatch(stream, -1) {
		if out.Len() >= maxOutput {
			break
		}
		for _, literal := range pdfLiteralPattern.FindAllStringSubmatch(match[1]+" Tj", -1) {
			if out.Len() >= maxOutput {
				break
			}
			write(unescapePDFLiteral(literal[1]))
			write(" ")
		}
	}
	return out.String()
}

func unescapePDFLiteral(value string) string {
	var out strings.Builder
	for i := 0; i < len(value); i++ {
		if value[i] != '\\' || i+1 >= len(value) {
			out.WriteByte(value[i])
			continue
		}
		i++
		switch value[i] {
		case 'n':
			out.WriteByte('\n')
		case 'r':
			out.WriteByte('\r')
		case 't':
			out.WriteByte('\t')
		case 'b':
			out.WriteByte('\b')
		case 'f':
			out.WriteByte('\f')
		case '\n':
		case '\r':
			if i+1 < len(value) && value[i+1] == '\n' {
				i++
			}
		default:
			out.WriteByte(value[i])
		}
	}
	return out.String()
}

func suggestProfileFields(text string) domain.ProfileFieldSuggestions {
	text = strings.Join(strings.Fields(strings.ToValidUTF8(text, "")), " ")
	var result domain.ProfileFieldSuggestions
	if match := profileNamePattern.FindStringSubmatch(text); len(match) == 2 {
		name := strings.TrimSpace(match[1])
		result.Name = &name
	}
	if match := profileEmailPattern.FindString(text); match != "" {
		result.Email = &match
	}
	if match := profilePhonePattern.FindString(text); match != "" {
		result.PhoneNumber = &match
	}
	if match := profileYearsPattern.FindStringSubmatch(text); len(match) == 2 {
		if years, err := strconv.Atoi(match[1]); err == nil && years <= 60 {
			result.YearsOfExperience = &years
		}
	}
	for _, candidate := range profileURLPattern.FindAllString(text, -1) {
		clean := strings.TrimRight(strings.Trim(candidate, "<>()[]{}.,;:'\" "), ".,;)")
		lower := strings.ToLower(clean)
		switch {
		case strings.Contains(lower, "github.com/") && result.GithubProfile == nil:
			result.GithubProfile = &clean
		case strings.Contains(lower, "linkedin.com/") && result.LinkedinProfile == nil:
			result.LinkedinProfile = &clean
		case result.PortfolioLink == nil && !strings.Contains(lower, "github.com/") && !strings.Contains(lower, "linkedin.com/"):
			result.PortfolioLink = &clean
		}
	}
	return result
}

func (s *SupportingDocuments) SetVisibility(ctx context.Context, accountID string, accountType domain.AccountType, documentID, visibility string) (domain.SupportingDocument, error) {
	if accountType != domain.AccountTypeCompany || !domain.ValidDocumentVisibility(accountType, visibility) {
		return domain.SupportingDocument{}, domain.ErrInvalidDocumentVisibility
	}
	return s.repository.UpdateSupportingDocumentVisibility(ctx, accountID, documentID, visibility)
}

func (s *SupportingDocuments) CompanyDocuments(ctx context.Context, companyID, viewerID string, viewerType domain.AccountType) ([]domain.SupportingDocument, error) {
	return s.repository.ListCompanyDocuments(ctx, companyID, viewerID, viewerType)
}

func (s *SupportingDocuments) CompanyDocument(ctx context.Context, companyID, documentID, viewerID string, viewerType domain.AccountType) (domain.SupportingDocumentContent, error) {
	return s.repository.GetCompanyDocument(ctx, companyID, documentID, viewerID, viewerType)
}

func (s *SupportingDocuments) CandidateDocuments(ctx context.Context, candidateID, shareToken string) ([]domain.SupportingDocument, error) {
	return s.repository.ListCandidateDocuments(ctx, candidateID, shareToken)
}

func (s *SupportingDocuments) CandidateDocument(ctx context.Context, candidateID, shareToken, documentID string) (domain.SupportingDocumentContent, error) {
	return s.repository.GetCandidateDocument(ctx, candidateID, shareToken, documentID)
}

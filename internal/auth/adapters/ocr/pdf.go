package ocr

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
)

const ocrPageLimit = "3"

type PDF struct {
	textPath      string
	renderPath    string
	recognizePath string
	slots         chan struct{}
}

func NewPDF() *PDF {
	text, _ := exec.LookPath("pdftotext")
	render, _ := exec.LookPath("pdftoppm")
	recognize, _ := exec.LookPath("tesseract")
	return &PDF{textPath: text, renderPath: render, recognizePath: recognize, slots: make(chan struct{}, 2)}
}

func (pdf *PDF) ExtractText(ctx context.Context, content []byte) (string, error) {
	select {
	case pdf.slots <- struct{}{}:
		defer func() { <-pdf.slots }()
	default:
		return "", domain.ErrDocumentExtractionUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	if pdf.textPath != "" {
		// #nosec G204 -- Executable resolved by LookPath at startup; fixed arguments, PDF bytes supplied on stdin, no shell.
		text, err := runTextCommand(exec.CommandContext(ctx, pdf.textPath, "-l", ocrPageLimit, "-layout", "-", "-"), bytes.NewReader(content))
		if err == nil && strings.TrimSpace(text) != "" {
			return text, nil
		}
	}
	if pdf.renderPath == "" || pdf.recognizePath == "" {
		return "", domain.ErrDocumentExtractionUnavailable
	}
	dir, err := os.MkdirTemp("", "amara-document-")
	if err != nil {
		return "", domain.ErrDocumentExtractionUnavailable
	}
	defer os.RemoveAll(dir)
	prefix := filepath.Join(dir, "page")
	// #nosec G204 -- Startup-resolved executable; prefix is inside our MkdirTemp directory, input comes from stdin, no shell.
	render := exec.CommandContext(ctx, pdf.renderPath, "-f", "1", "-l", ocrPageLimit, "-scale-to", "1800", "-gray", "-png", "-", prefix)
	render.Stdin = bytes.NewReader(content)
	render.Env = []string{"LANG=C.UTF-8"}
	if err := render.Run(); err != nil {
		if ctx.Err() != nil {
			return "", domain.ErrDocumentExtractionUnavailable
		}
		return "", domain.ErrInvalidSupportingDocument
	}
	pages, err := filepath.Glob(prefix + "-*.png")
	if err != nil || len(pages) == 0 {
		return "", domain.ErrInvalidSupportingDocument
	}
	var output strings.Builder
	for _, page := range pages {
		// #nosec G204 -- Startup-resolved executable; page is a generated PNG in our private temporary directory, no shell.
		command := exec.CommandContext(ctx, pdf.recognizePath, page, "stdout", "-l", "eng")
		text, err := runTextCommand(command, nil)
		if err != nil {
			return "", domain.ErrDocumentExtractionUnavailable
		}
		output.WriteString(text)
		output.WriteByte('\n')
	}
	return output.String(), nil
}

func runTextCommand(command *exec.Cmd, input io.Reader) (string, error) {
	command.Stdin = input
	command.Env = []string{"LANG=C.UTF-8", "OMP_THREAD_LIMIT=1"}
	var output cappedOutput
	command.Stdout = &output
	if err := command.Run(); err != nil {
		return "", err
	}
	return output.String(), nil
}

type cappedOutput struct{ bytes.Buffer }

func (output *cappedOutput) Write(data []byte) (int, error) {
	if len(data) > (1<<20)-output.Len() {
		return 0, errors.New("document extraction output limit exceeded")
	}
	return output.Buffer.Write(data)
}

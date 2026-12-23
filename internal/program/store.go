package program

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Store manages date-named program files in a directory.
type Store struct {
	Dir          string
	TemplatePath string

	// SofficePath optionally overrides the LibreOffice executable used for PDF
	// export. When empty, soffice (then libreoffice) is looked up on PATH.
	SofficePath string

	// ConvertPDF optionally overrides the PDF conversion step (used by tests).
	// It receives the filled .docx path and the destination .pdf path.
	ConvertPDF func(docxPath, pdfPath string) error

	mu sync.Mutex
}

// NewStore creates the data directory if needed and verifies the template exists.
func NewStore(dir, templatePath string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	if _, err := os.Stat(templatePath); err != nil {
		return nil, fmt.Errorf("read template %q: %w", templatePath, err)
	}
	return &Store{Dir: dir, TemplatePath: templatePath}, nil
}

// Path returns the .docx file path used for a validated date.
func (s *Store) Path(date string) string {
	return filepath.Join(s.Dir, DateFileName(date))
}

// PDFPath returns the .pdf file path used for a validated date.
func (s *Store) PDFPath(date string) string {
	return filepath.Join(s.Dir, PDFFileName(date))
}

// JSONPath returns the JSON file path used for a validated date.
func (s *Store) JSONPath(date string) string {
	return filepath.Join(s.Dir, date+".json")
}

// Read returns the rendered .docx bytes for date as a string and whether the
// file already exists. Prefer ReadDocx for new callers.
func (s *Store) Read(date string) (string, bool, error) {
	b, exists, err := s.ReadDocx(date)
	return string(b), exists, err
}

// ReadDocx returns the rendered .docx bytes for date and whether the file exists.
func (s *Store) ReadDocx(date string) ([]byte, bool, error) {
	b, err := os.ReadFile(s.Path(date))
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return b, true, nil
}

// ReadPDF returns the rendered .pdf bytes for date and whether the file exists.
func (s *Store) ReadPDF(date string) ([]byte, bool, error) {
	b, err := os.ReadFile(s.PDFPath(date))
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return b, true, nil
}

// ReadProgram returns the stored structured program for date, if any.
// It prefers the JSON sidecar; if missing, it returns a zero Program.
func (s *Store) ReadProgram(date string) (Program, bool, error) {
	b, err := os.ReadFile(s.JSONPath(date))
	if errors.Is(err, os.ErrNotExist) {
		return Program{}, false, nil
	}
	if err != nil {
		return Program{}, false, err
	}
	var p Program
	if err := json.Unmarshal(b, &p); err != nil {
		return Program{}, false, fmt.Errorf("decode stored program: %w", err)
	}
	return p, true, nil
}

// Save merges p into the existing program for date (when present), writes the
// canonical JSON, renders the filled .docx from the template, and exports it to
// .pdf for printing. It returns the .docx path, whether a new file was made,
// and the merged program. The mutex makes read-modify-write atomic per process.
func (s *Store) Save(date string, p Program) (string, bool, Program, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	path := s.Path(date)
	existing, hasJSON, err := s.ReadProgram(date)
	if err != nil {
		return "", false, Program{}, err
	}
	_, exists, err := s.ReadDocx(date)
	if err != nil {
		return "", false, Program{}, err
	}
	created := !exists && !hasJSON

	merged := Merge(existing, p)
	merged.Date = date

	jsonBytes, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return "", false, Program{}, fmt.Errorf("encode program json: %w", err)
	}
	jsonBytes = append(jsonBytes, '\n')
	if err := writeAtomic(s.JSONPath(date), jsonBytes); err != nil {
		return "", false, Program{}, err
	}

	templateBytes, err := os.ReadFile(s.TemplatePath)
	if err != nil {
		return "", false, Program{}, fmt.Errorf("read template: %w", err)
	}
	docxBytes, err := RenderDocx(templateBytes, merged)
	if err != nil {
		return "", false, Program{}, fmt.Errorf("render docx: %w", err)
	}
	if err := writeAtomic(path, docxBytes); err != nil {
		return "", false, Program{}, err
	}

	if err := s.convertPDF(path, s.PDFPath(date)); err != nil {
		return "", false, Program{}, fmt.Errorf("export pdf: %w", err)
	}
	return path, created, merged, nil
}

func (s *Store) convertPDF(docxPath, pdfPath string) error {
	if s.ConvertPDF != nil {
		return s.ConvertPDF(docxPath, pdfPath)
	}
	return ConvertDocxToPDF(docxPath, pdfPath, s.SofficePath)
}

// ConvertDocxToPDF runs LibreOffice headless to convert docxPath to pdfPath.
// A temporary user profile is used so conversions do not clash with an already
// running LibreOffice instance.
func ConvertDocxToPDF(docxPath, pdfPath, sofficePath string) error {
	bin, err := findSoffice(sofficePath)
	if err != nil {
		return err
	}
	profileDir, err := os.MkdirTemp("", "sacrament-lo-profile-*")
	if err != nil {
		return fmt.Errorf("create libreoffice profile: %w", err)
	}
	defer os.RemoveAll(profileDir)
	outDir, err := os.MkdirTemp("", "sacrament-lo-out-*")
	if err != nil {
		return fmt.Errorf("create libreoffice output dir: %w", err)
	}
	defer os.RemoveAll(outDir)

	profileURL := (&url.URL{Scheme: "file", Path: profileDir}).String()
	args := []string{
		"--headless",
		"--norestore",
		"-env:UserInstallation=" + profileURL,
		"--convert-to", "pdf",
		"--outdir", outDir,
		docxPath,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("libreoffice conversion timed out")
		}
		msg := strings.TrimSpace(string(output))
		if msg != "" {
			return fmt.Errorf("libreoffice conversion failed: %w: %s", err, msg)
		}
		return fmt.Errorf("libreoffice conversion failed: %w", err)
	}

	base := strings.TrimSuffix(filepath.Base(docxPath), filepath.Ext(docxPath))
	generated := filepath.Join(outDir, base+".pdf")
	pdfBytes, err := os.ReadFile(generated)
	if err != nil {
		return fmt.Errorf("read converted pdf (output: %s): %w", strings.TrimSpace(string(output)), err)
	}
	if err := writeAtomic(pdfPath, pdfBytes); err != nil {
		return err
	}
	return nil
}

func findSoffice(configured string) (string, error) {
	if strings.TrimSpace(configured) != "" {
		if p, err := exec.LookPath(configured); err == nil {
			return p, nil
		}
		return "", fmt.Errorf("libreoffice executable %q not found", configured)
	}
	for _, name := range []string{"soffice", "libreoffice"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("libreoffice (soffice) not found on PATH; install LibreOffice to export PDFs")
}

func writeAtomic(path string, contents []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".program-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(contents); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return fmt.Errorf("set permissions: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace program file: %w", err)
	}
	return nil
}

package program

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestConvertDocxToPDFIntegration(t *testing.T) {
	if _, err := exec.LookPath("soffice"); err != nil {
		if _, err := exec.LookPath("libreoffice"); err != nil {
			t.Skip("LibreOffice not installed")
		}
	}
	dir := t.TempDir()
	tmpl := filepath.Join(dir, "template.docx")
	docxPath := filepath.Join(dir, "2026-12-27.docx")
	pdfPath := filepath.Join(dir, "2026-12-27.pdf")
	if err := os.WriteFile(tmpl, loadDocxTemplate(t), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := RenderDocx(loadDocxTemplate(t), Program{Date: "2026-12-27", Presiding: "Bishop Alan Reed"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(docxPath, out, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ConvertDocxToPDF(docxPath, pdfPath, ""); err != nil {
		t.Fatal(err)
	}
	pdf, err := os.ReadFile(pdfPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(pdf) < 100 || !strings.HasPrefix(string(pdf), "%PDF-") {
		t.Fatalf("unexpected pdf output (%d bytes)", len(pdf))
	}
}

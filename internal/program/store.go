package program

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Store manages date-named program files in a directory.
type Store struct {
	Dir          string
	TemplatePath string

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

// Path returns the markdown file path used for a validated date.
func (s *Store) Path(date string) string {
	return filepath.Join(s.Dir, DateFileName(date))
}

// JSONPath returns the JSON file path used for a validated date.
func (s *Store) JSONPath(date string) string {
	return filepath.Join(s.Dir, date+".json")
}

// Read returns the markdown for date and whether the file already exists.
func (s *Store) Read(date string) (string, bool, error) {
	b, err := os.ReadFile(s.Path(date))
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return string(b), true, nil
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
// canonical JSON, then renders and writes the markdown. It returns the markdown
// path, whether a new file was made, and the merged program.
// The mutex makes read-modify-write atomic per process.
func (s *Store) Save(date string, p Program) (string, bool, Program, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	path := s.Path(date)
	existing, hasJSON, err := s.ReadProgram(date)
	if err != nil {
		return "", false, Program{}, err
	}
	doc, exists, err := s.Read(date)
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
	if err := writeAtomic(s.JSONPath(date), string(jsonBytes)); err != nil {
		return "", false, Program{}, err
	}

	if !exists {
		b, err := os.ReadFile(s.TemplatePath)
		if err != nil {
			return "", false, Program{}, fmt.Errorf("read template: %w", err)
		}
		doc = string(b)
	}

	updated := Apply(doc, merged)
	if err := writeAtomic(path, updated); err != nil {
		return "", false, Program{}, err
	}
	return path, created, merged, nil
}

func writeAtomic(path, contents string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".program-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.WriteString(contents); err != nil {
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

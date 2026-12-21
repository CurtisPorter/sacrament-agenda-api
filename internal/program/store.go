package program

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Store manages date-named markdown files in a directory.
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

// Path returns the file path used for a validated date.
func (s *Store) Path(date string) string {
	return filepath.Join(s.Dir, DateFileName(date))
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

// Save applies p to the existing file for date, or to a copy of the template
// when no file exists yet. It returns the path and whether a new file was made.
// The mutex makes read-modify-write atomic per process.
func (s *Store) Save(date string, p Program) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	path := s.Path(date)
	doc, exists, err := s.Read(date)
	if err != nil {
		return "", false, err
	}
	if !exists {
		b, err := os.ReadFile(s.TemplatePath)
		if err != nil {
			return "", false, fmt.Errorf("read template: %w", err)
		}
		doc = string(b)
	}

	updated := Apply(doc, p)
	if err := writeAtomic(path, updated); err != nil {
		return "", false, err
	}
	return path, !exists, nil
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

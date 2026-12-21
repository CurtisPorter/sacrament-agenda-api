// Command genspec writes a snapshot of the OpenAPI document to docs/openapi.json.
// The running server generates the same document dynamically at /docs/openapi.json.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"sacrament-program/internal/api"
)

func main() {
	spec, err := json.MarshalIndent(api.Spec(), "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "encode specification:", err)
		os.Exit(1)
	}
	spec = append(spec, '\n')

	path := filepath.Join("docs", "openapi.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "create docs directory:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(path, spec, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "write specification:", err)
		os.Exit(1)
	}
	fmt.Println("wrote", path)
}

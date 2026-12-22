// Package api exposes the HTTP endpoints for creating and reading programs.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"sacrament-program/internal/agent"
	"sacrament-program/internal/program"
)

const maxRequestBytes = 1 << 20

// Extractor converts user-supplied text into structured program data.
type Extractor interface {
	Extract(ctx context.Context, date, text string, parts map[string]string, existing program.Program) (program.Program, error)
}

// Handler serves the program endpoints.
type Handler struct {
	Extractor Extractor
	Store     *program.Store
	// Now returns the current time. It is optional and defaults to time.Now.
	Now func() time.Time
}

type createRequest struct {
	Date  string            `json:"date,omitempty" doc:"Meeting date in YYYY-MM-DD form; when omitted, extracted from the text or defaulted to the nearest upcoming Sunday"`
	Text  string            `json:"text,omitempty" doc:"Free-form notes about the meeting"`
	Parts map[string]string `json:"parts,omitempty" doc:"Optional labeled snippets of free-form notes"`
}

type createResponse struct {
	Date      string          `json:"date" doc:"Resolved meeting date in YYYY-MM-DD form"`
	File      string          `json:"file" doc:"Path of the markdown file that was written"`
	JSONFile  string          `json:"json_file" doc:"Path of the JSON file that was written"`
	Created   bool            `json:"created" doc:"True when the file was created from the template"`
	Extracted program.Program `json:"extracted" doc:"Structured details extracted by the agent (patch)"`
	Program   program.Program `json:"program" doc:"Merged program after applying the patch"`
	Message   string          `json:"message" doc:"Human-readable result summary"`
}

type getResponse struct {
	Date     string `json:"date" doc:"Meeting date from the URL"`
	File     string `json:"file" doc:"Path of the markdown file"`
	Markdown string `json:"markdown" doc:"Current markdown agenda for the date"`
}

type getProgramResponse struct {
	Date     string          `json:"date" doc:"Meeting date from the URL"`
	JSONFile string          `json:"json_file" doc:"Path of the JSON file"`
	Program  program.Program `json:"program" doc:"Current structured program for the date"`
}

type healthResponse struct {
	Status string `json:"status" doc:"Always ok when the service is running"`
}

type errorResponse struct {
	Error string `json:"error" doc:"Human-readable error message"`
}

// parameter describes one path, query or header parameter for the spec.
type parameter struct {
	Name        string
	In          string
	Description string
	Required    bool
	Example     string
	Schema      map[string]any
}

// endpoint is the single source of truth for both route registration and the
// generated OpenAPI document. Adding a route here also documents it.
type endpoint struct {
	Method              string
	Path                string
	OperationID         string
	Summary             string
	Description         string
	Handler             string
	Request             any
	Response            any
	ResponseContentType string
	SuccessStatuses     []int
	ErrorStatuses       []int
	Parameters          []parameter
	Example             any
	Secured             bool
}

var endpoints = []endpoint{
	{
		Method:          http.MethodPost,
		Path:            "/api/programs",
		OperationID:     "createOrUpdateProgram",
		Summary:         "Create or update a program",
		Description:     "Extracts program details from free-form text and writes them to the dated markdown file. If date is omitted, it is inferred from a date mentioned in the text, or defaults to the nearest upcoming Sunday. Creates the file from the template when it does not exist; otherwise updates only the supplied fields.",
		Handler:         "program.create",
		Request:         createRequest{},
		Response:        createResponse{},
		SuccessStatuses: []int{http.StatusCreated, http.StatusOK},
		ErrorStatuses:   []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusInternalServerError, http.StatusBadGateway},
		Secured:         true,
		Example: createRequest{
			Date: "2026-12-27",
			Text: "Bishop Alan Reed presides. Ann Lee speaks on faith. Opening hymn: Amazing Grace, number 23. Bishop Reed gives the benediction.",
			Parts: map[string]string{
				"musical numbers": "Primary children sing 'I Am a Child of God' as the intermediate item.",
			},
		},
	},
	{
		Method:          http.MethodGet,
		Path:            "/api/programs/{date}",
		OperationID:     "getProgram",
		Summary:         "Read a program",
		Description:     "Returns the current markdown agenda for the given date.",
		Handler:         "program.get",
		Response:        getResponse{},
		SuccessStatuses: []int{http.StatusOK},
		ErrorStatuses:   []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusNotFound, http.StatusInternalServerError},
		Secured:         true,
		Parameters: []parameter{{
			Name:        "date",
			In:          "path",
			Description: "Meeting date in YYYY-MM-DD form",
			Required:    true,
			Example:     "2026-12-27",
			Schema:      map[string]any{"type": "string", "format": "date"},
		}},
	},
	{
		Method:          http.MethodGet,
		Path:            "/api/programs/{date}/data",
		OperationID:     "getProgramData",
		Summary:         "Read structured program data",
		Description:     "Returns the current structured program data (JSON) for the given date.",
		Handler:         "program.getData",
		Response:        getProgramResponse{},
		SuccessStatuses: []int{http.StatusOK},
		ErrorStatuses:   []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusNotFound, http.StatusInternalServerError},
		Secured:         true,
		Parameters: []parameter{{
			Name:        "date",
			In:          "path",
			Description: "Meeting date in YYYY-MM-DD form",
			Required:    true,
			Example:     "2026-12-27",
			Schema:      map[string]any{"type": "string", "format": "date"},
		}},
	},
	{
		Method:          http.MethodGet,
		Path:            "/api/healthz",
		OperationID:     "health",
		Summary:         "Health check",
		Description:     "Returns ok when the service is running.",
		Handler:         "health",
		Response:        healthResponse{},
		SuccessStatuses: []int{http.StatusOK},
	},
	{
		Method:              http.MethodGet,
		Path:                "/docs",
		OperationID:         "docsUI",
		Summary:             "Interactive API documentation",
		Description:         "Swagger UI rendered from /docs/openapi.json.",
		Handler:             "docs",
		ResponseContentType: "text/html",
		SuccessStatuses:     []int{http.StatusOK},
	},
	{
		Method:          http.MethodGet,
		Path:            "/docs/openapi.json",
		OperationID:     "openapiJSON",
		Summary:         "OpenAPI specification",
		Description:     "OpenAPI 3.0 document generated at request time from the routes and Go types in this application.",
		Handler:         "docs.spec",
		SuccessStatuses: []int{http.StatusOK},
	},
}

// Register adds every endpoint to mux.
func Register(mux *http.ServeMux, h *Handler) {
	for _, ep := range endpoints {
		fn := handlerFor(h, ep.Handler)
		if fn != nil {
			mux.HandleFunc(ep.Method+" "+ep.Path, fn)
		}
	}
}

func handlerFor(h *Handler, key string) http.HandlerFunc {
	switch key {
	case "program.create":
		return h.CreateOrUpdate
	case "program.get":
		return h.Get
	case "program.getData":
		return h.GetData
	case "health":
		return health
	case "docs":
		return docsUI
	case "docs.spec":
		return docsSpec
	default:
		return nil
	}
}

func health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

// CreateOrUpdate handles POST /api/programs.
func (h *Handler) CreateOrUpdate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	defer r.Body.Close()

	var req createRequest
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	if req.Text == "" && len(req.Parts) == 0 {
		writeError(w, http.StatusBadRequest, "provide 'text' and/or 'parts' with program details")
		return
	}
	now := time.Now
	if h.Now != nil {
		now = h.Now
	}
	date, err := program.DetermineDate(req.Date, req.Text, req.Parts, now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	existing, _, err := h.Store.ReadProgram(date)
	if err != nil {
		log.Printf("read existing program %s: %v", date, err)
		writeError(w, http.StatusInternalServerError, "could not read existing program")
		return
	}

	p, err := h.Extractor.Extract(r.Context(), date, req.Text, req.Parts, existing)
	if err != nil {
		var upstream *agent.UpstreamError
		if errors.As(err, &upstream) {
			writeError(w, http.StatusBadGateway, "program extraction failed: "+err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "program extraction failed: "+err.Error())
		return
	}
	p.Date = date

	path, created, merged, err := h.Store.Save(date, p)
	if err != nil {
		log.Printf("save program %s: %v", date, err)
		writeError(w, http.StatusInternalServerError, "could not save program")
		return
	}

	message := "updated existing program"
	status := http.StatusOK
	if created {
		message = "created new program from template"
		status = http.StatusCreated
	}
	writeJSON(w, status, createResponse{
		Date:      date,
		File:      path,
		JSONFile:  h.Store.JSONPath(date),
		Created:   created,
		Extracted: p,
		Program:   merged,
		Message:   message,
	})
}

// Get handles GET /api/programs/{date}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	date := r.PathValue("date")
	if err := program.ValidateDate(date); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	doc, exists, err := h.Store.Read(date)
	if err != nil {
		log.Printf("read program %s: %v", date, err)
		writeError(w, http.StatusInternalServerError, "could not read program")
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, fmt.Sprintf("no program for %s", date))
		return
	}
	writeJSON(w, http.StatusOK, getResponse{Date: date, File: h.Store.Path(date), Markdown: doc})
}

// GetData handles GET /api/programs/{date}/data.
func (h *Handler) GetData(w http.ResponseWriter, r *http.Request) {
	date := r.PathValue("date")
	if err := program.ValidateDate(date); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	p, exists, err := h.Store.ReadProgram(date)
	if err != nil {
		log.Printf("read program data %s: %v", date, err)
		writeError(w, http.StatusInternalServerError, "could not read program data")
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, fmt.Sprintf("no structured program data for %s", date))
		return
	}

	writeJSON(w, http.StatusOK, getProgramResponse{
		Date:     date,
		JSONFile: h.Store.JSONPath(date),
		Program:  p,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}

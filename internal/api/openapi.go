package api

import (
	"net/http"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Spec builds the OpenAPI document from the endpoint table and the Go request
// and response types. It is called on every /docs/openapi.json request, so the
// published document always matches the running application.
func Spec() map[string]any {
	paths := map[string]any{}

	for _, ep := range endpoints {
		op := map[string]any{
			"operationId": ep.OperationID,
			"summary":     ep.Summary,
		}
		if ep.Description != "" {
			op["description"] = ep.Description
		}

		if len(ep.Parameters) > 0 {
			params := make([]any, 0, len(ep.Parameters))
			for _, p := range ep.Parameters {
				item := map[string]any{
					"name":     p.Name,
					"in":       p.In,
					"required": p.Required,
					"schema":   p.Schema,
				}
				if p.Description != "" {
					item["description"] = p.Description
				}
				if p.Example != "" {
					item["example"] = p.Example
				}
				params = append(params, item)
			}
			op["parameters"] = params
		}

		if ep.Request != nil {
			media := map[string]any{"schema": schemaOf(ep.Request)}
			if ep.Example != nil {
				media["example"] = ep.Example
			}
			contentType := ep.RequestContentType
			if contentType == "" {
				contentType = "application/json"
			}
			op["requestBody"] = map[string]any{
				"required": true,
				"content":  map[string]any{contentType: media},
			}
		}

		responses := map[string]any{}
		for _, status := range ep.SuccessStatuses {
			response := map[string]any{"description": successDescription(status)}
			if ep.Response != nil {
				contentType := ep.ResponseContentType
				if contentType == "" {
					contentType = "application/json"
				}
				response["content"] = map[string]any{
					contentType: map[string]any{"schema": schemaOf(ep.Response)},
				}
			}
			responses[strconv.Itoa(status)] = response
		}
		for _, status := range ep.ErrorStatuses {
			responses[strconv.Itoa(status)] = map[string]any{
				"description": http.StatusText(status),
				"content": map[string]any{
					"application/json": map[string]any{"schema": schemaOf(errorResponse{})},
				},
			}
		}
		op["responses"] = responses
		if ep.Secured {
			op["security"] = []any{map[string]any{"ApiKeyAuth": []any{}}}
		}

		pathItem, ok := paths[ep.Path].(map[string]any)
		if !ok {
			pathItem = map[string]any{}
			paths[ep.Path] = pathItem
		}
		pathItem[strings.ToLower(ep.Method)] = op
	}

	return map[string]any{
		"openapi": "3.0.3",
		"info": map[string]any{
			"title":       "Sacrament Program API",
			"version":     "1.0.0",
			"description": "Fills dated sacrament meeting agendas from free-form text using an OpenRouter agent. The specification is generated from the running application's routes and Go types. All routes except /api/healthz and the documentation endpoints require an X-API-Key header.",
		},
		"servers": []any{map[string]any{"url": "/"}},
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"ApiKeyAuth": map[string]any{
					"type":        "apiKey",
					"in":          "header",
					"name":        "X-API-Key",
					"description": "API key configured in the server's API_KEY or UI_API_KEY environment variable.",
				},
			},
		},
		"paths": paths,
	}
}

func successDescription(status int) string {
	switch status {
	case http.StatusOK:
		return "Success"
	case http.StatusCreated:
		return "Program file created"
	default:
		return http.StatusText(status)
	}
}

// schemaOf turns a Go value into an OpenAPI/JSON schema using its json tags.
// Field descriptions come from optional `doc` tags.
func schemaOf(v any) map[string]any {
	if v == nil {
		return map[string]any{}
	}
	return schemaOfType(reflect.TypeOf(v), 0)
}

func schemaOfType(t reflect.Type, depth int) map[string]any {
	if depth > 12 {
		return map[string]any{}
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if t == reflect.TypeOf(time.Time{}) {
		return map[string]any{"type": "string", "format": "date-time"}
	}

	switch t.Kind() {
	case reflect.Struct:
		properties := map[string]any{}
		required := []string{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if f.PkgPath != "" { // unexported
				continue
			}
			name, opts := parseJSONTag(f.Tag.Get("json"))
			if name == "-" {
				continue
			}
			if name == "" {
				name = f.Name
			}
			fieldSchema := schemaOfType(f.Type, depth+1)
			if doc := f.Tag.Get("doc"); doc != "" {
				fieldSchema["description"] = doc
			}
			properties[name] = fieldSchema
			if !strings.Contains(opts, "omitempty") {
				required = append(required, name)
			}
		}
		out := map[string]any{"type": "object", "properties": properties}
		if len(required) > 0 {
			sort.Strings(required)
			out["required"] = required
		}
		return out

	case reflect.Slice, reflect.Array:
		return map[string]any{"type": "array", "items": schemaOfType(t.Elem(), depth+1)}

	case reflect.Map:
		return map[string]any{"type": "object", "additionalProperties": schemaOfType(t.Elem(), depth+1)}

	case reflect.String:
		return map[string]any{"type": "string"}

	case reflect.Bool:
		return map[string]any{"type": "boolean"}

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return map[string]any{"type": "integer"}

	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return map[string]any{"type": "integer", "minimum": 0}

	case reflect.Float32, reflect.Float64:
		return map[string]any{"type": "number"}

	default: // interfaces and anything else: unconstrained
		return map[string]any{}
	}
}

func parseJSONTag(tag string) (name, options string) {
	parts := strings.Split(tag, ",")
	return parts[0], strings.Join(parts[1:], ",")
}

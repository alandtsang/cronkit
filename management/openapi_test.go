package management

import (
	"encoding/json"
	"os"
	"testing"
)

func TestOpenAPIRoutes(t *testing.T) {
	data, err := os.ReadFile("openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		OpenAPI string
		Paths   map[string]map[string]json.RawMessage
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct{ path, method string }{
		{"/jobs", "get"}, {"/jobs/{name}", "get"}, {"/jobs/{name}", "patch"},
		{"/jobs/{name}/pause", "post"}, {"/jobs/{name}/resume", "post"}, {"/jobs/{name}/trigger", "post"},
		{"/jobs/{name}/executions", "get"}, {"/executions", "get"}, {"/executions/{id}", "get"},
		{"/instances", "get"}, {"/schedules/preview", "post"},
	} {
		if len(doc.Paths[r.path][r.method]) == 0 {
			t.Fatal(r)
		}
	}
	if doc.OpenAPI != "3.0.3" {
		t.Fatal(doc.OpenAPI)
	}
}

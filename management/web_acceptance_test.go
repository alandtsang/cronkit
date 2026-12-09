package management

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestEmbeddedBundle(t *testing.T) {
	index, err := webAssets.ReadFile("web/dist/index.html")
	if err != nil {
		t.Fatal(err)
	}
	refs := regexp.MustCompile(`(?:src|href)="(\./assets/[^"]+)"`).FindAllStringSubmatch(string(index), -1)
	js, css := false, false
	for _, ref := range refs {
		name := strings.TrimPrefix(ref[1], "./")
		if _, err := fs.Stat(webAssets, "web/dist/"+name); err != nil {
			t.Fatal(err)
		}
		js = js || strings.HasSuffix(name, ".js")
		css = css || strings.HasSuffix(name, ".css")
	}
	if !js || !css {
		t.Fatal("missing built JS or CSS")
	}
	for _, prefix := range []string{"/cron", "/internal/tools/cron"} {
		h, err := NewWebHandler(&fakeBackend{}, Options{Authenticate: auth(Viewer)})
		if err != nil {
			t.Fatal(err)
		}
		mux := http.NewServeMux()
		mux.Handle(prefix+"/", http.StripPrefix(prefix, h))
		for _, ref := range refs {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("GET", prefix+"/"+strings.TrimPrefix(ref[1], "./"), nil))
			if w.Code != 200 || w.Body.Len() == 0 || w.Header().Get("Content-Security-Policy") == "" {
				t.Fatal(ref, w.Code)
			}
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", prefix+"/api/v1/jobs", nil))
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Code)
		}
	}
}
func TestWebSecurityBoundary(t *testing.T) {
	for _, role := range []Role{Viewer, Operator, Admin} {
		h, err := NewWebHandler(&fakeBackend{}, Options{Authenticate: auth(role)})
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{"/../src/main.tsx", "/assets/../index.html", "/assets/", "/package.json", "/api/v1/jobs/a%2Fb"} {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			if w.Code != 404 && w.Code != 400 {
				t.Fatal(role, path, w.Code)
			}
		}
	}
}

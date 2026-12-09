package management

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWebMount(t *testing.T) {
	h, err := NewWebHandler(&fakeBackend{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/cron/", http.StripPrefix("/cron", h))
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/cron/", 200}, {"HEAD", "/cron/", 200}, {"GET", "/cron/api/v1/jobs", 401}, {"GET", "/cron/missing.js", 404}, {"POST", "/cron/", 405}, {"GET", "/cron/assets/", 404},
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.status {
			t.Fatalf("%s: %d %s", tc.path, w.Code, w.Body.String())
		}
		if w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatal("missing header")
		}
	}
}

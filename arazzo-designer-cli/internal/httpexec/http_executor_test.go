package httpexec

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wso2/arazzo-designer-cli/internal/telemetry"
)

// A path parameter is ONE path segment, so its value must be percent-encoded. Pasting it in raw let a
// value containing "/" or ".." rewrite the path and send the request to a different endpoint - and
// nothing reported it, because the request itself succeeded.
func TestPathParametersArePercentEncoded(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	cases := []struct {
		name  string
		value string
		want  string
	}{
		{"an ordinary id is untouched", "plain-123", "/users/plain-123/profile"},
		{"a slash stays inside the segment", "a/b", "/users/a%2Fb/profile"},
		{"a traversal cannot climb the path", "../admin", "/users/..%2Fadmin/profile"},
		{"a space is encoded", "a b", "/users/a%20b/profile"},
		{"a question mark cannot start a query", "a?b", "/users/a%3Fb/profile"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHTTPExecutor(&telemetry.NoopSink{}, false)
			if _, err := h.ExecuteRequest("GET", srv.URL+"/users/{id}/profile",
				map[string]interface{}{"path": map[string]interface{}{"id": tc.value}}, nil, "", ""); err != nil {
				t.Fatalf("request: %v", err)
			}
			if gotPath != tc.want {
				t.Errorf("id %q: server saw %q, want %q", tc.value, gotPath, tc.want)
			}
		})
	}
}

// Query parameters were never affected - they go through url.Values - and must stay that way.
func TestQueryParametersStillEncodedOnce(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("filter")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	h := NewHTTPExecutor(&telemetry.NoopSink{}, false)
	if _, err := h.ExecuteRequest("GET", srv.URL+"/search",
		map[string]interface{}{"query": map[string]interface{}{"filter": "a/b c"}}, nil, "", ""); err != nil {
		t.Fatalf("request: %v", err)
	}
	// The server decodes it back to exactly what was sent: encoded once on the way out, not twice.
	if gotQuery != "a/b c" {
		t.Errorf("query filter = %q, want %q", gotQuery, "a/b c")
	}
}

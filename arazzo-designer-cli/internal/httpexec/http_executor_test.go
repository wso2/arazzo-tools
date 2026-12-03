package httpexec

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/wso2/arazzo-designer-cli/internal/failure"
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

// A form body is a flat list of text pairs. An explicit null is a field with no value (`c=`), which
// is how a browser submits an empty input; leaving the key out of the payload is how you send no
// field at all. Ordinary values are unchanged.
func TestFormBodyEncodesNullAsAnEmptyField(t *testing.T) {
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	h := NewHTTPExecutor(&telemetry.NoopSink{}, false)
	if _, err := h.ExecuteRequest("POST", srv.URL+"/f", nil, map[string]interface{}{
		"contentType": "application/x-www-form-urlencoded",
		"payload":     map[string]interface{}{"a": true, "b": false, "c": nil, "d": 0, "e": "text"},
	}, "", ""); err != nil {
		t.Fatalf("request: %v", err)
	}

	form, err := url.ParseQuery(gotBody)
	if err != nil {
		t.Fatalf("the body is not a form: %v (%q)", err, gotBody)
	}
	for _, tc := range []struct{ field, want string }{
		{"a", "true"}, {"b", "false"}, {"c", ""}, {"d", "0"}, {"e", "text"},
	} {
		if got := form.Get(tc.field); got != tc.want {
			t.Errorf("field %q = %q, want %q (body: %q)", tc.field, got, tc.want, gotBody)
		}
	}
	// The null field must be PRESENT and empty, not dropped.
	if _, ok := form["c"]; !ok {
		t.Errorf("field \"c\" was dropped; a null is an empty field, not an absent one (body: %q)", gotBody)
	}
	if strings.Contains(gotBody, "nil") {
		t.Errorf("Go's nil notation reached the wire: %q", gotBody)
	}
}

// Nothing a form body cannot carry may be guessed at: an object or an array fails the step, naming
// the field, and no request is sent. The error is tagged document_invalid, because the fix is in the
// Arazzo document rather than in the network or the server.
func TestFormBodyRefusesObjectsAndArrays(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	for _, tc := range []struct {
		name    string
		payload map[string]interface{}
	}{
		{"an object", map[string]interface{}{"a": "1", "b": map[string]interface{}{"c": 2}}},
		{"an array", map[string]interface{}{"a": "1", "d": []interface{}{1, 2}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHTTPExecutor(&telemetry.NoopSink{}, false)
			_, err := h.ExecuteRequest("POST", srv.URL+"/f", nil, map[string]interface{}{
				"contentType": "application/x-www-form-urlencoded",
				"payload":     tc.payload,
			}, "", "")
			if err == nil {
				t.Fatal("expected the step to fail rather than send Go's debug notation")
			}
			if !strings.Contains(err.Error(), `"b"`) && !strings.Contains(err.Error(), `"d"`) {
				t.Errorf("the error must name the field, got: %v", err)
			}
			if failure.ClassOf(err) != failure.DocumentInvalid {
				t.Errorf("class = %q, want %q", failure.ClassOf(err), failure.DocumentInvalid)
			}
		})
	}
	if hits != 0 {
		t.Errorf("no request should have been sent, but the server was hit %d time(s)", hits)
	}
}

// The JSON branch carries the same payload correctly and must stay untouched by the form fix.
func TestJSONBodyStillCarriesObjectsAndNull(t *testing.T) {
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	h := NewHTTPExecutor(&telemetry.NoopSink{}, false)
	if _, err := h.ExecuteRequest("POST", srv.URL+"/j", nil, map[string]interface{}{
		"contentType": "application/json",
		"payload":     map[string]interface{}{"b": map[string]interface{}{"c": 2}, "c": nil},
	}, "", ""); err != nil {
		t.Fatalf("request: %v", err)
	}
	for _, want := range []string{`"b":{"c":2}`, `"c":null`} {
		if !strings.Contains(gotBody, want) {
			t.Errorf("JSON body %q is missing %s", gotBody, want)
		}
	}
}

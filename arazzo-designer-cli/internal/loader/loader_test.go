package loader

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/wso2/arazzo-designer-cli/internal/models"
)

const sampleOpenAPI = `openapi: 3.0.0
info:
  title: Sample API
paths: {}
`

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func assertLoaded(t *testing.T, sources map[string]interface{}, name string) {
	t.Helper()
	spec, ok := sources[name].(map[string]interface{})
	if !ok {
		t.Fatalf("source %q not loaded as a map: %#v", name, sources[name])
	}
	if spec["openapi"] != "3.0.0" {
		t.Errorf("source %q has unexpected content: %#v", name, spec)
	}
}

// $self absent: relative source resolves against the Arazzo file's directory (v1.0.x behavior).
func TestLoadSources_NoSelf_Local(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "api.yaml"), sampleOpenAPI)

	doc := &models.ArazzoDoc{
		SourceDescriptions: []models.SourceDescription{{Name: "api", URL: "./api.yaml", Type: "openapi"}},
	}
	sources, err := LoadSourceDescriptions(doc, filepath.Join(dir, "root.arazzo.yaml"))
	if err != nil {
		t.Fatalf("LoadSourceDescriptions: %v", err)
	}
	assertLoaded(t, sources, "api")
}

// $self relative: base directory shifts to $self's location, and sources resolve from there.
func TestLoadSources_RelativeSelf_Local(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "sub", "api.yaml"), sampleOpenAPI)

	doc := &models.ArazzoDoc{
		Self:               "sub/root.arazzo.yaml",
		SourceDescriptions: []models.SourceDescription{{Name: "api", URL: "./api.yaml", Type: "openapi"}},
	}
	sources, err := LoadSourceDescriptions(doc, filepath.Join(dir, "root.arazzo.yaml"))
	if err != nil {
		t.Fatalf("LoadSourceDescriptions: %v", err)
	}
	assertLoaded(t, sources, "api")
}

// $self absolute (remote): a relative source URL resolves to a remote URL and is fetched.
// Two sources resolving to the same target are loaded only once (identity over location).
func TestLoadSources_RemoteSelf_AndDedup(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wf/api.yaml" {
			atomic.AddInt32(&hits, 1)
			w.Header().Set("Content-Type", "application/yaml")
			_, _ = w.Write([]byte(sampleOpenAPI))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	doc := &models.ArazzoDoc{
		Self: srv.URL + "/wf/root.arazzo.yaml",
		SourceDescriptions: []models.SourceDescription{
			{Name: "api", URL: "./api.yaml", Type: "openapi"},
			{Name: "apiDup", URL: "./api.yaml", Type: "openapi"},
		},
	}
	// arazzoPath is irrelevant because $self is absolute.
	sources, err := LoadSourceDescriptions(doc, "ignored.arazzo.yaml")
	if err != nil {
		t.Fatalf("LoadSourceDescriptions: %v", err)
	}
	assertLoaded(t, sources, "api")
	assertLoaded(t, sources, "apiDup")
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Errorf("expected the remote spec to be fetched once (dedup), got %d hits", got)
	}
	// _source_url must be the RESOLVED absolute URL (not the raw "./api.yaml"), so that
	// downstream relative server-URL resolution still has a usable absolute base.
	wantSourceURL := srv.URL + "/wf/api.yaml"
	if got := sources["api"].(map[string]interface{})["_source_url"]; got != wantSourceURL {
		t.Errorf("_source_url = %v, want resolved %q", got, wantSourceURL)
	}
}

// Backward compatibility: an absolute remote source URL is fetched as-is regardless of $self.
func TestLoadSources_AbsoluteRemoteSource(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write([]byte(sampleOpenAPI))
	}))
	defer srv.Close()

	doc := &models.ArazzoDoc{
		SourceDescriptions: []models.SourceDescription{{Name: "api", URL: srv.URL + "/api.yaml", Type: "openapi"}},
	}
	sources, err := LoadSourceDescriptions(doc, filepath.Join(t.TempDir(), "root.arazzo.yaml"))
	if err != nil {
		t.Fatalf("LoadSourceDescriptions: %v", err)
	}
	assertLoaded(t, sources, "api")
}

const sampleArazzoYAML = `# a comment header, which is legal YAML and not JSON
arazzo: 1.1.0
info:
  title: t
  version: "1"
sourceDescriptions: []
workflows:
  - workflowId: w
    steps: []
`

const sampleArazzoJSON = `{"arazzo":"1.1.0","info":{"title":"t","version":"1"},
  "sourceDescriptions":[],"workflows":[{"workflowId":"w","steps":[]}]}`

// A YAML flow mapping: it opens with '{' like JSON, but its keys are unquoted, so it is not JSON.
const sampleArazzoFlowYAML = `{arazzo: 1.1.0, info: {title: t, version: "1"}, ` +
	`sourceDescriptions: [], workflows: [{workflowId: w, steps: []}]}`

// An Arazzo document may be YAML or JSON, and the spec identifies it by its `arazzo` field rather
// than its file name. A known extension still decides outright; anything else - `*.arazzo`, or no
// extension at all - is read from the content. Before this, a YAML file named `workflow.arazzo` went
// to the JSON parser and was rejected for "invalid character '#'", blaming the document.
func TestLoadArazzoDocChoosesFormatByNameThenContent(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name    string
		file    string
		content string
	}{
		{"yaml by extension", "flow.arazzo.yaml", sampleArazzoYAML},
		{"yml by extension", "flow.arazzo.yml", sampleArazzoYAML},
		{"json by extension", "flow.arazzo.json", sampleArazzoJSON},
		{"yaml content in a .arazzo file", "flow.arazzo", sampleArazzoYAML},
		{"json content in a .arazzo file", "other.arazzo", sampleArazzoJSON},
		{"yaml content with no extension", "flow", sampleArazzoYAML},
		{"json content with no extension", "other", sampleArazzoJSON},
		{"json content behind an unrelated extension", "flow.txt", sampleArazzoJSON},
		// Opens with '{' but is YAML: the first character alone would send it to the wrong parser.
		{"yaml flow style in a .arazzo file", "flow-style.arazzo", sampleArazzoFlowYAML},
		{"yaml flow style with no extension", "flow-style", sampleArazzoFlowYAML},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.file)
			writeFile(t, path, tc.content)

			doc, err := LoadArazzoDoc(path)
			if err != nil {
				t.Fatalf("LoadArazzoDoc: %v", err)
			}
			if doc.Arazzo != "1.1.0" || len(doc.Workflows) != 1 {
				t.Errorf("document did not load: arazzo=%q workflows=%d", doc.Arazzo, len(doc.Workflows))
			}

			raw, err := LoadArazzoDocRaw(path)
			if err != nil {
				t.Fatalf("LoadArazzoDocRaw: %v", err)
			}
			if raw["arazzo"] != "1.1.0" {
				t.Errorf("raw document did not load: %#v", raw["arazzo"])
			}
		})
	}
}

// A file that really is malformed must still say so, in terms of the format it was read as.
func TestLoadArazzoDocReportsTheFormatItTried(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		name, file, content, want string
	}{
		{"broken json keeps its json error", "bad.json", `{"arazzo": `, "JSON"},
		{"broken yaml keeps its yaml error", "bad.yaml", "arazzo: 1.1.0\n  bad: [", "YAML"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.file)
			writeFile(t, path, tc.content)
			_, err := LoadArazzoDoc(path)
			if err == nil {
				t.Fatal("expected a parse error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error should name the format it tried (%s), got: %v", tc.want, err)
			}
		})
	}
}

// Source descriptions are loaded by the same rule, so a spec named `catalog.openapi` works too.
func TestSourceDescriptionsFollowTheSameRule(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "catalog.openapi"), sampleOpenAPI)
	writeFile(t, filepath.Join(dir, "flow.arazzo"), `arazzo: 1.1.0
info:
  title: t
  version: "1"
sourceDescriptions:
  - name: catalog
    url: ./catalog.openapi
    type: openapi
workflows:
  - workflowId: w
    steps: []
`)
	doc, err := LoadArazzoDoc(filepath.Join(dir, "flow.arazzo"))
	if err != nil {
		t.Fatalf("LoadArazzoDoc: %v", err)
	}
	sources, err := LoadSourceDescriptions(doc, filepath.Join(dir, "flow.arazzo"))
	if err != nil {
		t.Fatalf("LoadSourceDescriptions: %v", err)
	}
	assertLoaded(t, sources, "catalog")
}

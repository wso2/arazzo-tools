// Package loader handles loading Arazzo documents and OpenAPI source descriptions.
package loader

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wso2/arazzo-designer-cli/internal/models"
	"gopkg.in/yaml.v3"
)

var remoteHTTPClient = &http.Client{Timeout: 30 * time.Second}

// specFormat is one of the two forms an Arazzo document or a source description may take.
type specFormat string

const (
	formatYAML specFormat = "YAML"
	formatJSON specFormat = "JSON"
)

// formatOf decides how a file should be parsed. A known extension answers outright; anything else -
// a document named `*.arazzo`, or with no extension at all - is decided by its first meaningful
// character, because a JSON document can only begin with '{' or '['.
//
// The name alone must not decide: the spec identifies an Arazzo document by its `arazzo` field
// (v1.1.0 5.8.1.1), and both YAML and JSON are allowed. Trusting the extension meant a perfectly
// good YAML file called `workflow.arazzo` was handed to the JSON parser and rejected with a message
// about JSON syntax - blaming the document for a decision this code got wrong.
func formatOf(path string, data []byte) specFormat {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".yaml", ".yml":
		return formatYAML
	case ".json":
		return formatJSON
	}
	for _, b := range bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")) { // a UTF-8 BOM is not content
		switch b {
		case ' ', '\t', '\r', '\n':
			continue
		case '{', '[':
			// A hint, not proof: a YAML flow mapping also begins with '{', and `{arazzo: 1.1.0}` is
			// valid YAML but not JSON, because its keys are unquoted. So take the JSON branch only
			// when the bytes really are JSON. json.Valid reads without writing, so there is no
			// half-filled destination to undo when it says no.
			if json.Valid(data) {
				return formatJSON
			}
			return formatYAML
		default:
			return formatYAML
		}
	}
	return formatYAML // empty: let the YAML parser report it
}

// decodeSpec parses data into dest, choosing the format with formatOf. It returns that format so the
// caller can word its error and, for YAML, normalize the maps it produces.
func decodeSpec(path string, data []byte, dest interface{}) (specFormat, error) {
	format := formatOf(path, data)
	if format == formatJSON {
		return format, json.Unmarshal(data, dest)
	}
	return format, yaml.Unmarshal(data, dest)
}

// LoadArazzoDoc loads and parses an Arazzo YAML/JSON document from a file path.
func LoadArazzoDoc(arazzoPath string) (*models.ArazzoDoc, error) {
	data, err := os.ReadFile(arazzoPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read arazzo file %s: %w", arazzoPath, err)
	}

	var doc models.ArazzoDoc
	format, err := decodeSpec(arazzoPath, data, &doc)
	if err != nil {
		return nil, fmt.Errorf("failed to parse %s arazzo file: %w", format, err)
	}

	return &doc, nil
}

// LoadArazzoDocRaw loads an Arazzo document as a raw map for dynamic evaluation.
// This is used by the runner and evaluator which need arbitrary path navigation.
func LoadArazzoDocRaw(arazzoPath string) (map[string]interface{}, error) {
	data, err := os.ReadFile(arazzoPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read arazzo file %s: %w", arazzoPath, err)
	}

	var raw map[string]interface{}
	format, err := decodeSpec(arazzoPath, data, &raw)
	if err != nil {
		return nil, fmt.Errorf("failed to parse %s arazzo file: %w", format, err)
	}
	if format == formatYAML {
		raw = normalizeYAML(raw).(map[string]interface{})
	}

	return raw, nil
}

// LoadSourceDescriptions loads all referenced OpenAPI/AsyncAPI source descriptions.
// Returns a map from source name to the parsed spec (as map[string]interface{}).
//
// v1.1.0: relative source URLs are resolved against the document's base URI (spec §5.5).
// The base URI is derived from the optional `$self` field: when `$self` is absent the
// retrieval location (the Arazzo file's path) is the base, preserving v1.0.x behavior.
// The whole Arazzo document has already been parsed by LoadArazzoDoc before this runs
// (spec §5.5.1: parse the entire document before resolving any reference).
func LoadSourceDescriptions(doc *models.ArazzoDoc, arazzoPath string) (map[string]interface{}, error) {
	sources := make(map[string]interface{})

	baseURI := ResolveBaseURI(doc.Self, arazzoPath)

	// cache maps a resolved target location to its parsed spec so that two source
	// descriptions resolving to the same document are loaded only once (identity over location).
	cache := make(map[string]interface{})

	for _, src := range doc.SourceDescriptions {
		if src.Name == "" || src.URL == "" {
			continue
		}

		target, isRemote := ResolveSourceLocation(baseURI, src.URL)
		if spec, ok := cache[target]; ok {
			sources[src.Name] = spec
			continue
		}

		var spec interface{}
		var err error
		if isRemote {
			spec, err = loadRemoteSpec(target)
		} else {
			// Local loading is anchored at the base document's directory. When the base URI is a
			// remote URL (absolute $self), it has no meaningful local directory, so fall back to
			// the Arazzo file's own directory.
			baseDir := filepath.Dir(baseURI)
			if IsRemoteURL(baseURI) {
				baseDir = filepath.Dir(arazzoPath)
			}
			spec, err = loadLocalSpec(src.URL, baseDir)
		}

		if err != nil {
			return nil, fmt.Errorf("error loading source description %s: %w", src.Name, err)
		}

		// Store the RESOLVED source location for relative server-URL resolution. Using the resolved
		// target (not the raw src.URL) means that when an absolute remote $self turns a relative
		// source into a remote URL, server resolution still has a usable absolute base.
		// For local sources the target is a file path (non-http), which downstream ignores — same
		// effective behavior as before.
		if specMap, ok := spec.(map[string]interface{}); ok {
			specMap["_source_url"] = target
		}

		cache[target] = spec
		sources[src.Name] = spec
	}

	return sources, nil
}

// loadLocalSpec loads an OpenAPI spec from a local file path.
func loadLocalSpec(specURL, baseDir string) (interface{}, error) {
	// Try candidate paths
	candidates := []string{
		filepath.Join(baseDir, specURL),
		specURL,
	}

	// Also try absolute path
	if filepath.IsAbs(specURL) {
		candidates = append([]string{specURL}, candidates...)
	}

	for _, path := range candidates {
		absPath, err := filepath.Abs(path)
		if err != nil {
			continue
		}
		if _, err := os.Stat(absPath); err == nil {
			return loadSpecFile(absPath)
		}
	}

	return nil, fmt.Errorf("could not find source file: %s (tried from base: %s)", specURL, baseDir)
}

// loadSpecFile reads a YAML/JSON file and returns it as a generic map.
func loadSpecFile(path string) (interface{}, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read file %s: %w", path, err)
	}

	var result interface{}
	format, err := decodeSpec(path, data, &result)
	if err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", format, err)
	}
	if format == formatYAML {
		return normalizeYAML(result), nil
	}
	return result, nil
}

// loadRemoteSpec fetches a remote OpenAPI spec.
func loadRemoteSpec(url string) (interface{}, error) {
	resp, err := remoteHTTPClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch remote spec %s: %w", url, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body from %s: %w", url, err)
	}

	contentType := resp.Header.Get("Content-Type")
	if strings.Contains(contentType, "yaml") || strings.Contains(contentType, "yml") {
		var result interface{}
		if err := yaml.Unmarshal(data, &result); err != nil {
			return nil, fmt.Errorf("failed to parse remote YAML: %w", err)
		}
		return normalizeYAML(result), nil
	}

	var result interface{}
	if err := json.Unmarshal(data, &result); err != nil {
		// Maybe it's YAML with wrong content type
		var yamlResult interface{}
		if yamlErr := yaml.Unmarshal(data, &yamlResult); yamlErr == nil {
			return normalizeYAML(yamlResult), nil
		}
		return nil, fmt.Errorf("failed to parse remote spec: %w", err)
	}
	return result, nil
}

// normalizeYAML converts YAML's map[interface{}]interface{} to map[string]interface{}
// so it can be used uniformly with JSON-style maps.
func normalizeYAML(v interface{}) interface{} {
	switch val := v.(type) {
	case map[interface{}]interface{}:
		m := make(map[string]interface{})
		for k, v := range val {
			m[fmt.Sprintf("%v", k)] = normalizeYAML(v)
		}
		return m
	case map[string]interface{}:
		m := make(map[string]interface{})
		for k, v := range val {
			m[k] = normalizeYAML(v)
		}
		return m
	case []interface{}:
		for i, v := range val {
			val[i] = normalizeYAML(v)
		}
		return val
	default:
		return v
	}
}

// LoadOpenAPIFile loads a single OpenAPI spec from a local path.
func LoadOpenAPIFile(openAPIPath string) (map[string]interface{}, error) {
	result, err := loadSpecFile(openAPIPath)
	if err != nil {
		return nil, err
	}
	m, ok := result.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("OpenAPI spec is not a valid object: %s", openAPIPath)
	}
	return m, nil
}

// GetMap safely extracts a map from an interface{}.
func GetMap(v interface{}) map[string]interface{} {
	if m, ok := v.(map[string]interface{}); ok {
		return m
	}
	return nil
}

// GetSlice safely extracts a slice from an interface{}.
func GetSlice(v interface{}) []interface{} {
	if s, ok := v.([]interface{}); ok {
		return s
	}
	return nil
}

// GetString safely extracts a string from an interface{}.
func GetString(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// GetFloat safely extracts a float64 from an interface{}.
func GetFloat(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}

// GetInt safely extracts an int from an interface{}.
func GetInt(v interface{}) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}

// GetBool safely extracts a bool from an interface{}.
func GetBool(v interface{}) (bool, bool) {
	if b, ok := v.(bool); ok {
		return b, true
	}
	return false, false
}

package executor

import (
	"os"
	"path/filepath"
	"testing"
)

// splitSources writes the AsyncAPI document and the file it references, the way split AsyncAPI
// definitions are written, and returns the loaded document with the base URI the loader records.
func splitSources(t *testing.T, ref string) map[string]interface{} {
	t.Helper()
	dir := t.TempDir()
	docPath := filepath.Join(dir, "orders.asyncapi.yaml")
	messages := `UserSignedUp:
  contentType: text/plain
  correlationId:
    location: $message.header#/correlationId
  payload:
    type: string
`
	if err := os.WriteFile(filepath.Join(dir, "messages.yaml"), []byte(messages), 0o644); err != nil {
		t.Fatal(err)
	}
	spec := map[string]interface{}{
		"asyncapi":    "3.0.0",
		"_source_url": docPath,
		"channels": map[string]interface{}{
			"userSignedUp": map[string]interface{}{
				"address":  "user/signedup",
				"messages": map[string]interface{}{"UserSignedUp": map[string]interface{}{"$ref": ref}},
			},
		},
	}
	return map[string]interface{}{"orderBus": spec}
}

func TestDeclaredContentTypeThroughLocalRef(t *testing.T) {
	sources := splitSources(t, "#/components/messages/UserSignedUp")
	spec := sources["orderBus"].(map[string]interface{})
	spec["components"] = map[string]interface{}{
		"messages": map[string]interface{}{
			"UserSignedUp": map[string]interface{}{
				"contentType":   "text/plain",
				"correlationId": map[string]interface{}{"location": "$message.header#/correlationId"},
			},
		},
	}
	info := NewAsyncFinder(sources).FindChannelByPath("orderBus#/channels/userSignedUp")
	if info == nil {
		t.Fatal("expected to resolve the channel")
	}
	if got := info.DeclaredContentType(); got != "text/plain" {
		t.Errorf("local $ref: contentType = %q, want text/plain", got)
	}
	if got := info.DeclaredCorrelationLocations(); len(got) != 1 {
		t.Errorf("local $ref: correlation locations = %v, want one", got)
	}
}

func TestDeclaredContentTypeThroughExternalRef(t *testing.T) {
	info := NewAsyncFinder(splitSources(t, "./messages.yaml#/UserSignedUp")).FindChannelByPath("orderBus#/channels/userSignedUp")
	if info == nil {
		t.Fatal("expected to resolve the channel")
	}
	if got := info.DeclaredContentType(); got != "text/plain" {
		t.Errorf("external $ref: contentType = %q, want text/plain", got)
	}
	if got := info.DeclaredCorrelationLocations(); len(got) != 1 {
		t.Errorf("external $ref: correlation locations = %v, want one", got)
	}
}

func TestUnresolvedExternalRefIsReported(t *testing.T) {
	info := NewAsyncFinder(splitSources(t, "./missing.yaml#/UserSignedUp")).FindChannelByPath("orderBus#/channels/userSignedUp")
	if info == nil {
		t.Fatal("expected to resolve the channel")
	}
	if got := info.DeclaredContentType(); got != "" {
		t.Errorf("unresolved $ref: contentType = %q, want empty", got)
	}
	refs := info.UnresolvedRefs()
	if len(refs) != 1 || refs[0] != "./missing.yaml#/UserSignedUp" {
		t.Errorf("unresolved refs = %v, want the one reference", refs)
	}
}

// asyncapi_finder.go resolves AsyncAPI (3.x) channels and operations referenced by v1.1.0 Arazzo
// steps — via `channelPath` (source#<json-pointer-to-channel>) or an AsyncAPI `operationId`
// (bare or scoped `$sourceDescriptions.<name>.<operationId>`). This is Phase 8 "model resolution":
// it lets the tooling UNDERSTAND an async target (channel, address, action, message). It does NOT
// send or receive anything — that is the Phase 9+ adapter runtime.
package executor

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/wso2/arazzo-designer-cli/internal/evaluator"
	"gopkg.in/yaml.v3"
)

// AsyncInfo describes a resolved AsyncAPI target for a step.
type AsyncInfo struct {
	Source         string                 // source description name (e.g. "orderBus")
	ChannelKey     string                 // the channel's key under `channels:` (e.g. "orders")
	ChannelAddress string                 // the channel's `address` (broker-side name, e.g. "orders/new")
	Channel        map[string]interface{} // the channel object
	OperationID    string                 // the operation key (when resolved via operationId)
	// unresolvedRefs holds the `$ref`s met while reading this target that could not be followed.
	// See UnresolvedRefs.
	unresolvedRefs []string
	Operation      map[string]interface{} // the operation object (when resolved via operationId)
	Action         string                 // the operation's declared action ("send"/"receive"), if known

	// Doc is the AsyncAPI document the target was resolved in. Resolution does not end at the channel:
	// a channel's messages are commonly `$ref`s into `components`, and the document root carries
	// `defaultContentType` — both need the whole document, not just the channel object.
	Doc map[string]interface{}
}

// Wired into execution as of Phase 9: async_executor.go resolves each async step through
// FindChannelByPath / FindOperationByID, enforces that a `channelPath` step declares an `action`, and
// prefers the AsyncAPI operation's action (warning) when a step contradicts it.

// AsyncFinder resolves AsyncAPI channels/operations in the loaded source descriptions.
type AsyncFinder struct {
	SourceDescriptions map[string]interface{}
}

// NewAsyncFinder creates an AsyncFinder over the loaded source descriptions.
func NewAsyncFinder(sourceDescs map[string]interface{}) *AsyncFinder {
	return &AsyncFinder{SourceDescriptions: sourceDescs}
}

// FindChannelByPath resolves a step `channelPath` of the form "<sourceRef>#<jsonPointer>" (spec
// §5.8.5), e.g. "orderBus#/channels/orders". The part before '#' names the source description (a
// bare name or a "$sourceDescriptions.<name>.url" expression); the JSON Pointer after '#' must point
// at a channel object.
func (af *AsyncFinder) FindChannelByPath(channelPath string) *AsyncInfo {
	hash := strings.Index(channelPath, "#")
	if hash < 0 {
		return nil
	}
	sourceRef := resolveSourceDescriptionRef(strings.Trim(channelPath[:hash], "{}"))
	pointer := channelPath[hash+1:]
	if strings.TrimSpace(pointer) == "" {
		return nil // an empty fragment would resolve to the whole document, not a channel
	}

	name, spec := af.findSource(sourceRef)
	if spec == nil {
		return nil
	}
	channel := toMap(evaluator.ResolveJSONPointer(spec, pointer))
	if channel == nil {
		return nil
	}
	info := &AsyncInfo{
		Source:     name,
		Channel:    channel,
		ChannelKey: lastPointerSegment(pointer),
		Doc:        spec,
	}
	if addr, ok := channel["address"].(string); ok {
		info.ChannelAddress = addr
	}
	return info
}

// FindOperationByPath resolves a step `operationPath` of the form "<sourceRef>#<jsonPointer>" (spec
// §5.8.5) to an AsyncAPI operation — the third targeting form, alongside `channelPath` and
// `operationId`.
//
// It returns nil for an OpenAPI operationPath so that a REST step falls through to the HTTP path
// unharmed. The test is the operation's `action`: AsyncAPI 3.0 makes it REQUIRED on an Operation
// Object, and an OpenAPI operation has no such field — the same distinction FindOperationByID gets
// for free from AsyncAPI operations living under `operations` rather than `paths`.
func (af *AsyncFinder) FindOperationByPath(operationPath string) *AsyncInfo {
	hash := strings.Index(operationPath, "#")
	if hash < 0 {
		return nil
	}
	sourceRef := resolveSourceDescriptionRef(strings.Trim(operationPath[:hash], "{}"))
	pointer := operationPath[hash+1:]
	if strings.TrimSpace(pointer) == "" {
		return nil // an empty fragment would resolve to the whole document, not an operation
	}

	name, spec := af.findSource(sourceRef)
	if spec == nil {
		return nil
	}
	op := toMap(evaluator.ResolveJSONPointer(spec, pointer))
	if op == nil {
		return nil
	}
	action, _ := op["action"].(string)
	if strings.TrimSpace(action) == "" {
		return nil // not an AsyncAPI operation
	}

	info := &AsyncInfo{
		Source:      name,
		OperationID: lastPointerSegment(pointer),
		Operation:   op,
		Action:      strings.TrimSpace(action),
		Doc:         spec,
	}
	attachOperationChannel(info, spec, op)
	return info
}

// FindOperationByID resolves an AsyncAPI operationId — bare ("placeOrder") or scoped
// ("$sourceDescriptions.<name>.placeOrder") — to its operation object, then follows the operation's
// channel `$ref` to fill in the channel details.
func (af *AsyncFinder) FindOperationByID(operationID string) *AsyncInfo {
	if name, opID, ok := parseQualifiedOperationID(operationID); ok {
		return af.findOperationInSource(name, opID)
	}
	// A bare operationId must resolve to exactly ONE declared source. Ranging over the map directly
	// would pick an arbitrary match (Go randomizes map iteration), so an ambiguous id could resolve
	// differently between runs. Sources are visited in a stable order and an ambiguous id resolves to
	// nothing — the spec already requires the scoped form once several non-arazzo sources exist.
	names := make([]string, 0, len(af.SourceDescriptions))
	for name := range af.SourceDescriptions {
		names = append(names, name)
	}
	sort.Strings(names)

	var found *AsyncInfo
	for _, name := range names {
		info := af.findOperationInSource(name, operationID)
		if info == nil {
			continue
		}
		if found != nil {
			return nil // ambiguous: the same operationId exists in more than one declared source
		}
		found = info
	}
	return found
}

// findOperationInSource looks up an operation by id in one AsyncAPI source (operations are a map
// keyed by operation id in AsyncAPI 3.x) and resolves its channel reference.
func (af *AsyncFinder) findOperationInSource(sourceName, opID string) *AsyncInfo {
	spec := toMap(af.SourceDescriptions[sourceName])
	if spec == nil {
		return nil
	}
	ops := toMap(spec["operations"])
	if ops == nil {
		return nil
	}
	op := toMap(ops[opID])
	if op == nil {
		return nil
	}
	info := &AsyncInfo{Source: sourceName, OperationID: opID, Operation: op, Doc: spec}
	if action, ok := op["action"].(string); ok {
		info.Action = action
	}
	attachOperationChannel(info, spec, op)
	return info
}

// attachOperationChannel follows an operation's channel `$ref` (e.g. "#/channels/orders") to the
// channel object and records it on the info, so an operation-targeted step reaches exactly the same
// channel details a `channelPath` step addresses directly.
func attachOperationChannel(info *AsyncInfo, spec, op map[string]interface{}) {
	ch := toMap(op["channel"])
	if ch == nil {
		return
	}
	ref, ok := ch["$ref"].(string)
	if !ok || !strings.HasPrefix(ref, "#") {
		return
	}
	pointer := strings.TrimPrefix(ref, "#")
	chObj := toMap(evaluator.ResolveJSONPointer(spec, pointer))
	if chObj == nil {
		return
	}
	info.Channel = chObj
	info.ChannelKey = lastPointerSegment(pointer)
	if addr, ok := chObj["address"].(string); ok {
		info.ChannelAddress = addr
	}
}

// resolveLocalRef follows a local "$ref" ("#/components/messages/alert") to the object it names,
// through the same JSON Pointer resolver used for channels and operations. Anything else — no $ref, an
// external/URL ref, or a ref that doesn't resolve — is returned unchanged, so a caller can always read
// the object it already has.
func resolveLocalRef(doc, obj map[string]interface{}) map[string]interface{} {
	resolved, _ := resolveRef(doc, obj)
	return resolved
}

// resolveRef follows a `$ref` and reports the reference it could not follow, if any.
//
// A local reference ("#/components/messages/x") is resolved in the document itself. An external one
// ("./messages.yaml#/UserSignedUp", "../shared/msgs.yaml#/Order", "https://example.com/m.yaml#/Order")
// names another document and a pointer inside it, which is how AsyncAPI definitions are split across
// files. The other document is read relative to the referring document's own location, which the
// loader records on every source document as `_source_url`.
//
// When a reference cannot be followed the object is returned unchanged and the reference is returned
// as the second value, so a caller can say the reference was not resolved rather than report the
// content it names as absent.
func resolveRef(doc, obj map[string]interface{}) (map[string]interface{}, string) {
	ref, ok := obj["$ref"].(string)
	if !ok || ref == "" {
		return obj, ""
	}
	if strings.HasPrefix(ref, "#") {
		if resolved := toMap(evaluator.ResolveJSONPointer(doc, strings.TrimPrefix(ref, "#"))); resolved != nil {
			return resolved, ""
		}
		return obj, ref
	}
	target, pointer := splitExternalRef(ref)
	if target == "" {
		return obj, ref
	}
	external, ok := loadReferencedDocument(doc, target)
	if !ok {
		return obj, ref
	}
	if pointer == "" {
		return external, ""
	}
	if resolved := toMap(evaluator.ResolveJSONPointer(external, pointer)); resolved != nil {
		return resolved, ""
	}
	return obj, ref
}

// splitExternalRef splits "./messages.yaml#/UserSignedUp" into its document and its JSON Pointer.
func splitExternalRef(ref string) (string, string) {
	target, pointer, _ := strings.Cut(ref, "#")
	if target == "" {
		return "", ""
	}
	return target, pointer
}

// loadReferencedDocument reads the document an external `$ref` names: from disk relative to the
// referring document, or over HTTP when the reference is an absolute URL.
func loadReferencedDocument(doc map[string]interface{}, target string) (map[string]interface{}, bool) {
	var data []byte
	var err error
	switch {
	case strings.HasPrefix(target, "http://"), strings.HasPrefix(target, "https://"):
		client := &http.Client{Timeout: 30 * time.Second}
		var resp *http.Response
		if resp, err = client.Get(target); err != nil {
			return nil, false
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, false
		}
		if data, err = io.ReadAll(resp.Body); err != nil {
			return nil, false
		}
	default:
		base, _ := doc["_source_url"].(string)
		path := target
		if base != "" && !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
			path = filepath.Join(filepath.Dir(base), target)
		}
		if data, err = os.ReadFile(path); err != nil {
			return nil, false
		}
	}
	var parsed interface{}
	if err := yaml.Unmarshal(data, &parsed); err != nil {
		return nil, false
	}
	loaded := toMap(parsed)
	if loaded == nil {
		return nil, false
	}
	return loaded, true
}

// DeclaredContentType returns the content type the AsyncAPI document declares for this target, or ""
// when it declares none. It is the "targeted operation" half of the Arazzo rule for a request body's
// contentType: "If omitted then refer to Content-Type specified at the targeted operation to
// understand serialization requirements" (Arazzo §5.8.14.1).
//
// Within the AsyncAPI document the lookup follows that spec's own precedence: a message's own
// `contentType` first, then the document's root `defaultContentType` ("When omitted, the value MUST
// be the one specified on the defaultContentType field", AsyncAPI 3.0 Message Object).
//
// A channel's messages may be written inline or as `$ref`s into `components.messages` — the idiomatic
// form in a real document — so each is dereferenced before its contentType is read. Messages are
// visited in sorted key order so a channel carrying several message definitions resolves the same way
// on every run (Go randomizes map iteration).
func (info *AsyncInfo) DeclaredContentType() string {
	if types := info.DeclaredContentTypes(); len(types) > 0 {
		return types[0]
	}
	return ""
}

// DeclaredContentTypes returns every DISTINCT format the AsyncAPI document declares for this target's
// channel, in sorted-message-key order. Usually one; more than one means the channel carries messages
// of different formats and the document alone cannot say which one a given step sends.
//
// A channel's messages may be written inline or as `$ref`s into `components.messages` — the idiomatic
// form in a real document — so each is dereferenced before its contentType is read. When no message
// declares one, the document's root `defaultContentType` applies ("When omitted, the value MUST be the
// one specified on the defaultContentType field", AsyncAPI 3.0 Message Object) and is returned as the
// single entry. Empty when the document declares nothing at all.
func (info *AsyncInfo) DeclaredContentTypes() []string {
	if info == nil {
		return nil
	}
	messages := toMap(info.Channel["messages"])
	names := make([]string, 0, len(messages))
	for name := range messages {
		names = append(names, name)
	}
	sort.Strings(names)

	var types []string
	for _, name := range names {
		message, unresolved := resolveRef(info.Doc, toMap(messages[name]))
		info.recordUnresolved(unresolved)
		ct, ok := message["contentType"].(string)
		ct = strings.TrimSpace(ct)
		if !ok || ct == "" || containsMediaType(types, ct) {
			continue
		}
		types = append(types, ct)
	}
	if len(types) > 0 {
		return types
	}
	if defaultContentType, _ := info.Doc["defaultContentType"].(string); strings.TrimSpace(defaultContentType) != "" {
		return []string{strings.TrimSpace(defaultContentType)}
	}
	return nil
}

// containsMediaType reports whether types already holds this wire format. Compared with sameMediaType
// so two spellings of one format ("application/json" and "application/vnd.order+json") count once —
// they select the same serializer, so the channel is not carrying two formats.
func containsMediaType(types []string, contentType string) bool {
	for _, t := range types {
		if sameMediaType(t, contentType) {
			return true
		}
	}
	return false
}

// DeclaredCorrelationLocations returns every DISTINCT place the AsyncAPI document says this channel's
// correlation id lives, in sorted-message-key order.
//
// AsyncAPI 3.0 lets a Message Object carry a Correlation ID Object naming that place as a runtime
// expression — `correlationId: {location: "$message.header#/correlationId"}`. That declaration is the
// contract between publisher and subscriber, and honouring it is what stops a receive from matching an
// id that merely happens to appear somewhere unrelated in another message (an id of "42" otherwise
// matches a body containing "see ticket 42").
//
// BOTH the message and the Correlation ID Object may be `$ref`s (`#/components/messages/x`,
// `#/components/correlationIds/y`) — the idiomatic form in a real document — so each is dereferenced
// before `location` is read. A channel carrying several message kinds may declare several locations,
// each kind knowing where its own id lives; all are returned, because an arriving message is one of
// those kinds and the matcher must check wherever that kind keeps it.
//
// Empty when the document declares nothing, which is the caller's signal to fall back to searching the
// whole message.
func (info *AsyncInfo) DeclaredCorrelationLocations() []string {
	if info == nil {
		return nil
	}
	messages := toMap(info.Channel["messages"])
	names := make([]string, 0, len(messages))
	for name := range messages {
		names = append(names, name)
	}
	sort.Strings(names)

	var locations []string
	for _, name := range names {
		message, unresolved := resolveRef(info.Doc, toMap(messages[name]))
		info.recordUnresolved(unresolved)
		correlation, unresolved := resolveRef(info.Doc, toMap(message["correlationId"]))
		info.recordUnresolved(unresolved)
		location, _ := correlation["location"].(string)
		location = strings.TrimSpace(location)
		if location == "" || containsExact(locations, location) {
			continue
		}
		locations = append(locations, location)
	}
	return locations
}

// UnresolvedRefs lists the `$ref`s met while reading this target that could not be followed, in the
// order they were first met. A caller that falls back because the channel declares no contentType or
// no correlationId location can say whether the document does not declare one or whether the
// declaration sits behind a reference that could not be read - reporting the second as the first is
// the false negative this list exists to prevent.
func (info *AsyncInfo) UnresolvedRefs() []string {
	if info == nil {
		return nil
	}
	return append([]string(nil), info.unresolvedRefs...)
}

// recordUnresolved adds ref to the unresolved list, once.
func (info *AsyncInfo) recordUnresolved(ref string) {
	if ref == "" || info == nil {
		return
	}
	for _, seen := range info.unresolvedRefs {
		if seen == ref {
			return
		}
	}
	info.unresolvedRefs = append(info.unresolvedRefs, ref)
}

// containsExact reports whether values already holds s. Unlike containsMediaType there is no
// normalization: a correlation location is a JSON Pointer expression, where every character is
// significant and two spellings are two different places.
func containsExact(values []string, s string) bool {
	for _, v := range values {
		if v == s {
			return true
		}
	}
	return false
}

// ActionMismatch reports whether a step's declared `action` contradicts the resolved operation's
// action. Returns ("", false) when there's nothing to compare (no operation action or no step
// action). When both are present and differ, it returns the operation's action (which WINS per the
// Phase-8/9 decision) and true. Detection only — enforcement/warning happens at the Phase 9 runtime.
func (info *AsyncInfo) ActionMismatch(stepAction string) (operationAction string, mismatch bool) {
	if info == nil || info.Action == "" || stepAction == "" {
		return "", false
	}
	if info.Action != stepAction {
		return info.Action, true
	}
	return "", false
}

// findSource resolves a source name to its spec (exact name match, then a partial-name fallback that
// mirrors OperationFinder.findSourceDescription).
func (af *AsyncFinder) findSource(ref string) (string, map[string]interface{}) {
	if descRaw, ok := af.SourceDescriptions[ref]; ok {
		return ref, toMap(descRaw)
	}
	// Fallback for refs that name a source indirectly (e.g. by url). Visited in a stable order so the
	// result can't vary between runs when more than one name matches (Go randomizes map iteration).
	names := make([]string, 0, len(af.SourceDescriptions))
	for name := range af.SourceDescriptions {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if strings.Contains(name, ref) || strings.HasSuffix(ref, name) || strings.Contains(ref, name) {
			return name, toMap(af.SourceDescriptions[name])
		}
	}
	return "", nil
}

// lastPointerSegment returns the final segment of a JSON Pointer ("/channels/orders" -> "orders"),
// decoded per RFC 6901 §3 so an escaped key resolves to its real name ("/channels/orders~1new" ->
// "orders/new"). "~1" must be decoded before "~0" so that "~01" yields "~1", not "/".
func lastPointerSegment(pointer string) string {
	pointer = strings.TrimPrefix(pointer, "/")
	if pointer == "" {
		return ""
	}
	segs := strings.Split(pointer, "/")
	last := segs[len(segs)-1]
	return strings.ReplaceAll(strings.ReplaceAll(last, "~1", "/"), "~0", "~")
}

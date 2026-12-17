package validator

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arazzo/lsp/parser"
)

// diagnose parses content and runs the full validation pipeline (schema validation +
// unknown-field detection), returning all diagnostics.
func diagnose(t *testing.T, content string) []ValidationError {
	t.Helper()
	doc, err := parser.NewParser().Parse(content)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	v := NewValidator()
	errs := v.Validate(doc)
	errs = append(errs, v.ValidateUnknownFields(content)...)
	return errs
}

func has(errs []ValidationError, severity, substr string) bool {
	for _, e := range errs {
		if e.Severity == severity && strings.Contains(e.Message, substr) {
			return true
		}
	}
	return false
}

func countErrors(errs []ValidationError) int {
	n := 0
	for _, e := range errs {
		if e.Severity == "error" {
			n++
		}
	}
	return n
}

func dump(errs []ValidationError) string {
	var b strings.Builder
	for _, e := range errs {
		b.WriteString("\n  [" + e.Severity + "] " + e.Message)
	}
	return b.String()
}

// docWith wraps a steps body (lines indented to 6 spaces under "steps:") into a complete,
// otherwise-valid v1.1.0 document. If sources is empty an OpenAPI source named "api" is used.
func docWith(sources, steps string) string {
	if sources == "" {
		sources = "  - name: api\n    url: ./api.yaml\n    type: openapi\n"
	}
	return `arazzo: "1.1.0"
info:
  title: Test
  version: "1.0.0"
sourceDescriptions:
` + sources + `workflows:
  - workflowId: wf
    steps:
` + steps
}

// ---- Phase 1: version & document shape ----

func TestVersions(t *testing.T) {
	for _, v := range []string{"1.0.0", "1.0.1", "1.1.0"} {
		content := strings.Replace(docWith("", "      - stepId: s1\n        operationId: op\n"), `arazzo: "1.1.0"`, `arazzo: "`+v+`"`, 1)
		errs := diagnose(t, content)
		if countErrors(errs) != 0 {
			t.Errorf("version %s should be valid, got:%s", v, dump(errs))
		}
	}
}

func TestInvalidVersion(t *testing.T) {
	content := strings.Replace(docWith("", "      - stepId: s1\n        operationId: op\n"), `arazzo: "1.1.0"`, `arazzo: "2.0.0"`, 1)
	errs := diagnose(t, content)
	if !has(errs, "error", "Invalid arazzo version") {
		t.Errorf("expected invalid version error, got:%s", dump(errs))
	}
}

func TestMissingArazzo(t *testing.T) {
	content := `info:
  title: T
  version: "1.0.0"
sourceDescriptions:
  - name: api
    url: ./api.yaml
workflows:
  - workflowId: wf
    steps:
      - stepId: s1
        operationId: op
`
	errs := diagnose(t, content)
	if !has(errs, "error", "Missing required field 'arazzo'") {
		t.Errorf("expected missing arazzo error, got:%s", dump(errs))
	}
}

// ---- Phase 2: target selector mutual exclusivity ----

func TestTargetSelector(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr string // "" means no error expected
	}{
		{"none", "      - stepId: s1\n", "Must have one of"},
		{"single", "      - stepId: s1\n        operationId: op\n", ""},
		{"two", "      - stepId: s1\n        operationId: op\n        channelPath: bus#/c\n", "Can only have one of"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sources := "  - name: bus\n    url: ./bus.yaml\n    type: asyncapi\n"
			errs := diagnose(t, docWith(sources, tc.body))
			if tc.wantErr == "" {
				if countErrors(errs) != 0 {
					t.Errorf("expected no errors, got:%s", dump(errs))
				}
			} else if !has(errs, "error", tc.wantErr) {
				t.Errorf("expected %q, got:%s", tc.wantErr, dump(errs))
			}
		})
	}
}

// ---- Phase 2: AsyncAPI step fields ----

func TestActionEnumAndChannel(t *testing.T) {
	bus := "  - name: bus\n    url: ./bus.yaml\n    type: asyncapi\n"

	// invalid action value
	errs := diagnose(t, docWith(bus, "      - stepId: s1\n        channelPath: bus#/c\n        action: publish\n"))
	if !has(errs, "error", "Invalid action") {
		t.Errorf("expected invalid action error, got:%s", dump(errs))
	}

	// action without channelPath -> warning
	errs = diagnose(t, docWith("", "      - stepId: s1\n        operationId: op\n        action: send\n"))
	if !has(errs, "warning", "'action' is only applicable to AsyncAPI") {
		t.Errorf("expected action-without-channelPath warning, got:%s", dump(errs))
	}

	// channelPath bad format
	errs = diagnose(t, docWith(bus, "      - stepId: s1\n        channelPath: nohashhere\n"))
	if !has(errs, "error", "channelPath' must be in the format") {
		t.Errorf("expected channelPath format error, got:%s", dump(errs))
	}

	// channelPath referencing a non-asyncapi source
	errs = diagnose(t, docWith("", "      - stepId: s1\n        channelPath: api#/c\n"))
	if !has(errs, "error", "must be 'asyncapi'") {
		t.Errorf("expected channelPath non-asyncapi error, got:%s", dump(errs))
	}
}

// `type` is optional on a Source Description Object, so a channelPath into a source that omits it
// must not be reported as a type violation.
func TestChannelPathAllowsUntypedSource(t *testing.T) {
	untyped := "  - name: bus\n    url: ./bus.yaml\n"
	errs := diagnose(t, docWith(untyped, "      - stepId: s1\n        channelPath: bus#/channels/orders\n        action: send\n"))
	if has(errs, "error", "must be 'asyncapi'") {
		t.Errorf("a source without a declared type should not trigger the type error, got:%s", dump(errs))
	}
}

// Whether a step is AsyncAPI depends on the SOURCE it targets, not on which targeting field it
// used: a REST step uses operationId/operationPath, and an AsyncAPI step may use any of
// operationId/operationPath/channelPath. So `action` and `correlationId` must not be reported as
// misplaced merely because the step has no `channelPath`.
func TestAsyncFieldsAllowedOnOperationTargets(t *testing.T) {
	bus := "  - name: orderBus\n    url: ./order-events.asyncapi.yaml\n    type: asyncapi\n"
	api := "  - name: api\n    url: ./api.yaml\n    type: openapi\n"

	asyncSteps := []struct{ label, sources, step string }{
		{"bare operationId + correlationId", bus,
			"      - stepId: await\n        operationId: consumeOrder\n        correlationId: \"OP-1\"\n"},
		{"scoped operationId + action", bus + api,
			"      - stepId: emit\n        operationId: $sourceDescriptions.orderBus.placeOrder\n        action: send\n"},
		{"operationPath + action", bus + api,
			"      - stepId: emit\n        operationPath: orderBus#/operations/placeOrder\n        action: send\n"},
		{"operationPath + correlationId", bus + api,
			"      - stepId: await\n        operationPath: orderBus#/operations/consumeOrder\n        correlationId: \"OP-1\"\n"},
	}
	for _, c := range asyncSteps {
		errs := diagnose(t, docWith(c.sources, c.step))
		if has(errs, "warning", "only applicable to AsyncAPI") || has(errs, "warning", "only meaningful on AsyncAPI") {
			t.Errorf("%s: a step targeting an AsyncAPI source must not be flagged, got:%s", c.label, dump(errs))
		}
	}

	// A step targeting an OpenAPI source is still flagged — the check must not become a no-op.
	errs := diagnose(t, docWith(api, "      - stepId: rest\n        operationId: $sourceDescriptions.api.getThing\n        correlationId: \"X\"\n"))
	if !has(errs, "warning", "only meaningful on AsyncAPI") {
		t.Errorf("correlationId on an OpenAPI-targeting step should still warn, got:%s", dump(errs))
	}
	errs = diagnose(t, docWith(api, "      - stepId: rest\n        operationId: getThing\n        action: send\n"))
	if !has(errs, "warning", "only applicable to AsyncAPI") {
		t.Errorf("action in a document with no AsyncAPI source should still warn, got:%s", dump(errs))
	}
}

// A `$steps.<id>` reference in a parameter distinguishes two cases: a step that does not exist is
// always an error, while a step declared LATER is only usually wrong — a `goto` can run it first,
// so declaration order is not execution order. The latter must not be a hard error.
func TestStepsReferenceOrdering(t *testing.T) {
	api := "  - name: api\n    url: ./api.yaml\n    type: openapi\n"

	// Earlier step: always fine.
	errs := diagnose(t, docWith(api,
		"      - stepId: a\n        operationId: opA\n"+
			"      - stepId: b\n        operationId: opB\n        parameters:\n          - name: p\n            in: query\n            value: $steps.a.outputs.id\n"))
	if has(errs, "error", "Referenced step") || has(errs, "warning", "Referenced step") {
		t.Errorf("a reference to an earlier step must be clean, got:%s", dump(errs))
	}

	// Non-existent step: error.
	errs = diagnose(t, docWith(api,
		"      - stepId: a\n        operationId: opA\n        parameters:\n          - name: p\n            in: query\n            value: $steps.ghost.outputs.id\n"))
	if !has(errs, "error", "does not exist in this workflow") {
		t.Errorf("a reference to a non-existent step should be an error, got:%s", dump(errs))
	}

	// Later step: warning, not error — reachable via a backward goto.
	errs = diagnose(t, docWith(api,
		"      - stepId: a\n        operationId: opA\n        parameters:\n          - name: p\n            in: query\n            value: $steps.b.outputs.id\n"+
			"      - stepId: b\n        operationId: opB\n"))
	if !has(errs, "warning", "is declared after this step") {
		t.Errorf("a reference to a later step should warn, got:%s", dump(errs))
	}
	if has(errs, "error", "Referenced step") {
		t.Errorf("a reference to a later step must not be a hard error, got:%s", dump(errs))
	}
}

// A receive with no correlationId is legal but takes whatever is next on the channel, so it is
// surfaced while authoring. Only an explicitly declared 'action: receive' is flagged — a step whose
// direction lives in the AsyncAPI operation cannot be classified without reading that document.
func TestReceiveWithoutCorrelationIdWarns(t *testing.T) {
	bus := "  - name: bus\n    url: ./bus.yaml\n    type: asyncapi\n"

	errs := diagnose(t, docWith(bus, "      - stepId: r\n        channelPath: bus#/channels/orders\n        action: receive\n"))
	if !has(errs, "warning", "no 'correlationId'") {
		t.Errorf("a receive without correlationId should warn, got:%s", dump(errs))
	}

	// With a correlationId: no warning.
	errs = diagnose(t, docWith(bus, "      - stepId: r\n        channelPath: bus#/channels/orders\n        action: receive\n        correlationId: $inputs.token\n"))
	if has(errs, "warning", "no 'correlationId'") {
		t.Errorf("a receive WITH correlationId must not warn, got:%s", dump(errs))
	}

	// A send never needs one.
	errs = diagnose(t, docWith(bus, "      - stepId: s\n        channelPath: bus#/channels/orders\n        action: send\n"))
	if has(errs, "warning", "no 'correlationId'") {
		t.Errorf("a send step must not be asked for a correlationId, got:%s", dump(errs))
	}

	// Direction from the AsyncAPI operation (no 'action' declared) is not classifiable here.
	errs = diagnose(t, docWith(bus, "      - stepId: r\n        operationId: consumeOrder\n"))
	if has(errs, "warning", "no 'correlationId'") {
		t.Errorf("a step with no declared action must not be guessed at, got:%s", dump(errs))
	}
}

// diagnoseWithActions validates content with a step-action resolver wired in, standing in for the
// LSP server's operation index. actions maps an operationId/operationPath to the action its AsyncAPI
// operation declares.
func diagnoseWithActions(t *testing.T, content string, actions map[string]string) []ValidationError {
	t.Helper()
	doc, err := parser.NewParser().Parse(content)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	v := NewValidator().WithStepActionResolver(func(step *parser.Step) (string, bool) {
		key := step.OperationID
		if key == "" {
			key = step.OperationPath
		}
		a, ok := actions[key]
		return a, ok
	})
	return v.Validate(doc)
}

// With the operation index wired in, the direction of an operationId/operationPath step becomes
// known, which enables the two checks that previously could not fire on that (spec-preferred) form.
func TestResolvedAsyncActionEnablesChecks(t *testing.T) {
	bus := "  - name: bus\n    url: ./bus.yaml\n    type: asyncapi\n"

	// A receive identified only by its operation, with no correlationId -> now warns.
	errs := diagnoseWithActions(t,
		docWith(bus, "      - stepId: await\n        operationId: consumeOrder\n"),
		map[string]string{"consumeOrder": "receive"})
	if !has(errs, "warning", "no 'correlationId'") {
		t.Errorf("a resolved receive without correlationId should warn, got:%s", dump(errs))
	}

	// Same step WITH a correlationId -> clean.
	errs = diagnoseWithActions(t,
		docWith(bus, "      - stepId: await\n        operationId: consumeOrder\n        correlationId: $inputs.token\n"),
		map[string]string{"consumeOrder": "receive"})
	if has(errs, "warning", "no 'correlationId'") {
		t.Errorf("a resolved receive WITH correlationId must not warn, got:%s", dump(errs))
	}

	// A send identified only by its operation must never be asked for a correlationId.
	errs = diagnoseWithActions(t,
		docWith(bus, "      - stepId: emit\n        operationId: placeOrder\n"),
		map[string]string{"placeOrder": "send"})
	if has(errs, "warning", "no 'correlationId'") {
		t.Errorf("a resolved send must not be asked for a correlationId, got:%s", dump(errs))
	}

	// The step contradicts the operation -> the runtime silently prefers the operation, so warn.
	errs = diagnoseWithActions(t,
		docWith(bus, "      - stepId: emit\n        operationId: placeOrder\n        action: receive\n"),
		map[string]string{"placeOrder": "send"})
	if !has(errs, "warning", "but the referenced AsyncAPI operation declares 'send'") {
		t.Errorf("an action/operation mismatch should warn, got:%s", dump(errs))
	}

	// Agreeing action -> no mismatch warning.
	errs = diagnoseWithActions(t,
		docWith(bus, "      - stepId: emit\n        operationId: placeOrder\n        action: send\n"),
		map[string]string{"placeOrder": "send"})
	if has(errs, "warning", "the referenced AsyncAPI operation declares") {
		t.Errorf("a matching action must not warn, got:%s", dump(errs))
	}

	// Unresolvable operation -> both checks stay quiet rather than guessing.
	errs = diagnoseWithActions(t,
		docWith(bus, "      - stepId: x\n        operationId: unknownOp\n        action: send\n"),
		map[string]string{})
	if has(errs, "warning", "the referenced AsyncAPI operation declares") || has(errs, "warning", "no 'correlationId'") {
		t.Errorf("an unresolvable operation must not trigger direction checks, got:%s", dump(errs))
	}
}

func TestChannelPathRequiresAction(t *testing.T) {
	bus := "  - name: bus\n    url: ./bus.yaml\n    type: asyncapi\n"
	// channelPath present but no action -> error (direction undefined)
	errs := diagnose(t, docWith(bus, "      - stepId: s1\n        channelPath: bus#/channels/c\n"))
	if !has(errs, "error", "must also specify 'action'") {
		t.Errorf("expected channelPath-without-action error, got:%s", dump(errs))
	}
	// channelPath WITH action -> no such error
	errs = diagnose(t, docWith(bus, "      - stepId: s1\n        channelPath: bus#/channels/c\n        action: send\n"))
	if has(errs, "error", "must also specify 'action'") {
		t.Errorf("channelPath with action should not trigger the error, got:%s", dump(errs))
	}
}

// ---- step target references: both source-reference spellings, all three targeting fields ----

// The spec REQUIRES a runtime expression to identify the source document in channelPath /
// operationPath ("{$sourceDescriptions.<name>.url}#..."), while a bare source name is the common
// shorthand. Both must resolve to the same source and neither may be reported as unknown.
func TestSourceRefFormsAccepted(t *testing.T) {
	bus := "  - name: bus\n    url: ./bus.yaml\n    type: asyncapi\n"
	api := "  - name: api\n    url: ./api.yaml\n    type: openapi\n"

	channelPaths := []string{
		"bus#/channels/orders",
		"'{$sourceDescriptions.bus.url}#/channels/orders'",
	}
	for _, cp := range channelPaths {
		errs := diagnose(t, docWith(bus, "      - stepId: s1\n        channelPath: "+cp+"\n        action: send\n"))
		if has(errs, "warning", "unknown source description") {
			t.Errorf("channelPath %s must resolve to the declared source, got:%s", cp, dump(errs))
		}
		if has(errs, "error", "must be in the format") {
			t.Errorf("channelPath %s should be a valid format, got:%s", cp, dump(errs))
		}
	}

	operationPaths := []string{
		"api#/paths/~1products/get",
		"'{$sourceDescriptions.api.url}#/paths/~1products/get'",
	}
	for _, op := range operationPaths {
		errs := diagnose(t, docWith(api, "      - stepId: s1\n        operationPath: "+op+"\n"))
		if has(errs, "warning", "unknown source description") {
			t.Errorf("operationPath %s must resolve to the declared source, got:%s", op, dump(errs))
		}
		if has(errs, "error", "must be in the format") {
			t.Errorf("operationPath %s should be a valid format, got:%s", op, dump(errs))
		}
	}

	// Scoped operationId naming a declared source is fine.
	errs := diagnose(t, docWith(api, "      - stepId: s1\n        operationId: $sourceDescriptions.api.getProducts\n"))
	if has(errs, "warning", "unknown source description") {
		t.Errorf("scoped operationId must resolve to the declared source, got:%s", dump(errs))
	}
}

// Each targeting field must report a source description that was never declared.
func TestUnknownSourceReported(t *testing.T) {
	bus := "  - name: bus\n    url: ./bus.yaml\n    type: asyncapi\n"
	api := "  - name: api\n    url: ./api.yaml\n    type: openapi\n"

	errs := diagnose(t, docWith(bus, "      - stepId: s1\n        channelPath: ghost#/channels/orders\n        action: send\n"))
	if !has(errs, "warning", "'channelPath' references unknown source description 'ghost'") {
		t.Errorf("expected unknown-source warning for channelPath, got:%s", dump(errs))
	}

	errs = diagnose(t, docWith(api, "      - stepId: s1\n        operationPath: ghost#/paths/~1p/get\n"))
	if !has(errs, "warning", "'operationPath' references unknown source description 'ghost'") {
		t.Errorf("expected unknown-source warning for operationPath, got:%s", dump(errs))
	}

	errs = diagnose(t, docWith(api, "      - stepId: s1\n        operationId: $sourceDescriptions.ghost.getProducts\n"))
	if !has(errs, "warning", "'operationId' references unknown source description 'ghost'") {
		t.Errorf("expected unknown-source warning for scoped operationId, got:%s", dump(errs))
	}
}

func TestOperationPathValidation(t *testing.T) {
	api := "  - name: api\n    url: ./api.yaml\n    type: openapi\n"

	// missing '#' -> format error
	errs := diagnose(t, docWith(api, "      - stepId: s1\n        operationPath: nohashhere\n"))
	if !has(errs, "error", "'operationPath' must be in the format") {
		t.Errorf("expected operationPath format error, got:%s", dump(errs))
	}

	// an arazzo source describes workflows, not operations
	arazzo := "  - name: other\n    url: ./other.arazzo.yaml\n    type: arazzo\n"
	errs = diagnose(t, docWith(arazzo, "      - stepId: s1\n        operationPath: other#/workflows/wf\n"))
	if !has(errs, "error", "use 'workflowId' to target an Arazzo workflow") {
		t.Errorf("expected arazzo-source operationPath error, got:%s", dump(errs))
	}

	// operationPath into an AsyncAPI operation is allowed (spec says "an operation", not "a REST one")
	bus := "  - name: bus\n    url: ./bus.yaml\n    type: asyncapi\n"
	errs = diagnose(t, docWith(bus, "      - stepId: s1\n        operationPath: bus#/operations/placeOrder\n"))
	if countErrors(errs) != 0 {
		t.Errorf("operationPath into an AsyncAPI operation should be valid, got:%s", dump(errs))
	}
}

func TestMalformedOperationIdExpression(t *testing.T) {
	api := "  - name: api\n    url: ./api.yaml\n    type: openapi\n"
	// a '$' expression that isn't the scoped form is malformed
	errs := diagnose(t, docWith(api, "      - stepId: s1\n        operationId: $sourceDescriptions.api\n"))
	if !has(errs, "error", "must be '$sourceDescriptions.<name>.<operationId>'") {
		t.Errorf("expected malformed operationId expression error, got:%s", dump(errs))
	}
	// a bare operationId is always fine (resolved across sources at runtime)
	errs = diagnose(t, docWith(api, "      - stepId: s1\n        operationId: getProducts\n"))
	if countErrors(errs) != 0 {
		t.Errorf("bare operationId should be valid, got:%s", dump(errs))
	}
}

func TestTimeout(t *testing.T) {
	errs := diagnose(t, docWith("", "      - stepId: s1\n        operationId: op\n        timeout: -5\n"))
	if !has(errs, "error", "'timeout' must be a non-negative integer") {
		t.Errorf("expected timeout error, got:%s", dump(errs))
	}
}

func TestCorrelationId(t *testing.T) {
	bus := "  - name: bus\n    url: ./bus.yaml\n    type: asyncapi\n"

	// correlationId without channelPath -> warning
	errs := diagnose(t, docWith("", "      - stepId: s1\n        operationId: op\n        correlationId: $message.payload.id\n"))
	if !has(errs, "warning", "only meaningful on AsyncAPI steps") {
		t.Errorf("expected correlationId-without-channelPath warning, got:%s", dump(errs))
	}

	// correlationId on a send step -> warning (only applicable to receive)
	errs = diagnose(t, docWith(bus, "      - stepId: s1\n        channelPath: bus#/c\n        action: send\n        correlationId: $message.payload.id\n"))
	if !has(errs, "warning", "action 'receive'") {
		t.Errorf("expected correlationId-requires-receive warning, got:%s", dump(errs))
	}

	// correlationId on a receive step -> ok
	errs = diagnose(t, docWith(bus, "      - stepId: s1\n        channelPath: bus#/c\n        action: receive\n        correlationId: $message.payload.id\n        successCriteria:\n          - condition: $message.payload.id == 1\n"))
	if has(errs, "warning", "correlationId") {
		t.Errorf("receive step with correlationId should not warn, got:%s", dump(errs))
	}
}

// ---- Phase 2: dependsOn ----

func TestDependsOn(t *testing.T) {
	twoSteps := func(dep string) string {
		return "      - stepId: first\n        operationId: op1\n      - stepId: second\n        operationId: op2\n        dependsOn:\n          - " + dep + "\n"
	}
	cases := []struct {
		name    string
		dep     string
		wantErr string
	}{
		{"bare-existing", "first", ""},
		{"bare-missing", "nope", "unknown step 'nope'"},
		{"self", "second", "must not reference the step itself"},
		// docWith's only workflow is `wf`, so this names the step's OWN workflow. That is a warning,
		// not an error - checked in TestCrossWorkflowDependsOnNeedsWorkflowDependency.
		{"cross-workflow-same-workflow", "$workflows.wf.steps.first", ""},
		{"cross-workflow-bad-wf", "$workflows.ghost.steps.first", "unknown workflow 'ghost'"},
		{"external-form", "$sourceDescriptions.ext.otherWf.steps.s9", ""},
		{"bad-expr", "$nonsense.foo", "invalid dependsOn reference"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := diagnose(t, docWith("", twoSteps(tc.dep)))
			if tc.wantErr == "" {
				if countErrors(errs) != 0 {
					t.Errorf("expected no errors, got:%s", dump(errs))
				}
			} else if !has(errs, "error", tc.wantErr) {
				t.Errorf("expected %q, got:%s", tc.wantErr, dump(errs))
			}
		})
	}
}

// A step dependency on another workflow's step is only a gate - it never runs that workflow. The
// runner records the other workflow's steps only when the enclosing workflow lists it DIRECTLY in its
// own dependsOn, so without that entry the step fails on every run.
func TestCrossWorkflowDependsOnNeedsWorkflowDependency(t *testing.T) {
	doc := func(consumerDeps string) string {
		return `arazzo: "1.1.0"
info:
  title: Test
  version: "1.0.0"
sourceDescriptions:
  - name: api
    url: ./api.yaml
    type: openapi
workflows:
  - workflowId: provider
    steps:
      - stepId: provide
        operationId: op1
  - workflowId: middle
    dependsOn:
      - provider
    steps:
      - stepId: pass
        operationId: op2
  - workflowId: consumer
` + consumerDeps + `    steps:
      - stepId: consume
        operationId: op3
        dependsOn:
          - "$workflows.provider.steps.provide"
`
	}
	const missing = "is not in workflow 'consumer''s dependsOn"

	// Listed directly -> fine.
	if errs := diagnose(t, doc("    dependsOn:\n      - provider\n")); has(errs, "warning", missing) {
		t.Errorf("provider is a workflow dependency, so the step dependency can be met, got:%s", dump(errs))
	}

	// Not listed at all -> a warning on the step, naming the fix. A warning, not an error: the spec
	// does not require the listing itself.
	errs := diagnose(t, doc(""))
	if !has(errs, "warning", missing) {
		t.Errorf("expected a warning for the missing workflow dependency, got:%s", dump(errs))
	}
	if !has(errs, "warning", "Add 'provider' to the dependsOn of workflow 'consumer'") {
		t.Errorf("the warning should say how to fix it, got:%s", dump(errs))
	}
	if has(errs, "error", missing) {
		t.Errorf("this must be a warning, not an error, got:%s", dump(errs))
	}

	// Only reachable through another dependency (consumer -> middle -> provider) -> still a warning:
	// the runner records only the direct dependency's steps.
	if errs := diagnose(t, doc("    dependsOn:\n      - middle\n")); !has(errs, "warning", missing) {
		t.Errorf("a dependency of a dependency is not recorded for this workflow, got:%s", dump(errs))
	}

	// The `$workflows.` form naming the step's own workflow -> a warning pointing at the bare stepId.
	same := docWith("", "      - stepId: first\n        operationId: op1\n      - stepId: second\n        operationId: op2\n        dependsOn:\n          - $workflows.wf.steps.first\n")
	if errs := diagnose(t, same); !has(errs, "warning", "Use the bare stepId 'first'") {
		t.Errorf("a $workflows reference to the step's own workflow should point at the bare stepId, got:%s", dump(errs))
	}
}

func TestDependsOnCycle(t *testing.T) {
	// a -> b -> a is a local cycle with no resolvable order.
	cyc := "      - stepId: a\n        operationId: op1\n        dependsOn:\n          - b\n" +
		"      - stepId: b\n        operationId: op2\n        dependsOn:\n          - a\n"
	if errs := diagnose(t, docWith("", cyc)); !has(errs, "error", "circular dependsOn") {
		t.Errorf("expected a circular dependsOn error, got:%s", dump(errs))
	}

	// a -> b (b defined later) is a forward, non-cyclic dependency — must NOT be flagged as a cycle.
	acyclic := "      - stepId: a\n        operationId: op1\n        dependsOn:\n          - b\n" +
		"      - stepId: b\n        operationId: op2\n"
	if errs := diagnose(t, docWith("", acyclic)); has(errs, "error", "circular dependsOn") {
		t.Errorf("acyclic forward dependency should not report a cycle, got:%s", dump(errs))
	}
}

func TestWorkflowDependsOnCycle(t *testing.T) {
	// threeWf builds a document with workflows A, B, C, each given the dependsOn line in depA/depB/depC
	// (an empty string omits dependsOn for that workflow).
	threeWf := func(depA, depB, depC string) string {
		wf := func(id, dep string) string {
			s := "  - workflowId: " + id + "\n"
			if dep != "" {
				s += "    dependsOn:\n      - " + dep + "\n"
			}
			return s + "    steps:\n      - stepId: s_" + id + "\n        operationId: op\n"
		}
		return `arazzo: "1.1.0"
info:
  title: Test
  version: "1.0.0"
sourceDescriptions:
  - name: api
    url: ./api.yaml
    type: openapi
workflows:
` + wf("A", depA) + wf("B", depB) + wf("C", depC)
	}

	// A -> B, B -> A: direct two-workflow cycle.
	if errs := diagnose(t, threeWf("B", "A", "")); !has(errs, "error", "circular dependsOn") {
		t.Errorf("expected a circular workflow dependsOn error (A<->B), got:%s", dump(errs))
	}

	// A -> B -> C -> A: three-workflow cycle.
	if errs := diagnose(t, threeWf("B", "C", "A")); !has(errs, "error", "circular dependsOn") {
		t.Errorf("expected a circular workflow dependsOn error (A->B->C->A), got:%s", dump(errs))
	}

	// A -> A: self-cycle.
	if errs := diagnose(t, threeWf("A", "", "")); !has(errs, "error", "circular dependsOn") {
		t.Errorf("expected a self-cycle workflow dependsOn error, got:%s", dump(errs))
	}

	// A -> B, B -> C, C -> (nothing): acyclic chain — must NOT be flagged.
	if errs := diagnose(t, threeWf("B", "C", "")); has(errs, "error", "circular dependsOn") {
		t.Errorf("acyclic workflow chain should not report a cycle, got:%s", dump(errs))
	}
}

// ---- Phase 2: successCriteria, parameters, actions ----

func TestEmptySuccessCriteria(t *testing.T) {
	errs := diagnose(t, docWith("", "      - stepId: s1\n        operationId: op\n        successCriteria: []\n"))
	if !has(errs, "error", "'successCriteria' is defined but empty") {
		t.Errorf("expected empty successCriteria error, got:%s", dump(errs))
	}
}

func TestParameterInEnum(t *testing.T) {
	// querystring is valid (v1.1.0)
	errs := diagnose(t, docWith("", "      - stepId: s1\n        operationId: op\n        parameters:\n          - name: q\n            in: querystring\n            value: x\n"))
	if countErrors(errs) != 0 {
		t.Errorf("querystring should be valid, got:%s", dump(errs))
	}
	// bogus in value
	errs = diagnose(t, docWith("", "      - stepId: s1\n        operationId: op\n        parameters:\n          - name: q\n            in: body\n            value: x\n"))
	if !has(errs, "error", "invalid 'in' value 'body'") {
		t.Errorf("expected invalid in error, got:%s", dump(errs))
	}
}

func TestActionParameters(t *testing.T) {
	// action params with 'in' -> error
	body := "      - stepId: s1\n        operationId: op\n        onSuccess:\n          - name: go\n            type: goto\n            workflowId: wf\n            parameters:\n              - name: p\n                in: query\n                value: x\n"
	errs := diagnose(t, docWith("", body))
	if !has(errs, "error", "'in' field MUST NOT be used") {
		t.Errorf("expected action-param in error, got:%s", dump(errs))
	}

	// action params without workflowId -> error
	body = "      - stepId: s1\n        operationId: op\n        onSuccess:\n          - name: e\n            type: end\n            parameters:\n              - name: p\n                value: x\n"
	errs = diagnose(t, docWith("", body))
	if !has(errs, "error", "no 'workflowId'") {
		t.Errorf("expected params-without-workflowId error, got:%s", dump(errs))
	}
}

func TestActionTypeAndTarget(t *testing.T) {
	// invalid success action type
	body := "      - stepId: s1\n        operationId: op\n        onSuccess:\n          - name: x\n            type: retry\n"
	errs := diagnose(t, docWith("", body))
	if !has(errs, "error", "invalid type 'retry'") {
		t.Errorf("expected invalid success action type, got:%s", dump(errs))
	}

	// stepId + workflowId both set
	body = "      - stepId: s1\n        operationId: op\n        onSuccess:\n          - name: x\n            type: goto\n            stepId: s1\n            workflowId: wf\n"
	errs = diagnose(t, docWith("", body))
	if !has(errs, "error", "mutually exclusive") {
		t.Errorf("expected mutual-exclusivity error, got:%s", dump(errs))
	}
}

func TestComponentReference(t *testing.T) {
	base := `arazzo: "1.1.0"
info:
  title: T
  version: "1.0.0"
sourceDescriptions:
  - name: api
    url: ./api.yaml
    type: openapi
components:
  successActions:
    Known:
      name: Known
      type: end
workflows:
  - workflowId: wf
    steps:
      - stepId: s1
        operationId: op
        onSuccess:
          - reference: $components.successActions.%s
`
	// resolves
	errs := diagnose(t, strings.ReplaceAll(base, "%s", "Known"))
	if has(errs, "error", "does not resolve") {
		t.Errorf("valid reference should resolve, got:%s", dump(errs))
	}
	// missing
	errs = diagnose(t, strings.ReplaceAll(base, "%s", "Ghost"))
	if !has(errs, "error", "does not resolve") {
		t.Errorf("expected unresolved reference error, got:%s", dump(errs))
	}

	// wrong section: a parameter reference must point to $components.parameters.<key>,
	// so referencing a successAction from a parameter position is rejected.
	wrongSection := `arazzo: "1.1.0"
info:
  title: T
  version: "1.0.0"
sourceDescriptions:
  - name: api
    url: ./api.yaml
    type: openapi
components:
  successActions:
    Known:
      name: Known
      type: end
workflows:
  - workflowId: wf
    steps:
      - stepId: s1
        operationId: op
        parameters:
          - reference: $components.successActions.Known
`
	errs = diagnose(t, wrongSection)
	if !has(errs, "error", "must point to '$components.parameters") {
		t.Errorf("expected wrong-section error for a parameter referencing successActions, got:%s", dump(errs))
	}
}

// ---- Phase 2: $self & source type ----

func TestSelf(t *testing.T) {
	withSelf := func(s string) string {
		return strings.Replace(docWith("", "      - stepId: s1\n        operationId: op\n"),
			"info:", "$self: "+s+"\ninfo:", 1)
	}
	if errs := diagnose(t, withSelf("https://example.com/wf.yaml")); has(errs, "error", "$self") {
		t.Errorf("valid $self should pass, got:%s", dump(errs))
	}
	if errs := diagnose(t, withSelf("https://example.com/wf.yaml#/frag")); !has(errs, "error", "MUST NOT contain a fragment") {
		t.Errorf("expected $self fragment error, got:%s", dump(errs))
	}
}

func TestSourceType(t *testing.T) {
	errs := diagnose(t, docWith("  - name: api\n    url: ./api.yaml\n    type: grpc\n", "      - stepId: s1\n        operationId: op\n"))
	if !has(errs, "error", "Invalid type 'grpc'") {
		t.Errorf("expected invalid source type error, got:%s", dump(errs))
	}
}

// ---- Expression Type Object (Phase 4 validation) ----

func TestExpressionType(t *testing.T) {
	crit := func(typeBlock string) string {
		return "      - stepId: s1\n        operationId: op\n        successCriteria:\n" +
			"          - context: $response.body\n            condition: \"$.x\"\n" + typeBlock
	}
	cases := []struct {
		name    string
		typeYML string
		wantErr string // "" = expect no error
	}{
		{"valid object", "            type:\n              type: jsonpath\n              version: rfc9535\n", ""},
		{"valid string short form", "            type: jsonpath\n", ""},
		{"missing version", "            type:\n              type: jsonpath\n", "missing required 'version'"},
		{"bad version", "            type:\n              type: jsonpath\n              version: nope\n", "unsupported version"},
		{"bad dialect", "            type:\n              type: yaml\n              version: rfc9535\n", "invalid 'type'"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := diagnose(t, docWith("", crit(tc.typeYML)))
			if tc.wantErr == "" {
				if has(errs, "error", "Expression Type Object") {
					t.Errorf("expected no Expression Type Object error, got:%s", dump(errs))
				}
			} else if !has(errs, "error", tc.wantErr) {
				t.Errorf("expected %q, got:%s", tc.wantErr, dump(errs))
			}
		})
	}
}

// ---- Unknown fields ----

func TestUnknownFields(t *testing.T) {
	// step typo
	errs := diagnose(t, docWith("", "      - stepId: s1\n        operationId: op\n        chanelPath: bus#/c\n"))
	if !has(errs, "warning", "Unknown field 'chanelPath' in a step") {
		t.Errorf("expected unknown step field warning, got:%s", dump(errs))
	}
	// $ref instead of reference on a parameter
	errs = diagnose(t, docWith("", "      - stepId: s1\n        operationId: op\n        parameters:\n          - $ref: $components.parameters.X\n"))
	if !has(errs, "warning", "Unknown field '$ref' in a parameter") {
		t.Errorf("expected unknown $ref warning, got:%s", dump(errs))
	}
	// x- extension allowed
	errs = diagnose(t, docWith("  - name: api\n    url: ./api.yaml\n    type: openapi\n    x-internal: true\n", "      - stepId: s1\n        operationId: op\n"))
	if has(errs, "warning", "Unknown field 'x-internal'") {
		t.Errorf("x- extension should be allowed, got:%s", dump(errs))
	}

	// 'value' is only valid on a parameter Reusable Object — on an action it must be flagged.
	errs = diagnose(t, docWith("", "      - stepId: s1\n        operationId: op\n        onSuccess:\n          - name: a\n            type: end\n            value: x\n"))
	if !has(errs, "warning", "Unknown field 'value' in a success action") {
		t.Errorf("expected unknown 'value' warning on an action, got:%s", dump(errs))
	}
}

// ---- Document fixtures ----

// readFixture reads a document from this package's testdata folder. A missing file fails the test
// rather than skipping it, so a moved or renamed fixture can never turn a check off unnoticed.
func readFixture(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("fixture not found: %v", err)
	}
	return string(content)
}

func TestDocumentFixtures(t *testing.T) {
	clean := []string{"v101-backward-compat.arazzo.yaml", "v110-openapi-new-fields.arazzo.yaml", "v110-asyncapi-channel.arazzo.yaml"}
	for _, name := range clean {
		t.Run(name, func(t *testing.T) {
			errs := diagnose(t, readFixture(t, name))
			if len(errs) != 0 {
				t.Errorf("expected zero diagnostics for %s, got:%s", name, dump(errs))
			}
		})
	}

	// The targeting fixtures: the first must validate cleanly (every legal targeting form, in both
	// source-reference spellings), the second must produce exactly the diagnostics its header documents.
	t.Run("step-targeting-forms.arazzo.yaml", func(t *testing.T) {
		errs := diagnose(t, readFixture(t, "step-targeting-forms.arazzo.yaml"))
		if len(errs) != 0 {
			t.Errorf("every targeting form should validate cleanly, got:%s", dump(errs))
		}
	})

	t.Run("targeting-validation.arazzo.yaml", func(t *testing.T) {
		errs := diagnose(t, readFixture(t, "targeting-validation.arazzo.yaml"))

		expected := []struct{ severity, substr string }{
			{"warning", "'channelPath' references unknown source description 'ghostBus'"},
			{"warning", "'operationPath' references unknown source description 'ghostApi'"},
			{"warning", "'operationId' references unknown source description 'ghostApi'"},
			{"error", "'operationPath' must be in the format"},
			{"error", "must be '$sourceDescriptions.<name>.<operationId>'"},
			{"error", "use 'workflowId' to target an Arazzo workflow"},
		}
		for _, e := range expected {
			if !has(errs, e.severity, e.substr) {
				t.Errorf("expected %s containing %q, got:%s", e.severity, e.substr, dump(errs))
			}
		}

		// The `goodTargets` workflow uses both legal source-reference spellings; neither may be
		// reported as unknown. Exactly three unknown-source warnings are expected — the ghost ones.
		unknown := 0
		for _, e := range errs {
			if strings.Contains(e.Message, "unknown source description") {
				unknown++
				if !strings.Contains(e.Message, "ghost") {
					t.Errorf("a legal source reference was reported unknown: %s", e.Message)
				}
			}
		}
		if unknown != 3 {
			t.Errorf("expected 3 unknown-source warnings, got %d:%s", unknown, dump(errs))
		}
	})

	t.Run("invalid-v110.arazzo.yaml", func(t *testing.T) {
		errs := diagnose(t, readFixture(t, "invalid-v110.arazzo.yaml"))
		if !has(errs, "error", "info.title") {
			t.Errorf("expected missing info.title error, got:%s", dump(errs))
		}
	})
}

// ---- Phase 10: message content type (Arazzo §5.8.14.1) ----

// diagnoseWithContentType validates content with both resolvers wired in, standing in for the LSP
// server's index. declared is the content type the AsyncAPI document declares for the step's channel;
// resolved reports whether that channel could be reached at all.
func diagnoseWithContentType(t *testing.T, content, declared string, resolved bool) []ValidationError {
	t.Helper()
	var types []string
	if declared != "" {
		types = []string{declared}
	}
	return diagnoseWithDeclaredContentTypes(t, content, types, resolved, "send")
}

// diagnoseWithContentTypeAction is the same with the operation's action spelled out. The action
// resolver stands in for the LSP's operation index and is deliberately INDEPENDENT of step.Action —
// it reports what the AsyncAPI document declares, which is the whole point of the hook.
func diagnoseWithDeclaredContentTypes(t *testing.T, content string, declared []string, resolved bool, opAction string) []ValidationError {
	t.Helper()
	doc, err := parser.NewParser().Parse(content)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	v := NewValidator().
		WithStepActionResolver(func(*parser.Step) (string, bool) {
			return opAction, opAction != ""
		}).
		WithStepContentTypeResolver(func(step *parser.Step) ([]string, bool) {
			return declared, resolved
		})
	return v.Validate(doc)
}

const contentTypeBus = "  - name: bus\n    url: ./bus.yaml\n    type: asyncapi\n"

// Neither the step nor the AsyncAPI document says anything: legal, but the JSON fallback is an
// assumption no document states, so it is surfaced as a warning for the author to settle.
func TestMissingContentTypeWarns(t *testing.T) {
	step := "      - stepId: emit\n        channelPath: bus#/channels/orders\n        action: send\n        requestBody:\n          payload:\n            id: \"1\"\n"

	errs := diagnoseWithContentType(t, docWith(contentTypeBus, step), "", true)
	if !has(errs, "warning", "not declared in the step or the AsyncAPI document") {
		t.Errorf("a send with no contentType anywhere should be reported as a warning, got:%s", dump(errs))
	}
	if !has(errs, "warning", "serialized as 'application/json'") {
		t.Errorf("the warning should say which format will be used, got:%s", dump(errs))
	}
	if has(errs, "information", "contentType") {
		t.Errorf("the JSON fallback must not also be reported as information, got:%s", dump(errs))
	}

	// The AsyncAPI document supplies one -> nothing to say.
	errs = diagnoseWithContentType(t, docWith(contentTypeBus, step), "text/plain", true)
	if has(errs, "warning", "not declared in the step or the AsyncAPI document") {
		t.Errorf("a declared content type must silence the fallback warning, got:%s", dump(errs))
	}

	// Channel unreachable -> the check cannot know anything and must stay quiet.
	errs = diagnoseWithContentType(t, docWith(contentTypeBus, step), "", false)
	if has(errs, "warning", "not declared in the step or the AsyncAPI document") {
		t.Errorf("an unresolvable channel must not produce a content-type warning, got:%s", dump(errs))
	}
}

// Both declare one and they disagree. The step's value overrides the document's per the spec, so the
// published message will not
// match the format the AsyncAPI document describes to every other consumer of the channel.
func TestContentTypeMismatchWarns(t *testing.T) {
	step := func(ct string) string {
		return "      - stepId: emit\n        channelPath: bus#/channels/orders\n        action: send\n        requestBody:\n          contentType: " + ct + "\n          payload: \"hi\"\n"
	}

	errs := diagnoseWithContentType(t, docWith(contentTypeBus, step("application/json")), "text/plain", true)
	if !has(errs, "warning", "overrides the AsyncAPI declaration") {
		t.Errorf("a step/document content-type disagreement should warn, got:%s", dump(errs))
	}

	// Agreement -> silent.
	errs = diagnoseWithContentType(t, docWith(contentTypeBus, step("text/plain")), "text/plain", true)
	if has(errs, "warning", "overrides the AsyncAPI declaration") {
		t.Errorf("matching content types must not warn, got:%s", dump(errs))
	}

	// Same media type spelled with parameters -> still agreement, not a mismatch.
	errs = diagnoseWithContentType(t, docWith(contentTypeBus, step(`"application/json; charset=utf-8"`)), "application/json", true)
	if has(errs, "warning", "overrides the AsyncAPI declaration") {
		t.Errorf("a charset parameter is not a content-type mismatch, got:%s", dump(errs))
	}

	// A `+json` structured suffix selects the JSON serializer, exactly as "application/json" does, so
	// the two do not disagree about the wire format.
	errs = diagnoseWithContentType(t, docWith(contentTypeBus, step("application/vnd.order+json")), "application/json", true)
	if has(errs, "warning", "overrides the AsyncAPI declaration") {
		t.Errorf("a +json structured suffix is not a content-type mismatch, got:%s", dump(errs))
	}
}

// A receive chooses a DECODER, so it faces the same two questions a send does — but it has no
// requestBody, so the wording points at the AsyncAPI document instead of at the step.
func TestContentTypeChecksOnReceiveSteps(t *testing.T) {
	step := "      - stepId: await\n        channelPath: bus#/channels/orders\n        action: receive\n        correlationId: $inputs.id\n"

	// Nothing declared -> warning, phrased for the decode side.
	errs := diagnoseWithDeclaredContentTypes(t, docWith(contentTypeBus, step), nil, true, "")
	if !has(errs, "warning", "decoded as 'application/json'") {
		t.Errorf("a receive on a channel declaring nothing should warn about the JSON fallback, got:%s", dump(errs))
	}
	if has(errs, "warning", "serialized as") || has(errs, "warning", "requestBody") {
		t.Errorf("a receive must not be described as serializing or pointed at a requestBody, got:%s", dump(errs))
	}

	// Several declared -> warning naming which decoder will be used.
	errs = diagnoseWithDeclaredContentTypes(t, docWith(contentTypeBus, step), []string{"application/json", "text/plain"}, true, "")
	if !has(errs, "warning", "declares more than one contentType") {
		t.Errorf("an ambiguous channel should warn on a receive too, got:%s", dump(errs))
	}
	if !has(errs, "warning", "declare one format per channel") {
		t.Errorf("the receive advice should point at the document, not at the step, got:%s", dump(errs))
	}
	if has(errs, "warning", "set 'contentType' on the requestBody") {
		t.Errorf("a receive has no requestBody, so that advice must not appear, got:%s", dump(errs))
	}

	// Exactly one declared -> the document answers it; nothing to say.
	errs = diagnoseWithDeclaredContentTypes(t, docWith(contentTypeBus, step), []string{"text/plain"}, true, "")
	if has(errs, "warning", "contentType") || has(errs, "warning", "decoded as") {
		t.Errorf("one declared format is unambiguous, got:%s", dump(errs))
	}
}

// The operation's action decides which checks apply, because that is the direction the runtime will
// take: a contradicting step `action` is warned about and ignored at run time. A step declaring
// `receive` on a send operation really sends, so the send-only content-type checks must still fire.
func TestContentTypeChecksFollowTheOperationAction(t *testing.T) {
	step := `      - stepId: emit
        operationId: recordAudit
        action: receive
        requestBody:
          contentType: application/json
          payload: "hi"
`

	errs := diagnoseWithDeclaredContentTypes(t, docWith(contentTypeBus, step), []string{"text/plain"}, true, "send")
	if !has(errs, "warning", "overrides the AsyncAPI declaration") {
		t.Errorf("the step runs as a send, so the content-type mismatch must be reported, got:%s", dump(errs))
	}

	// The reverse: the operation really is a receive, so the send-only checks stay quiet.
	errs = diagnoseWithDeclaredContentTypes(t, docWith(contentTypeBus, step), []string{"text/plain"}, true, "receive")
	if has(errs, "warning", "overrides the AsyncAPI declaration") {
		t.Errorf("a receive has no requestBody content type to check, got:%s", dump(errs))
	}
}

// A channel carrying messages of DIFFERENT formats cannot answer which one a step sends, so a step
// that declares nothing gets a warning naming both — and the runtime's deterministic pick.
func TestAmbiguousChannelContentTypeWarns(t *testing.T) {
	silent := "      - stepId: emit\n        operationId: recordAudit\n        requestBody:\n          payload: \"hi\"\n"
	declared := []string{"application/json", "text/plain"}

	errs := diagnoseWithDeclaredContentTypes(t, docWith(contentTypeBus, silent), declared, true, "send")
	if !has(errs, "warning", "declares more than one contentType") {
		t.Errorf("an ambiguous channel should warn when the step declares nothing, got:%s", dump(errs))
	}
	if has(errs, "warning", "not declared in the step or the AsyncAPI document") {
		t.Errorf("the document DOES declare formats, so the JSON-fallback warning must not fire, got:%s", dump(errs))
	}

	// The step settles it -> silent, whichever of the declared formats it names.
	for _, chosen := range []string{"text/plain", "application/json"} {
		step := "      - stepId: emit\n        operationId: recordAudit\n        requestBody:\n          contentType: " + chosen + "\n          payload: \"hi\"\n"
		errs = diagnoseWithDeclaredContentTypes(t, docWith(contentTypeBus, step), declared, true, "send")
		if has(errs, "warning", "declares more than one contentType") {
			t.Errorf("%s: a step that declares its own contentType has settled the ambiguity, got:%s", chosen, dump(errs))
		}
		// ...and naming the channel's SECOND format is not a disagreement.
		if has(errs, "warning", "overrides the AsyncAPI declaration") {
			t.Errorf("%s: naming a format the channel declares is not a mismatch, got:%s", chosen, dump(errs))
		}
	}

	// A format the channel does NOT declare is still a mismatch, and the message names both.
	step := "      - stepId: emit\n        operationId: recordAudit\n        requestBody:\n          contentType: application/avro\n          payload: \"hi\"\n"
	errs = diagnoseWithDeclaredContentTypes(t, docWith(contentTypeBus, step), declared, true, "send")
	if !has(errs, "warning", "overrides the AsyncAPI declaration") {
		t.Errorf("a format the channel does not declare should warn, got:%s", dump(errs))
	}
}

// ---- Success actions that may all miss ----

// When every onSuccess action has criteria, none of them may match, and the run then carries on to the
// next step. The editor notes where that is - and stays quiet whenever the run cannot fall through or
// the author already sends it there.
func TestSuccessFallthroughNote(t *testing.T) {
	const note = "every onSuccess action has criteria"
	step := func(id, onSuccess string) string {
		s := "      - stepId: " + id + "\n        operationId: op\n"
		if onSuccess != "" {
			s += "        onSuccess:\n" + onSuccess
		}
		return s
	}
	const gotoCIfEmpty = "          - name: empty\n            type: goto\n            stepId: c\n            criteria:\n              - condition: $statusCode == 204\n"
	const endAlways = "          - name: done\n            type: end\n"
	const gotoBIfOK = "          - name: ok\n            type: goto\n            stepId: b\n            criteria:\n              - condition: $statusCode == 200\n"
	const endIfOK = "          - name: stop\n            type: end\n            criteria:\n              - condition: $statusCode == 200\n"

	cases := []struct {
		name, steps, components, want string // want "" means no note
	}{
		{"all actions have criteria", step("a", gotoCIfEmpty) + step("b", "") + step("c", ""), "",
			"Step 'a': every onSuccess action has criteria, so if none of them match, the run continues to the next step, 'b'"},
		{"an action without criteria always matches", step("a", gotoCIfEmpty+endAlways) + step("b", "") + step("c", ""), "", ""},
		{"an action already goes to the next step", step("a", gotoCIfEmpty+gotoBIfOK) + step("b", "") + step("c", ""), "", ""},
		{"no onSuccess at all", step("a", "") + step("b", ""), "", ""},
		{"the last step, with an action that ends the workflow", step("a", "") + step("b", endIfOK), "", ""},
		{"the last step, with only a goto", step("c", "") + step("b", "") + step("a", "          - name: back\n            type: goto\n            stepId: c\n            criteria:\n              - condition: $statusCode == 204\n"), "",
			"Step 'a': every onSuccess action has criteria, so if none of them match, the workflow ends here"},
		{"a reference to an action without criteria always matches", step("a", gotoCIfEmpty+"          - reference: $components.successActions.finish\n") + step("b", "") + step("c", ""),
			"components:\n  successActions:\n    finish:\n      name: finish\n      type: end\n", ""},
		{"a reference that cannot be resolved is never taken", step("a", gotoCIfEmpty+"          - reference: $components.successActions.missing\n") + step("b", "") + step("c", ""), "",
			"Step 'a': every onSuccess action has criteria, so if none of them match, the run continues to the next step, 'b'"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			errs := diagnose(t, docWith("", c.steps)+c.components)
			var notes []ValidationError
			for _, e := range errs {
				if strings.Contains(e.Message, note) {
					notes = append(notes, e)
				}
			}
			if c.want == "" {
				if len(notes) != 0 {
					t.Errorf("expected no note, got:%s", dump(notes))
				}
				return
			}
			if len(notes) != 1 || notes[0].Message != c.want || notes[0].Severity != "information" {
				t.Errorf("expected one information note %q, got:%s", c.want, dump(notes))
			}
		})
	}
}

// ---- Steps that can never run ----

// A step that no path through the workflow reaches never runs (and the diagram leaves it out), so the
// editor warns on it. Every way the runner can move on keeps a step reachable.
func TestUnreachableStepWarning(t *testing.T) {
	const marker = "will never run"
	step := func(id, extra string) string {
		return "      - stepId: " + id + "\n        operationId: op\n" + extra
	}
	onSuccess := func(actions string) string { return "        onSuccess:\n" + actions }
	onFailure := func(actions string) string { return "        onFailure:\n" + actions }
	gotoC := "          - name: toC\n            type: goto\n            stepId: c\n"
	gotoCIfOK := gotoC + "            criteria:\n              - condition: $statusCode == 200\n"
	endAlways := "          - name: done\n            type: end\n"

	cases := []struct {
		name, steps, components string
		want                    []string // steps expected to be warned about
	}{
		{"plain flow", step("a", "") + step("b", "") + step("c", ""), "", nil},
		{"an unconditional goto skips a step", step("a", onSuccess(gotoC)) + step("b", "") + step("c", ""), "", []string{"b"}},
		{"a goto with criteria can still fall through", step("a", onSuccess(gotoCIfOK)) + step("b", "") + step("c", ""), "", nil},
		{"an end action stops everything after it", step("a", onSuccess(endAlways)) + step("b", "") + step("c", ""), "", []string{"b", "c"}},
		{"a failure goto reaches a step", step("a", onSuccess(endAlways)+onFailure("          - name: recover\n            type: goto\n            stepId: c\n")) + step("b", "") + step("c", ""), "", []string{"b"}},
		{"a later step jumping back keeps it reachable", step("a", onSuccess(gotoC)) + step("b", "") + step("c", onSuccess("          - name: back\n            type: goto\n            stepId: b\n            criteria:\n              - condition: $statusCode == 202\n")), "", nil},
		{"a retry naming a step does not lead there", step("a", onSuccess(gotoC)+onFailure("          - name: again\n            type: retry\n            stepId: b\n")) + step("b", "") + step("c", ""), "", []string{"b"}},
		{"a referenced unconditional goto skips a step", step("a", onSuccess("          - reference: $components.successActions.skip\n")) + step("b", "") + step("c", ""),
			"components:\n  successActions:\n    skip:\n      name: skip\n      type: goto\n      stepId: c\n", []string{"b"}},
		{"a single step", step("a", ""), "", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			errs := diagnose(t, docWith("", c.steps)+c.components)
			var got []string
			for _, e := range errs {
				if strings.Contains(e.Message, marker) {
					if e.Severity != "warning" {
						t.Errorf("expected a warning, got %s: %s", e.Severity, e.Message)
					}
					got = append(got, strings.SplitN(strings.TrimPrefix(e.Message, "Step '"), "'", 2)[0])
				}
			}
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Errorf("warned about %v, want %v:%s", got, c.want, dump(errs))
			}
		})
	}
}

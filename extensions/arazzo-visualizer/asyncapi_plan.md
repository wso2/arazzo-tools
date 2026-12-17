# Arazzo v1.1.0 Support Plan

> **Revision note (audited 2026-06-13).** This plan was originally written as if the
> repository had *no* v1.1.0 support. A full code + spec audit shows that is no longer
> true: the **data-model layer, LSP validation/completion, syntax highlighting, and test
> fixtures for v1.1.0 are already implemented and present in the repo.** The remaining
> work is almost entirely in the **runtime/execution layer** (the Go CLI runner + evaluator)
> and the **visualizer**. This revision corrects the false "everything is missing" premise,
> records what is actually done, and rescopes each phase to the real remaining work.
>
> Three specific claims in the original plan were verified **FALSE** and have been removed:
> 1. *"TypeScript `CriterionExpressionObject` has a bug naming the field `expression` instead of `version`."* — There is no such interface anymore; it is correctly named `ExpressionTypeObject` with a `version` field ([arazzoInterface.ts:186](arazzo-designer-core/src/interfaces/arazzoInterface.ts)). No lingering `CriterionExpression` name exists in core, LSP, or CLI.
> 2. *"LSP `RequestBody` struct is missing `Replacements`."* — It is present ([parser/ast.go:75](arazzo-designer-lsp/parser/ast.go)).
> 3. *"`$self`, `channelPath`, `timeout`, `correlationId`, `action`, step-level `dependsOn`, `querystring`, and action `parameters` are missing."* — All are present in TypeScript, LSP, and CLI models with explicit `// v1.1.0` annotations.

## Summary

Deliver full Arazzo `1.1.0` support across the product: shared TypeScript models,
Go LSP (parser/validator/completion/navigation), visualizer, CLI/MCP runner, and tests —
while preserving `1.0.0` / `1.0.1` compatibility.

Sources checked:
- Arazzo v1.1.0 (latest, dated 17 May 2026): https://spec.openapis.org/arazzo/latest.html
- Arazzo v1.0.1: https://spec.openapis.org/arazzo/v1.0.1.html

The **authoring/static** half of v1.1.0 is done. The **executing/dynamic** half is not.
Concretely, the runtime does not yet: resolve `$self`/base-URI references, evaluate Selector
Objects, evaluate the new runtime-expression roots (`$message`, `$self`, `$sourceDescriptions`,
`$components`) or compound boolean criteria, perform JSONPath/XPath payload replacement, honor
step `dependsOn` ordering, or execute any AsyncAPI `send`/`receive` step. The visualizer does
not yet render async metadata or dependency edges.

---

## Current Implementation Status (Audit — 2026-06-13)

Legend: ✅ done · 🟡 partial · ❌ not started

### Model / schema layer — ✅ DONE
| Item | TS core | LSP `ast.go` | CLI `models` |
|---|---|---|---|
| `arazzo: "1.1.0"` accepted | ✅ [arazzoInterface.ts:21](arazzo-designer-core/src/interfaces/arazzoInterface.ts) | ✅ | ✅ [arazzo.go:6](../../arazzo-designer-cli/internal/models/arazzo.go) |
| Root `$self` | ✅ | ✅ `Self` | ✅ `Self` |
| `sourceDescriptions.type` incl. `asyncapi` | ✅ | ✅ | ✅ |
| Step `channelPath` / `action` / `correlationId` / `timeout` / `dependsOn` | ✅ | ✅ | ✅ |
| Parameter `in: querystring` | ✅ | ✅ | ✅ |
| `SuccessAction`/`FailureAction` `parameters` | ✅ | ✅ | ✅ (`Action.Parameters`) |
| `ExpressionTypeObject` (renamed, `version` field, `jsonpointer`) | ✅ | ✅ (via `interface{}`) | ✅ (via `interface{}`) |
| `SelectorObject` type | ✅ | ✅ | 🟡 (modeled as `interface{}`, no dedicated struct) |
| `RequestBody.replacements` + `PayloadReplacementObject.targetSelectorType` | ✅ | ✅ | ✅ |
| Widened `outputs` / `value` to accept Selector Objects | ✅ | ✅ | ✅ |

### LSP authoring layer — ✅ DONE (verify-only)
- Version validation accepts `1.0.0`/`1.0.1`/`1.1.0` ([validator.go:75](arazzo-designer-lsp/validator/validator.go)).
- Completions for new fields/enums (`$self`, `asyncapi`, `channelPath`, `action`→`send`/`receive`, `timeout`, `correlationId`, `dependsOn`, `querystring`, all three versions).
- Validations implemented in [validator.go](arazzo-designer-lsp/validator/validator.go):
  - `validateSelf` — `$self` MUST NOT contain a fragment (`:428`).
  - `validateDependsOn` — three reference forms (`:481`).
  - `action` enum `send`/`receive`; `channelPath` mutual exclusivity & AsyncAPI source check.
  - `timeout` non-negative integer (`:304`).
  - `correlationId` warning when no `channelPath` (`:317`).
  - **Empty `successCriteria` rejected** (`:326`).
  - `validateActionParameters` — `in` MUST NOT be used on action params (`:602`, called `:340`/`:347`).
  - `validateComponentKeys` — `^[a-zA-Z0-9\.\-_]+$` (`:444`).
- Syntax highlighting (`arazzo.tmLanguage.json`) highlights the new keywords (per `examples/development_testing/async_test/README.md`).
- Test fixtures exist: [examples/development_testing/async_test/](../../examples/development_testing/async_test) (`v110-openapi-new-fields`, `v110-asyncapi-channel`, `v101-backward-compat`, `invalid-v110`).

**Phase 1 & 2 verification pass (completed 2026-06-13).** A full correctness audit was run and
the gaps it found were fixed:
- Completion: `type:` value completion is now context-aware (source vs action vs criterion);
  removed the invalid `body` parameter location; added a root `$self` field completion.
- Validation added: `action` requires `channelPath`; `correlationId` requires `action: receive`;
  parameter `in` enum; success/failure action `type` enum + `stepId`/`workflowId` exclusivity;
  reusable-object `reference` resolution against `components`.
- New **unknown-field detection** ([validator/unknown_fields.go](arazzo-designer-lsp/validator/unknown_fields.go)) walks the YAML tree and warns on
  misspelled/unrecognized keys (e.g. `chanelPath`, or OpenAPI `$ref` where Arazzo wants `reference`),
  allowing `x-` extensions. Wired into diagnostics.
- Fixtures corrected: `$ref` → `reference`; removed a spec-invalid `correlationId` on a `send`
  step and a bogus `$now` expression.
- `main.go` banner now advertises 1.1.0.
- Added Go unit tests: [validator/validator_test.go](arazzo-designer-lsp/validator/validator_test.go) (version/selector/action/dependsOn/`$self`/
  source-type/`in`/reference/unknown-field cases + a fixtures test asserting zero diagnostics on
  the valid files) and [parser/parser_test.go](arazzo-designer-lsp/parser/parser_test.go) (v1.1.0 field round-trip + backward compat).
  `go build`/`go vet`/`go test ./...` all green.

**Remaining minor gaps (acceptable, fold into later phases):**
- `validateRuntimeExpressions` only checks `$steps`/`$workflows` roots ([validator.go](arazzo-designer-lsp/validator/validator.go)); it
  does not yet know `$message`/`$self`/`$sourceDescriptions`/`$components` (tighten in Phase 5).
- Workflow-level and component-level action/parameter checks are lighter than step-level (the
  unknown-field pass still catches typos there). `ExpressionTypeObject.version` validation is
  deferred to Phase 4 by design.

### Runtime / execution layer (Go CLI) — ❌ MOSTLY NOT STARTED
- Evaluator ([evaluator.go](../../arazzo-designer-cli/internal/evaluator/evaluator.go)) supports `$statusCode`, `$response.header/.body`, `$response`, `$inputs`, `$steps`, `$dependencies`, and JSON-Pointer (`#/…`). Comments at `:112‑114` explicitly mark `$workflows`/`$url`/`$method`/`$components` as **not implemented**. No `$message`, `$self`, or `$sourceDescriptions.<name>.<id>` resolution. Boolean criteria support only the six comparison operators (`==,!=,>,<,>=,<=`); **no `&&`/`||`/`!`/parentheses**.
- Loader ([loader.go](../../arazzo-designer-cli/internal/loader/loader.go)) has **no `$self` / base-URI / RFC3986 resolution** logic.
- Selector Objects in outputs are **preserved as-is, not evaluated** ([output_extractor.go:67](../../arazzo-designer-cli/internal/runner/executor/output_extractor.go)). No shared selector-evaluation service exists.
- Payload replacement supports **JSON Pointer targets only** via `setJSONPointer` ([parameter_processor.go:236](../../arazzo-designer-cli/internal/runner/executor/parameter_processor.go)); no JSONPath/XPath targets, no Selector-Object values.
- Runner ([runner.go](../../arazzo-designer-cli/internal/runner/runner.go)) executes steps **sequentially**; it consumes only the `goto`/`end`/`retry`/`continue` *action types* and **never reads `Step.Action`, `Step.ChannelPath`, `Step.CorrelationID`, `Step.DependsOn`, or `Step.Timeout`.** No AsyncAPI execution, no adapter/serialization/broker code anywhere in the repo.

### Visualizer — 🟡 PARTIAL
- Renders `goto`/`retry`/`end` action edges and workflow-level `dependsOn` ([InitVisitor_v2.ts](arazzo-designer-visualizer/src/visitors/InitVisitor_v2.ts), [WorkflowView.tsx:305](arazzo-designer-visualizer/src/views/WorkflowView/WorkflowView.tsx)).
- **No** rendering for async metadata (`channelPath`, `action`, `correlationId`, `timeout`), `$self`/source-type badges, distinct `send`/`receive` nodes, or **step-level** `dependsOn` edges.

---

## Implementation Phases

> Phases 1–2 are **already implemented**; they are retained as **verification checklists**
> so an implementing AI confirms (and does not re-create) the existing work, then closes the
> small documented gaps. Phases 3–12 are the **real remaining work**.

### Phase 1: Version, Schema, And Compatibility Foundation — ✅ DONE (verify-only)

Goal: the repo understands the v1.1.0 document shape without changing execution behavior.

**Why "three model layers" matters.** The same Arazzo document is parsed independently by three
codebases that cannot import each other: the **TS visualizer** (`src/types`), the **Go LSP**
(`arazzo-designer-lsp/parser`), and the **Go CLI runner** (`internal/models`). A field added to one
and missed in another does not fail loudly — it is silently dropped, so a step renders in the graph
but does not execute, or validates in the editor but is ignored at runtime. Keeping the three
structurally aligned is therefore a standing invariant of this project, not a one-off task.

**Already implemented** (see audit above): all three model layers accept `1.1.0`, carry
`$self`, `asyncapi`, `channelPath`, `timeout`, `correlationId`, `action`, step `dependsOn`,
`querystring`, action `parameters`, `ExpressionTypeObject`, `SelectorObject`,
`PayloadReplacementObject.targetSelectorType`, and widened `outputs`/`value` types.

**Rules established here (enforced by the LSP, see Phase 2):**

| rule | outcome |
|---|---|
| `arazzo` version not one of `1.0.0`, `1.0.1`, `1.1.0` | error — *Invalid arazzo version* |
| a step declares **none** of `operationId` / `operationPath` / `channelPath` / `workflowId` | error — *Must have one of …* |
| a step declares **more than one** of those four | error — *Can only have one of …* |
| `sourceDescriptions[].type` not `openapi` / `asyncapi` / `arazzo` | error |
| a v1.0.x document | parses and runs **exactly as before** — v1.1.0 support is additive |

**The one intentional divergence, still live.** The CLI models Selector Objects and Expression Type
Objects as `interface{}` rather than typed structs. That is fine for parsing and round-tripping, but
it means the CLI cannot type-check them — which is why Phase 4 had to add a *decode helper*
(`IsSelectorObject` / `ResolveExpressionType`) instead of relying on the model, and why the LSP
validates Expression Type Objects only where they appear in a typed position (criterion `type`), not
inside untyped maps like outputs and payloads. Documented rather than fixed, deliberately: typing them
in the CLI would ripple through every `map[string]interface{}` the executor passes around.

**Limits:**
- Version acceptance is an exact string match against three known values, not a semver range — a
  future `1.1.1` would be rejected until added explicitly.
- Nothing validates the *referenced* OpenAPI/AsyncAPI documents against their own schemas; the tooling
  only reads the parts it needs (channels, operations, message content types).

Verification tasks (no new modeling expected):
- Confirm the three model layers stay structurally aligned (TS <-> LSP <-> CLI).
- Confirm `1.0.0`/`1.0.1` fixtures still parse and the `invalid-v110` fixture still fails.
- Confirm a step with two of `operationId`/`operationPath`/`channelPath`/`workflowId` is rejected.

Exit check: a v1.1.0 file opens without breakage (already true via `examples/development_testing/async_test`).

### Phase 2: LSP Authoring Support — ✅ DONE (verify + close minor gaps)

Goal: v1.1.0 is pleasant and correct to author in VS Code.

**Already implemented**: completions and validations enumerated in the audit
(`validateSelf`, `validateDependsOn`, `action` enum, `timeout`, `correlationId`,
empty-`successCriteria`, `validateActionParameters`, `validateComponentKeys`).

Remaining small tasks — **completed in the 2026-06-13 verification pass** (see audit section
above): `main.go` banner updated; completion/validation gaps closed; unknown-field detection
added; unit tests added. The only deliberately-deferred item is tightening
`validateRuntimeExpressions` for the new expression roots, which belongs with Phase 5.

**The severity policy** ([validator.go](arazzo-designer-lsp/validator/validator.go) — 66 diagnostics
as of Phase 10). It is applied consistently and is worth stating because it decides how every later
phase reports a problem:
- **error** — the document violates the spec, or names something that does not exist. It cannot run
  correctly as written.
- **warning** — legal per the spec, but very likely not what the author meant, or a place where the
  runtime will silently pick something for them (an unfiltered receive, a step value overriding the
  AsyncAPI declaration, a reference to an unknown *source description* — which may simply be
  unresolvable from the editor).
- **information** (added in Phase 10) — nothing is wrong; the runtime will apply a default that
  neither document states, and the author may want to state it. *(The JSON content-type fallback
  started here and was raised to a **warning** on 2026-12-07 at the team's request, so authors notice
  it; the in-memory-adapter and correlation-location notes stay information.)*

A check that depends on a fact **outside the Arazzo text** (an operation's `action`, a channel's
declared content type) must stay **quiet when it cannot resolve that fact** rather than guess — see
the injected-resolver pattern in Phases 9 and 10.

**Diagnostic inventory by area** (message text lives in the validator; this is the map):

| area | checks |
|---|---|
| document | `arazzo` present + version valid; `info.title`; `info.version`; at least one `sourceDescriptions`; at least one `workflows` |
| sourceDescriptions | `name` and `url` required; `type` enum; `$self` must not contain a fragment (spec §5.8.1.1) |
| workflows | `workflowId` required + unique; at least one step |
| steps | `stepId` required + unique; exactly one target field; `action` enum + AsyncAPI-only; `timeout` non-negative; `correlationId` only on AsyncAPI receives; non-empty `successCriteria` when present |
| targeting | `channelPath` / `operationPath` format, unknown source, source-type rules; scoped `operationId` expression form |
| `dependsOn` | reference forms (3), existence, self-reference, step-level cycles, workflow-level cycles; a `$workflows.<wf>.steps.<s>` step dep whose `<wf>` is not in the enclosing workflow's own `dependsOn` (added 2026-12-07) |
| components | key charset `[a-zA-Z0-9.\-_]+`; `$components.<section>.<key>` reference resolution |
| actions | `type` required + enum; `stepId`/`workflowId` mutually exclusive; action `parameters` only with `workflowId`; `in` forbidden on action parameters |
| expressions | Expression Type Object `type` enum + required/valid `version`; parameter `in` enum |
| references | forward-reference warning (a step referencing one declared after it) |

**Limits:**
- `validateRuntimeExpressions` only special-cases `$steps` / `$workflows` roots; there is no default
  branch, so an unknown or misspelled root is **not** flagged. This is deliberate — it is what let the
  Phase-5 roots land without the LSP rejecting them — but it means `$stpes.foo` passes validation.
- Two known blind spots remain, tracked under Known Issues below ("two remaining LSP validation blind
  spots"). Both are missed detections, not false alarms.

Verification tests (most already exist under `examples/development_testing/async_test`): bad `$self` (fragment),
bad `action`, negative `timeout`, invalid source `type`, duplicate target selectors,
empty `successCriteria`, action-param with `in`, `dependsOn` cross-workflow form.

### Phase 3: `$self` And Source Resolution — ✅ DONE (2026-06-13)

Goal: correctly resolve source documents in v1.1.0.

**Implemented.** Source resolution actually happens in exactly one place at runtime — the CLI
loader ([loader.go](../../arazzo-designer-cli/internal/loader/loader.go), called only from `runner.go`). Added [internal/loader/resolve.go](../../arazzo-designer-cli/internal/loader/resolve.go) with
pure, unit-tested functions: `IsRemoteURL`, `ResolveBaseURI(self, retrievalPath)`, and
`ResolveSourceLocation(baseURI, sourceURL)`. `LoadSourceDescriptions` now derives the base URI
from `$self` and resolves each relative `sourceDescriptions.url` against it; an absolute `$self`
turns relative sources into remote URLs that are fetched. Identical resolved locations are loaded
once (identity-over-location dedup). When `$self` is absent the retrieval directory is the base,
so **v1.0.x behavior is byte-for-byte preserved**. Tests: [resolve_test.go](../../arazzo-designer-cli/internal/loader/resolve_test.go) (base-URI &
source-location cases) + [loader_test.go](../../arazzo-designer-cli/internal/loader/loader_test.go) (local, relative-`$self`, remote-`$self` via httptest,
dedup, absolute-remote-source) — all green; full CLI suite green.

**Base-URI determination** (spec §5.5, RFC3986 §5.1.1–5.1.4). `retrievalPath` is where the Arazzo
document itself was loaded from:

| `$self` | base URI becomes | effect |
|---|---|---|
| absent | the retrieval URI (the document's own directory) | **v1.0.x behaviour, unchanged** |
| absolute (`https://ex.com/flows/a.yaml`) | `$self` itself | relative sources become **remote URLs and are fetched** |
| relative (`./flows/a.yaml`) | `$self` resolved against the retrieval URI | the resolved absolute URI is the base |

**Source-location resolution:** a `sourceDescriptions.url` that is itself absolute — remote or an
absolute local path — **always wins over the base URI** and is used as-is. Only relative URLs are
resolved against the base.

**Dedup is by resolved location, not by declared name.** Two source descriptions with different names
that resolve to the same file are loaded **once**. That is the shallow half of the spec's
identity-over-location rule; the deep half is deferred (below).

**Why only the CLI changed.** The other two layers need no change and it is worth recording why, so a
future reader does not "fix" them: the **LSP** parses the whole document before use and (at this
point) discovered OpenAPI files by directory scan, never resolving `sourceDescriptions.url` at all —
*this was later revisited in Phase 8*, which replaced the scan with `$self`-aware resolution of the
declared sources so navigation resolves exactly as execution does. The **RPC client** does no URL
resolution. Spec §5.5.1 (full parse before resolution) already held in the CLI, since `LoadArazzoDoc`
parses everything before `LoadSourceDescriptions` runs.

**Limits / deferred:**
- The **deep form of §5.5.2 identity matching** — loading an *external Arazzo document* and matching a
  cross-document workflow reference against the *target's* declared `$self` — is not wired up, because
  the runner does not execute workflows in external Arazzo documents at all. That belongs with
  cross-document workflow execution (it overlaps Phase 7's cross-document `dependsOn`) and is tracked
  in the end-cleanup batch under Known Issues.
- Remote sources are fetched with no caching, auth, or retry.
- The LSP keeps a **standalone copy** of this resolution logic ([resolve.go](arazzo-designer-lsp/server/resolve.go),
  added in Phase 8) because the two Go modules cannot import each other. The two copies must be kept
  in step by hand — the same constraint that later forced `utils.SameMediaType` to be duplicated in
  Phase 10.

Original spec-derived requirements (for reference):
- Enforce full-document parse before any reference resolution (spec §5.5.1) in the LSP loader,
  CLI loader, and RPC client.
- Establish the base URI per RFC3986 §5.1.1–5.1.4 priority (see the table above).
- Resolve relative `sourceDescriptions.url` against that base URI.
- Identity-based matching for external Arazzo refs: if the target has `$self`, the reference
  MUST match the `$self` URI, not just the retrieval location (spec §5.5.2). See spec
  Appendix B ("Examples of Base URI Determination and Reference Resolution") for worked cases.
- Preserve current local-relative behavior for v1.0.x (no `$self` → file path is base URI).

Tests: relative source with `$self` absent; with absolute `$self`; relative `$self` resolved
against retrieval URI; remote-style `$self` + relative source URL; two docs sharing a `$self`
treated as one; full parse before resolution; existing examples still load.

### Phase 4: Selector Objects And Expression Types — ✅ DONE except XPath (2026-06-17)

Goal: support the new structured-extraction model. **Before this phase Selector Objects were preserved
verbatim and never evaluated.**

**Implemented.** New shared selector-evaluation service [internal/evaluator/selector.go](../../arazzo-designer-cli/internal/evaluator/selector.go):
`IsSelectorObject` (detects a `{context, selector, type}` map), `EvaluateSelectorObject`
(resolves the `context` expression, then routes by dialect), `resolveExpressionType` (handles
bare-string or Expression Type Object `type`, applies default versions, rejects unknown
dialects/versions), and `EvaluateJSONPathValue` (value-returning JSONPath, complementing the
existing bool criterion engine). `jsonpointer` reuses `ResolveJSONPointer` (RFC 6901); `jsonpath`
reuses the `ojg` engine (RFC 9535). **XPath returns a clear "not yet supported" error.**

**What a Selector Object is, and how it is recognised.** A three-key map — `context` (a runtime
expression naming what to select *from*), `selector` (the query), and optional `type` (the dialect).
Detection is structural (`IsSelectorObject`), not schema-driven, because the CLI models these as
`interface{}` (the Phase-1 divergence). Evaluation is always two steps: resolve `context` through the
normal expression evaluator, then run `selector` against the result in the chosen dialect.

**Dialect / version matrix** (spec §5.8.12). The **defaults are *tooling* defaults, applied only when
the Expression Type Object is absent entirely** — the object itself always requires BOTH `type` and
`version`, and omitting `version` inside it is an error rather than a fallback:

| `type` | allowed `version` values | tooling default when the object is absent |
|---|---|---|
| `jsonpath` | `rfc9535`, `draft-goessner-dispatch-jsonpath-00` | `rfc9535` |
| `xpath` | `xpath-31`, `xpath-30`, `xpath-20`, `xpath-10` | `xpath-31` |
| `jsonpointer` | `rfc6901` | `rfc6901` |

Unknown dialect, or a version not in the row, is a clear error at both layers — never a silent
fallback to a default engine.

**Where Selector Objects are honoured** — every position v1.1.0 permits, all routed through one
service so they cannot diverge:

| position | wired in |
|---|---|
| step `outputs` | [output_extractor.go](../../arazzo-designer-cli/internal/runner/executor/output_extractor.go) |
| workflow `outputs` | [runner.go](../../arazzo-designer-cli/internal/runner/runner.go) `resolveWorkflowOutputs` |
| parameter `value` | [parameter_processor.go](../../arazzo-designer-cli/internal/runner/executor/parameter_processor.go) |
| `requestBody.payload` values (nested) | same, via the central `processValue` recursion |
| payload replacement `value` | same (this is Phase 6's value side) |

**Rules — what fails, what is skipped, what is silent:**

| condition | outcome |
|---|---|
| unknown `type`, or a `version` not allowed for it | **error** (runtime), **error** diagnostic on a criterion `type` (LSP) |
| Expression Type Object present but `version` omitted | **error** — the object requires both fields |
| `type: xpath` anywhere | **error**: not yet supported |
| a selector evaluates but resolves to **nil** in an output | **warning**, and the output is **not extracted** (rather than emitting a null) |
| a selector fails in a parameter / payload / replacement | **warning**, and the value is **left unreplaced** rather than injecting garbage |
| a plain string runtime expression | untouched — this phase adds a path, it does not change the existing one |

**Limits:**
- **XPath is unimplemented** and errors. The same missing XML/XPath engine also blocks Phase 6's
  `xpath` replacement targets, so the two are deliberately deferred as **one final XPath push**
  together with `targetSelectorType`'s XML default (see the end-cleanup batch under Known Issues).
- The **LSP validates Expression Type Objects only on criterion `type`**, a typed position. Inside
  outputs, payloads and `targetSelectorType` they live in untyped maps, so they are runtime-validated
  only — an author gets the error on run, not while typing. Tightening this is optional follow-up.
- Selector evaluation resolves `context` through the evaluator, so a Selector Object is only as
  reachable as its context expression: `$message.payload` selectors do nothing until an async runtime
  populates `$message` (Phase 9).

Tests: `evaluator/selector_test.go`, `executor/output_extractor_test.go`,
`executor/parameter_processor_test.go`, and an LSP `TestExpressionType` — all green; full CLI + LSP
suites green. Examples: `phase4_selectors/`.

### Phase 5: Runtime Expression Upgrade — ✅ DONE (branch `asyncV1-phase5`)

Goal: bring the evaluator to v1.1.0. **Previously the evaluator lacked
`$message`/`$self`/`$sourceDescriptions`(general)/`$components` and compound boolean criteria.**

Implemented in `internal/evaluator/evaluator.go` (+ `internal/models/models.go`, `internal/runner/runner.go`).

**Expression roots, complete** (spec §5.9) — the pre-existing ones are listed too, because "what
resolves" is the reference an author actually needs:

| root | resolves from | added here |
|---|---|---|
| `$statusCode`, `$response`, `$response.header.*`, `$response.body[#/…]` | the HTTP response | no |
| `$inputs`, `$inputs.*` | workflow inputs | no |
| `$steps.<id>.*` | recorded step data | no |
| `$dependencies.<wfId>.*` | outputs of a workflow-level `dependsOn` | no |
| `$self` | the document's `$self` field | **yes** |
| `$message`, `$message.header.*`, `$message.payload[#/…]` | the async evaluation context — **nil until Phase 9 populates it** | **yes** |
| `$components.<type>.<name>` | the document's `components` | **yes** |
| `$workflows.<id>.<field>` | the document's workflows | **yes** |
| `$url`, `$method` | the execution context | **yes** |
| `$sourceDescriptions.<name>.<ref>` | see the two-step rule below | **yes** |

**`$sourceDescriptions.<name>.<ref>` — the §5.9.2 two-step priority.** `<ref>` is matched **first**
against an `operationId` (OpenAPI/AsyncAPI) or `workflowId` (Arazzo) *inside the referenced document*;
**only when there is no match** is it treated as a field of the Source Description Object itself
(`url`, `type`, …). The order is implemented explicitly so resolution can never be ambiguous. Source
kind comes from the SD Object's declared `type`, falling back to the spec's marker key.

> Not to be confused with the **operation-targeting** forms in a step's `operationId` /
> `operationPath`, which `operation_finder.go` already handled. This root is the *general expression*
> form usable anywhere an expression is allowed.

**Compound boolean criteria.** `EvaluateSimpleCondition` became a quote-aware recursive-descent
evaluator. The signature is unchanged, so every existing caller was untouched.

| supported | detail |
|---|---|
| logical | `!`, `&&`, `\|\|`, parentheses (with precedence) |
| comparison | `==`, `!=`, `>`, `<`, `>=`, `<=` |
| access | property dereference, array indexing |
| operands | run through the **full** expression evaluator, so any root above works inside a condition |
| malformed input | **warning** — *malformed condition … (unparsed input or unbalanced parentheses); treating as false* — the condition evaluates **false** rather than erroring the step |

**Embedded `{$…}` serialization** (`resolveTemplateString` / `embedValue`):

| value | embedded as |
|---|---|
| string | as-is |
| object / array | **JSON** — not Go's `map[k:v]` rendering |
| other primitives | default formatting |
| unresolved (nil) | the **placeholder is left in place**, with a context-aware warning naming the expression and the template |

Leaving an unresolved placeholder rather than substituting an empty string is deliberate: an empty
substitution produces a plausible-looking but wrong request, while a surviving `{$inputs.missing}` is
visibly broken in the output and in the log.

**State threading:** `ExecutionState` gained `Self`, `Components`, `SourceDescriptionObjects` and
`WorkflowsByID`, populated by the runner from the Arazzo document.

**LSP:** no change was needed — `validateRuntimeExpressions` only special-cases `steps`/`workflows`
and has no default branch, so the new roots are not flagged. The flip side is recorded under Phase 2's
limits: an unknown root is not flagged either.

**Limits / deferred:**
- **Case-insensitive string comparison is not implemented** — comparisons are case-sensitive. No clear
  spec requirement was located mandating otherwise; revisit if one is found for a specific operator.
- A malformed condition degrades to `false` rather than failing the step. That keeps a typo from
  aborting a run, but it means a criterion can silently never match — the warning is the only signal.
- `$message` resolves to nil outside an async step, so a criterion referencing it in a REST step is
  quietly false rather than an error.

**Tests:** `internal/evaluator/evaluator_phase5_test.go` (all roots, §5.9.2 priority, compound/grouped
conditions, embedded JSON). Build + vet + full suites green on both modules.

### Phase 6: Payload Replacement Upgrade — ✅ DONE except XPath (deferred to the end-of-project XPath push)

Goal: bring Payload Replacement Objects to v1.1.0 on **both** sides — the value being written and the
target it is written to.

Status:
- **Value side — ✅ done (Phase 4):** a replacement `value` can be a literal, a runtime expression,
  or a Selector Object; `applyReplacements` evaluates it through the shared service.
- **Target side — ✅ done for JSON Pointer + JSONPath:** `applyReplacements` reads `targetSelectorType`
  (a bare string or an Expression Type Object, via `evaluator.ResolveExpressionType`) and routes the
  `target` accordingly.
- **Target side — ❌ XPath only:** an `xpath` `targetSelectorType` logs a clear "not yet supported"
  warning.

**Target dialects:**

| `targetSelectorType` | engine | notes |
|---|---|---|
| omitted | **JSON Pointer** (`setJSONPointer`) | the default for JSON payloads |
| `jsonpointer` | `setJSONPointer` | **array indices supported** (`/items/0/product_id`), mirroring the read side |
| `jsonpath` | `evaluator.SetJSONPath` (ojg `Set`) | |
| `xpath` | — | warning, replacement skipped; blocked on the same missing engine as Phase 4 |

**Rules — every failure mode skips the replacement rather than corrupting the payload.** This is the
governing design decision of the phase: a replacement that cannot be applied leaves the payload as it
was, and says so. It never writes a partial path, a null, or a stringified error.

| condition | outcome (all warnings; the payload is left untouched) |
|---|---|
| `targetSelectorType` invalid | *replacement 'targetSelectorType' invalid: …* |
| JSON Pointer target not starting with `/` | *JSON Pointer replacement target … must start with '/'* |
| JSONPath target fails to apply | *JSONPath replacement target failed: …* |
| `xpath` target | *XPath replacement targets are not yet supported* |
| pointer names a missing object key | *… not applied: missing object key …* |
| pointer names an out-of-range or non-numeric array index | *… not applied: invalid array index … (array length N)* |
| pointer descends into a scalar | *… not applied: cannot descend into segment … (node is neither object nor array)* |
| the replacement **value** resolves to nil (literal, expression, or selector) | *… resolved to nil …; skipping replacement* |

**Limits / remaining for the XPath follow-up:**
- Add the XML/XPath engine and route `xpath` replacement targets (and Phase 4's `xpath` selectors) to it.
- Apply the **XML default**: when `targetSelectorType` is omitted and the payload is XML, the target
  should be treated as XPath. Only the JSON default (JSON Pointer) is in place today, so an XML payload
  with an omitted type is currently interpreted as a JSON Pointer.
- Optional: LSP validation of `targetSelectorType` as an Expression Type Object (version required +
  valid per type) — today it is runtime-validated only, since it sits in an untyped map.
- Because every failure is a **warning, not an error**, a workflow with a mistyped target still
  reports success. The run log is the only place the skip is visible.

Tests: `evaluator.TestSetJSONPath`, `executor.TestApplyReplacements_JSONPathTarget`,
`executor.TestApplyReplacements_JSONPointerArrayIndex`; examples
`phase4_selectors/07-jsonpath-replacement-target` and `08-jsonpointer-array-target`.

### Phase 7: Step Dependencies (`dependsOn`) — ✅ DONE

**The governing design decision (spec §5.8.5.1): `dependsOn` is a completion GATE, not a reordering
directive and not a trigger.** The spec says *"A list of steps that MUST be completed before this step
can be executed. `dependsOn` only establishes a prerequisite relationship … and does not trigger
execution of the referenced steps."* So the runner keeps executing in the existing order (document
order plus `goto`/`onSuccess`/`onFailure`/`retry`, all unchanged) and only adds a **check before each
step**. Topological scheduling was explicitly rejected as non-spec.

**"Completed" means the prerequisite step RAN and reached terminal SUCCESS.** A prerequisite that ran
and failed does not satisfy the gate; neither does one that was skipped.

**Implemented:**
- **Runtime step gate** ([runner.go](../../arazzo-designer-cli/internal/runner/runner.go) `checkStepDependencies`) — checked before each step; no reordering, no triggering; hard error on an unmet prerequisite.
- **Cross-workflow step granularity** — the gate verifies the **specific** referenced step reached success, not merely that the workflow ran. The runner surfaces each dependency workflow's per-step statuses (`WorkflowExecutionResult.StepsStatus` → `ExecutionState.DependencyStepStatus`), so a step skipped via `goto` inside a dependency correctly fails the gate.
- **Workflow-level `dependsOn` cycle guard** ([runner.go](../../arazzo-designer-cli/internal/runner/runner.go) `executeDependencies` `depStack`) — a circular workflow dep now errors clearly instead of stack-overflowing (trigger behavior kept).
- **LSP static validation** ([validator.go](arazzo-designer-lsp/validator/validator.go)) — `dependsOn` reference forms + existence + self-reference, plus **cycle detection** for both **step-level** (`validateDependsOnCycles`) and **workflow-level** (`validateWorkflowDependsOnCycles`) `dependsOn`.

**Reference forms and what each does at runtime:**

| form | runtime behaviour |
|---|---|
| bare `stepId` (same workflow) | full gate — the step must be `StepStatusSuccess` |
| `$workflows.<wfId>.steps.<stepId>` | the workflow must have run **as a dependency** (its per-step statuses recorded) **and** that specific step must have succeeded. Only a workflow listed **directly** in the enclosing workflow's `dependsOn` is recorded, so since 2026-12-07 the LSP reports a **warning** on the step when it is not listed (or when `<wfId>` is the step's own workflow — use the bare `stepId`). The spec does not require the listing itself; it follows from step deps never triggering anything (§5.8.5.1). Example: [phase7/09](../../examples/development_testing/async_test/phase7/09-cross-workflow-missing-workflow-dependson.arazzo.yaml) |
| `$sourceDescriptions.<name>.<wfId>.steps.<stepId>` | **form-validated only** — hard error at runtime: *cross-document step dependencies are not yet supported* |

**Rules — every unmet gate is a HARD ERROR, never a wait and never a skip:**

| condition | outcome |
|---|---|
| local prerequisite did not reach success | error: *step 'X' dependsOn 'Y', which has not completed successfully* |
| referenced workflow never ran as a dependency | error: *… but workflow 'W' has not run as a dependency* |
| referenced cross-workflow step did not succeed | error: *… but step 'S' in workflow 'W' did not complete successfully* |
| malformed `$workflows.…` reference | error: *has a malformed dependsOn reference* |
| any `$sourceDescriptions.…` step reference | error: *cross-document step dependencies are not yet supported* |
| circular `dependsOn` (step level, or workflow level) | LSP **error** at authoring time; workflow-level cycles also guarded at runtime instead of crashing |

**Step-level vs workflow-level `dependsOn` behave DIFFERENTLY, on purpose.** Step `dependsOn` is a
pure gate (the spec's "does not trigger" clause). Workflow `dependsOn` (§5.8.4.1) has no such clause —
a workflow is a separate entry point that must be run to complete — so it **does trigger** the
referenced workflows, collects their outputs into `$dependencies.<wfId>.*`, and fails clearly on a
failed or unknown dependency. Both were kept as-is; only the missing cycle guard was added.

**Examples**: [examples/development_testing/async_test/phase7/](../../examples/development_testing/async_test/phase7) 01–08 (gate satisfied/unmet, workflow dep, step & workflow cycles, cross-workflow dep, cross-workflow specific-step-ran vs step-skipped-by-goto). Unit tests: `runner_phase7_test.go`, `validator_test.go`.

**Limits / deferred:**
- **The async wait branch is designed but not wired.** The intent is that if a prerequisite *started
  but has not reported completion*, an async step waits up to a timeout rather than failing
  immediately. Nothing uses it, because the blocking model chosen in Phase 9 means a receive completes
  inline — so a prerequisite is always either done or not. It becomes real only with **Phase 14**
  (non-blocking async steps).
- **Cross-document `dependsOn` execution** is a hard error, pending executable `type: arazzo` sources
  (end-cleanup batch, and it needs Phase 3's deferred §5.5.2 identity matching).
- The LSP's "dependency cannot have completed by document/flow order" check is only partly there — a
  forward reference produces a **warning** (*declared after this step … unless a 'goto' runs it
  first*), not a full reachability analysis.
- **Visualization of `dependsOn`** — done in Phase 13 as a hover highlight rather than edges, and a
  red-dashed border on a step its gate refused.

<details><summary>Original design (as implemented) — kept for reference</summary>

**Runner currently ignores `Step.DependsOn`** (parsed into the model at `models/arazzo.go`, never read by the
execution loop) and runs steps in document order + control flow.

**Design decision (grounded in spec §5.8.5.1):** `dependsOn` is a **completion GATE**, not a reordering
directive and not a trigger. The spec: *"A list of steps that MUST be completed before this step can be
executed. `dependsOn` only establishes a prerequisite relationship … and does not trigger execution of the
referenced steps,"* and it is intended primarily for *non-blocking/asynchronous* steps. Therefore:
- **NO reordering, NO model mutation, NO triggering.** The runner keeps executing in the existing order
  (document order + `goto`/`onSuccess`/`onFailure`/`retry`, all unchanged). It only adds a *gate check*
  before each step.
- **"Completed" = the prerequisite step ran and reached terminal SUCCESS.** A prerequisite that ran but
  failed does NOT satisfy the gate.

**Runtime gate (CLI), before executing each step:**
- **REST / OpenAPI (synchronous):** a prerequisite is either done or not. If a `dependsOn` step has not
  completed → **HARD ERROR**: mark this step failed and fail the workflow with a clear message naming the
  step and the unmet dependency. No waiting/timeout.
- **AsyncAPI (async / non-blocking):** only if a prerequisite **started but hasn't reported completion yet**,
  **wait up to a hardcoded timeout** for it to complete → proceed on completion, else hard error. A
  prerequisite that **never started** is an immediate hard error (no waiting). *This wait branch is designed
  here but WIRED with the AsyncAPI runtime (Phases 8–11) — no async step executes before then, so Phase 7's
  implemented deliverable is the synchronous gate + LSP validation.*
- **Reference forms:** local `stepId` → full runtime gate; `$workflows.<wf>.steps.<s>` (cross-workflow) →
  check that step's completion if the workflow ran, else error; `$sourceDescriptions.<name>.<wf>.steps.<s>`
  (cross-document) → **validate the form only**; execution rides with the deferred external-Arazzo-source batch.

**LSP static validation** (catch at authoring time — extends the existing `dependsOn` checks that already
validate the reference forms + local step existence):
- missing / unknown `stepId` → error (partly exists).
- **cycles** (A→B→A) → error.
- a dependency that **cannot have completed** by document/flow order (e.g. defined later with no path that
  runs it first) → error/warning so the author fixes it before running.

**Bundled fix — WORKFLOW-level `dependsOn` cycle detection (pre-existing gap, small change, same area):**
The pre-existing WORKFLOW-level `dependsOn` is otherwise correct — unlike step `dependsOn` it *does* TRIGGER
the referenced workflows (spec §5.8.4.1 has no "does not trigger" clause; a workflow is a separate entry
point that must be run to complete), collects their outputs into `$dependencies.<wfId>.*`, and fails clearly
on a failed/unknown dependency. BUT `executeDependencies` (`runner.go`) has **no visited/in-progress guard**,
so circular workflow deps (A dependsOn B, B dependsOn A) **infinite-recurse → stack-overflow crash**. Add a
visited set threaded through `ExecuteWorkflow`/`executeDependencies` to detect the cycle and **error clearly**
instead. (Keep the trigger behavior.) Optional while here: warn instead of silently `continue`-skipping a
cross-document `$sourceDescriptions.<name>.<workflowId>` dependency (full cross-doc execution stays deferred).

**Visualization (SEPARATE task, not Phase-7 runtime):** because there is no reordering, the execution
highlight stays sequential (unchanged). Add a **distinct `dependsOn` edge** to the graph and an **error/blocked
state** on a step whose gate fails. Tracked separately (belongs with the Phase-8 visualization work).

**Not in Phase 7:** async wait-with-timeout implementation (lands with Phases 8–11); cross-document
`dependsOn` execution (end-of-project Arazzo-source batch); any reordering/topological scheduling (explicitly
rejected as non-spec).

Tests: existing OpenAPI examples run unchanged; a step whose local `dependsOn` prerequisite completed runs
fine; a step whose `dependsOn` prerequisite did not run → workflow fails with a clear message; a failed
prerequisite does not satisfy the gate; LSP flags a cycle and a missing `stepId`; a **circular WORKFLOW-level
`dependsOn`** errors clearly instead of crashing (stack overflow).

</details>

### Phase 8: AsyncAPI Model Resolution — ✅ DONE

Goal: understand AsyncAPI sources (resolve + navigate + surface info) before real broker execution.
**NO visual/UI changes to the graph in this phase** — node appearance, badges, icons, and edges stay
exactly as they are (UI changes need team confirmation; they are parked in the final UI phase below).

**The three targeting forms, and the exact pointer shapes** — this is the reference the rest of the
async phases build on. A step targets an operation or a channel in one of three ways:

| form | shape | resolves to |
|---|---|---|
| `operationId` (bare) | `publishEvent` | an operation of that id in any declared source |
| `operationId` (scoped) | `$sourceDescriptions.<name>.<operationId>` | that operation in that source only |
| `channelPath` | `<source>#/channels/<key>` | an AsyncAPI channel (direction comes from the step's `action`) |
| `operationPath` | `<source>#/operations/<id>` (AsyncAPI) or `<source>#/paths/~1products/get` (OpenAPI) | an operation by JSON Pointer — `~1` = `/`, `~0` = `~` |

**Both source-reference spellings are accepted everywhere.** The spec REQUIRES a runtime expression
(`{$sourceDescriptions.<name>.url}#…`) in `channelPath`/`operationPath`, while a bare source name is
the common shorthand. One shared helper ([utils/sourceref.go](arazzo-designer-lsp/utils/sourceref.go):
`NormalizeSourceRef`, `SplitSourceRefAndPointer`, `ParseScopedOperationID`, `SplitJSONPointer` incl.
`~1`/`~0` unescaping) is used by navigation, hover **and** validation, so the three cannot disagree.
**Fixed here:** the validator previously reported the spec-mandated expression form as an "unknown
source description".

**Status by part:**
- **Part 1 — CLI resolver ✅ DONE.** [asyncapi_finder.go](../../arazzo-designer-cli/internal/runner/executor/asyncapi_finder.go) (+ `asyncapi_finder_test.go`): `FindChannelByPath` (`source#/channels/x` via JSON Pointer), `FindOperationByID` (bare + scoped, follows the operation's channel `$ref`), `ActionMismatch` detection. It **resolves/identifies** async targets only — it is **not** wired into step execution (no `Send`/`Receive`); that is Phase 9. *(`FindOperationByPath` — the third form at runtime — was missing here and only added in Phase 10; see that phase's "Phase 9 gap closed here".)*
- **Part 2 — LSP indexing + navigation + validation ✅ DONE.**
  - Indexing: [parser.go](arazzo-designer-lsp/navigation/parser.go) / [types.go](arazzo-designer-lsp/navigation/types.go) index AsyncAPI channels + operations (`extractChannels`, `ChannelInfo`, `AddChannel`/`LookupChannel`).
  - Navigation: [definition.go](arazzo-designer-lsp/server/definition.go) + [position_utils.go](arazzo-designer-lsp/server/position_utils.go) — go-to-definition for all three forms. Hardened during testing:
    - **Scoped to the document's declared `sourceDescriptions`**, not a workspace/directory scan — a reference resolves only inside the specs this Arazzo doc declares, never into an unrelated same-named op elsewhere. Per-file lookups (`LookupOperationInFile`/`LookupChannelInFile`) bypass the global deduped map. This is the phase's second big design decision: **name resolution is document-scoped**, because a source name means nothing outside the document that declared it.
    - **On open/change, only the declared sources are parsed/indexed** ([server.go](arazzo-designer-lsp/server/server.go) `indexDeclaredSources`) — the old directory-scan path (`BuildIndex`/`DiscoverOpenAPIFiles`) is now dead (marked `// NOT USED`).
    - **`$self`-aware source resolution** ([resolve.go](arazzo-designer-lsp/server/resolve.go)) mirrors the runner (spec §5.5), so navigation resolves relative source URLs exactly as execution does (standalone copy — the two Go modules cannot import each other; see Phase 3's limits).
    - **Hover uses the same scoped resolver as Go-to-Definition** (`lookupOperationInSources`), so the popup cannot disagree with the click target. Hover also covers `channelPath` (channel key + broker address) and `operationPath`.
    - **`operationPath` navigation is new** — it had never existed in any version.
    - **Indexing runs on open, change AND save**, always file-scoped: saving an Arazzo file re-resolves and re-indexes its declared sources (so a newly added `sourceDescription` works without reopening); saving a source spec re-indexes that file (AsyncAPI files included, not just `openapi:`).
    - **Per-document typed source registry** ([server/source_registry.go](arazzo-designer-lsp/server/source_registry.go)) — for each Arazzo document it records every declared source's name, declared `type`, the type the file **actually** is (`OpenAPIFile.SpecType`), resolved file URI, and a remote flag; exposes `AsyncSources`/`RESTSources` so **event-driven sources are tracked separately from REST ones**, plus `TypeMismatch()` when a file contradicts its declared type. Entries are document-scoped and dropped on close. Surfaced to clients via the additive **`arazzo/getSourceInfo`** LSP method (`{sources, async, rest}`); `arazzo/getModel`'s shape is unchanged.
  - **Part 3 — Visualizer properties panel ✅ DONE.** [NodePropertiesPanel.tsx](arazzo-designer-visualizer/src/views/WorkflowView/NodePropertiesPanel.tsx) shows, on a clicked step: a **Step Type** field, an **AsyncAPI** section (`channelPath`/`action`/`correlationId`/`timeout`), and a **Depends On** section. **Properties panel ONLY** — no node/graph/badge/edge changes (those stay in Phase 13).

**Step Type resolution rules** (properties panel): `channelPath`/`action` → AsyncAPI; a **scoped**
`operationId` resolves to its source's declared type; a **bare** `operationId` resolves only when the
document declares exactly one typed source, otherwise it falls back to OpenAPI; `workflowId` →
Workflow.

**Diagnostics added here:**

| condition | severity |
|---|---|
| `channelPath` present but `action` absent | **error** — direction is otherwise undefined |
| `channelPath` / `operationPath` not `<source>#<pointer>` | **error** |
| `channelPath` / `operationPath` / `operationId` names an unknown source description | **warning** — it may simply be unresolvable from the editor |
| `channelPath` source is not `type: asyncapi` | **error** |
| `operationPath` source is `type: arazzo` | **error** — use `workflowId` |
| scoped `operationId` not `$sourceDescriptions.<name>.<operationId>` | **error** |

The **`operationId`/`action` mismatch** diagnostic was originally deferred out of this phase because it
needs cross-source resolution the validator could not do — it lands in Phase 9 via the injected
step-action resolver.

Tests: AsyncAPI source loads ✅; op/channel indexed ✅; **all three targeting forms** navigate to the right file+line in **both source-reference spellings** ✅; hover matches the click target for every form ✅; navigation stays scoped to declared sources ✅; `$self`-aware resolution matches the runner ✅; per-document registry records declared/resolved types, splits async vs REST, flags type mismatches, and is dropped on close ✅; save re-indexes declared sources ✅; channelPath-without-action errors ✅; targeting validation ✅; async metadata + Step Type shown in the properties panel ✅; graph rendering otherwise unchanged ✅. Examples: [examples/development_testing/async_test/phase8/](../../examples/development_testing/async_test/phase8) (01 panel/nav, 02 operationId, 03 async validation, **04 every targeting form × both spellings, 05 targeting validation**) — 04 and 05 are also test fixtures, so the shipped examples are verified to behave exactly as their headers claim.

**Limits / deferred:**
- **A whole `channelPath` value is not one clickable link** — it needs a DocumentLink provider.
  Ctrl+click and hover already navigate correctly; the link is just segmented.
- **The dead directory-scan code is still present** (`BuildIndex`/`DiscoverOpenAPIFiles`, marked
  `// NOT USED`) — removal is in the end-cleanup batch.
- A **bare** `operationId` in a document with several typed sources cannot be resolved to a type with
  certainty, so the panel falls back to OpenAPI. Scoping the id removes the ambiguity.
- The registry records a `TypeMismatch()` but nothing surfaces it as a diagnostic yet.

### Phase 9: AsyncAPI Adapter Runtime — ✅ DONE (blocking model; in-memory adapter)

Goal: make AsyncAPI steps actually EXECUTE. Mostly CLI runner work, but the last three bullets also
touch the LSP (a validator hook) and the visualizer (rendering the new message spans) — an async step
should behave, be diagnosed, and be inspected exactly like a REST step.

**The design decision that shapes everything after it: the BLOCKING model (option (a)).** The spec
frames `dependsOn` around *non-blocking/asynchronous* steps, which allows two models — (a) a receive
that waits inline up to `timeout`, with `dependsOn` staying the pure Phase-7 gate, or (b) a receive
that starts listening in the background while the workflow proceeds, with a later step's `dependsOn`
doing the waiting. **(a) was chosen** as the simpler model that makes async steps behave like every
other step. (b) is deferred to Phase 14 — and until then, Phase 7's "started but not completed → wait
with timeout" branch has nothing to wait for.

**Implemented:**
- **Adapter interface + in-memory adapter** — [adapter.go](../../arazzo-designer-cli/internal/runner/executor/adapter.go) (`Adapter` = `Send`/`Receive`/`Name`, normalized `Message`) and [adapter_inmemory.go](../../arazzo-designer-cli/internal/runner/executor/adapter_inmemory.go) (broker-less FIFO queues + timeout + a simple correlation heuristic). Default adapter is in-memory; a nil adapter yields the clear "requires a configured adapter" error. Real brokers = Phase 11.
- **Send/receive wiring** — [async_executor.go](../../arazzo-designer-cli/internal/runner/executor/async_executor.go): `resolveAsyncTarget` routes a step to the async path when it has a `channelPath` or an `operationId` that resolves to an AsyncAPI operation (OpenAPI ops stay on the HTTP path). `send` builds payload/headers (reusing `ParameterProcessor`), serializes (basic JSON at this point) and `Send`s; `receive` evaluates `correlationId`, `Receive`s with `timeout`. Both then run the **SAME `SuccessCriteriaChecker` and `OutputExtractor` as the HTTP path** (fed `$message` instead of `$response` via one added `"message"` context key) — no criteria/output logic is duplicated, and `$message` was already supported by the evaluator (Phase 5).
- **A send step is not special.** `successCriteria` and `outputs` work on **both** directions. Inside a `receive`, `$message` is the message that arrived; inside a `send`, it is the message that step published (same `{header, payload}` shape). That makes request/reply work without repeating an expression: a send records what it published (`outputs: {sentId: $message.payload.orderId}`) and a later receive correlates on `$steps.<send>.outputs.sentId`.

**The `Message` contract** (`adapter.go`) — the normalized shape every adapter speaks:

| field | meaning |
|---|---|
| `Payload` | the **decoded** body, backing `$message.payload` |
| `Headers` | backing `$message.header.*` |
| `Raw` / `ContentType` | the **serialized** form (best-effort here; formalized in Phase 10) |
| `Metadata` | adapter details (topic, transport) |

**`correlationId` is always honoured** — the phase's sharpest bug fix. It was only used when it was a
`$` runtime expression; a literal (`correlationId: "OP-2"`) evaluated to nil and the receive **silently
fell back to unfiltered**, returned an unrelated message, and reported SUCCESS. The four states now:

| `correlationId` | behaviour |
|---|---|
| absent / empty | unfiltered FIFO take, **with a warning** that it may consume a message this workflow did not expect |
| a literal (`OP-2`) | used **as the id** |
| a runtime expression that resolves | its resolved value is the id |
| a runtime expression that resolves to **nothing** | the step **FAILS** — *refusing to fall back to an unfiltered receive* |

That last row is the rule worth remembering: **a declared correlation that cannot be resolved is an
error, not a fallback.** Silently degrading to an unfiltered receive is worse than failing, because it
returns a plausible wrong message and calls it success.

**Other enforcement rules:**

| condition | outcome |
|---|---|
| `channelPath` without `action` | runtime **hard error** — direction undefined |
| step `action` contradicts the AsyncAPI operation's `action` | **operation wins**, plus a warning (the spec defines no conflict rule, so this does not hard-fail) |
| `timeout` absent or `<= 0` on a receive | defaults to **30s** |
| no message arrives in time | step fails; the span closes as an error carrying the reason |
| declared `successCriteria` | never silently skipped on **either** direction |
| adapter not configured (nil) | *AsyncAPI execution requires a configured adapter for this protocol* |

- **Async direction resolution for the LSP** — the validator only sees the Arazzo text, so it could classify a step as send/receive only when the step wrote `action:` itself. It now takes an optional resolver (`WithStepActionResolver`), which the server wires to the existing operation index ([definition.go](arazzo-designer-lsp/server/definition.go) `resolveStepAsyncAction`) using the same lookups navigation uses. That makes the direction of an `operationId`/`operationPath` step known and enables two editor diagnostics that previously could not fire on the spec-preferred form: **a receive with no `correlationId`**, and the **`action` vs operation-action mismatch** deferred from Phase 8. Both are warnings; **when the operation cannot be resolved the checks stay quiet** rather than guessing. *(These two diagnostics silently never fired until Phase 10 fixed an indexing race — see that phase.)*
- **Run-log parity with REST steps** — [async_telemetry.go](../../arazzo-designer-cli/internal/runner/executor/async_telemetry.go). A REST step emits a child `http` span (request on start, response on end) which the Logs tab renders under the step; an async step now emits the equivalent **`message` span** (new `telemetry.SpanKindMessage`), nested under the step span exactly as the HTTP span is.

**Message-span attributes** (the async analogue of the HTTP span; `messaging.content_type` was added in
Phase 10):

| attribute | on | analogue |
|---|---|---|
| `messaging.operation` (`send`/`receive`) | both | — |
| `messaging.channel` | both | `http.url` |
| `messaging.adapter` | both | — |
| `messaging.correlation_id` | receive | — |
| `messaging.timeout_ms` | receive | — |
| `messaging.message.body` / `.headers` | both | `http.request.body` / `http.response.body` — published up front on a send, reported **on arrival** for a receive |
| `messaging.content_type` | both (Phase 10) | `Content-Type` |

**Telemetry lives in the executor, not the adapters**, so adapters stay pure transport and every future
broker is instrumented for free — which is exactly what happened in Phase 11. The visualizer's Logs tab
collects `message` spans alongside `http` ones and renders them with the same card layout
([LogsTab.tsx](arazzo-designer-visualizer/src/views/WorkflowView/LogsTab.tsx) `MessagePairCard`).

Existing run telemetry drives the node red/green (received → success, timed out → failure). Examples
[examples/development_testing/async_test/phase9/](../../examples/development_testing/async_test/phase9) 01–09 all behave as documented (5 pass,
4 fail on purpose; `02` and `08` need their documented `$inputs`).

**Limits / deferred:**
- **The non-blocking receive model (b)** and the `dependsOn` "started-but-not-completed → wait-with-timeout"
  branch — Phase 14.
- **`operationPath` steps were not routed to the async path at all** here (`resolveAsyncTarget` only
  looked at `channelPath` and `operationId`), so the third targeting form failed with "Operation not
  found" even though the LSP navigated and validated it happily. Found and fixed in **Phase 10**.
- The in-memory adapter's correlation is **a value-match heuristic over the whole message**, not a
  schema-declared correlation location — it matches any scalar anywhere in the payload. Real
  correlation locations remain deferred past Phase 11.
- Serialization here is plain `json.Marshal` inline; the real serializer layer is Phase 10.
- The in-memory adapter carries the **decoded** `Payload` alongside `Raw`, so nothing exercises the
  deserialize path until a real broker exists (Phase 11).

<details><summary>Original design — kept for reference</summary>

Goal: a runtime boundary to send/receive messages without hard-coding any broker.

Key idea: the runner implements **adapters/connectors**, not brokers. Kafka/RabbitMQ/MQTT/NATS/
WebSocket/cloud queues are external systems.

Core interface: `Send(channel, message, options)` and
`Receive(channel, correlationId, timeout, options)`, returning a normalized message
(headers, payload, raw bytes, content type, metadata like topic/queue/channel).

Runner behavior:
- `action: send` → resolve op/channel, evaluate params & body, serialize, `Send`, store send metadata.
- `action: receive` → resolve op/channel, evaluate `correlationId`, `Receive`, enforce
  `timeout`, expose `$message`, evaluate `successCriteria`, extract outputs from `$message`.
- **`channelPath` requires `action`** → without it the runner can't choose send vs receive → hard error.
- **`operationId`/`action` mismatch** → the AsyncAPI document's operation action WINS; log a warning
  about the contradiction (spec doesn't define a conflict rule, so we don't hard-fail on this).

Blocking model & `dependsOn` (design decision to finalize here):
- The spec frames `dependsOn` around *"non-blocking/asynchronous"* steps (§5.8.5). Two viable models:
  (a) **blocking receive** — the receive step waits (up to `timeout`) inline; `dependsOn` stays a pure
  gate (Phase 7). Simpler. (b) **non-blocking receive** — the step starts listening in the background,
  the workflow proceeds, and a later step's `dependsOn` is what *waits* for completion. Pick (a) first
  unless a real use-case needs (b).
- When a receive step (or a `dependsOn` on a not-yet-complete async step) is waited on: wait up to
  `timeout`; **received in time → step completes (success);** **timed out → step fails.** This is the
  `dependsOn` "started-but-not-completed → wait-with-timeout" branch deferred from Phase 7 — it lands here.
- Execution-status visualization (existing node red/green driven by run telemetry) then reflects it:
  a completed async step shows success, a timed-out one shows failure. (No new node *styling* — that's
  Phase 13; this is just the existing pass/fail status coloring.)

Initial adapters: in-memory/test adapter; clear error when a real broker adapter is required
but unconfigured: `AsyncAPI execution requires a configured adapter for this protocol`.

Tests: in-memory send; in-memory receive matches; receive ignores non-matching correlation ids;
receive times out; `$message.payload` criteria & outputs work.

</details>

### Phase 10: Message Serialization Layer — ✅ DONE (JSON + text; Avro/Protobuf stubbed)

Goal: separate message **shape** (headers/payload the runtime reasons about) from **wire format**
(the bytes a channel carries) so adapters don't each reinvent serialization.

**Implemented (CLI runner):**
- **`Serializer` interface + `SerializerRegistry`** — [serializer.go](../../arazzo-designer-cli/internal/runner/executor/serializer.go).
  `Serializer` = `Serialize`/`Deserialize` + `Name`/`ContentType`. The registry maps a content type
  to a serializer: empty → default JSON; `; charset=…` parameters stripped; case-insensitive; a
  `<x>+json` structured suffix → JSON; an **unknown content type is a hard error** (never guesses a
  wire format) naming the types that actually encode separately from the ones that are only
  recognized — listing a stub as "supported" would point the reader at a different failure.
- **Serializers:** JSON (`application/json`, default) and **text/plain** are fully implemented;
  **Protobuf** (`application/x-protobuf`, `application/protobuf`) and **Avro** (`application/avro`,
  `avro/binary`) are registered as **stubs** — they select cleanly and fail with a plain "not
  supported yet" rather than looking like a typo (real codecs land with the brokers in Phase 11).
- **Wired into the runtime** — [async_executor.go](../../arazzo-designer-cli/internal/runner/executor/async_executor.go):
  `executeSend` picks the serializer from the resolved content type and encodes the payload to
  `Message.Raw` (replacing the inline `json.Marshal`); `executeReceive` **deserializes `Raw` back
  into `$message.payload`** when the adapter delivers bytes-only. The in-memory adapter still carries
  the decoded `Payload`, so existing JSON workflows are byte-for-byte unchanged; the deserialize path
  is what a real broker (Phase 11) will exercise. Registry lives on `StepExecutor.Serializers`
  (default set from `NewDefaultSerializerRegistry`).
- **Content-type resolution follows the spec, not a hardcoded JSON default.** Arazzo §5.8.14.1: *"The
  Content-Type for the request content. If omitted then refer to Content-Type specified at the targeted
  operation to understand serialization requirements."* Send originally went straight from an absent
  step `contentType` to JSON, skipping the targeted operation entirely — so a step omitting the field
  published JSON onto a channel the AsyncAPI document declared as `text/plain` (`"hi"` with quotes
  instead of bare `hi`). Both directions now resolve **step `contentType` (send) / transport-carried
  type (receive) → AsyncAPI message `contentType` → document `defaultContentType` → JSON**, via
  `AsyncInfo.DeclaredContentType()`. Steps 2–3 are AsyncAPI's own precedence (*"When omitted, the value
  MUST be the one specified on the defaultContentType field"*); `defaultContentType` was previously
  ignored altogether. A channel's messages resolve **through `$ref`** (`$ref: '#/components/messages/x'`
  is how a real document is written; reading the channel map directly finds only a `$ref` key and would
  silently miss the declaration) — via the JSON Pointer resolver already used for channels and
  operations, in the runtime and in the LSP indexer alike. The step's value stays authoritative when present — the document is consulted
  only on omission — and a disagreement between the two logs a runtime warning.
- **Editor diagnostics for the same rule, in BOTH directions** (LSP). A receive chooses a serializer
  too, so it faces the same questions — only the advice differs, since it has no `requestBody` to
  settle anything in. Where **neither** the step nor the AsyncAPI document declares a content type,
  **warning** (information until 2026-12-07): the message will be serialized (or decoded) as JSON —
  legal, but an assumption nothing in either document states. Where the document declares **more than one**, **warning**: which
  one will be used, plus how to settle it (`contentType` on the step for a send; one format per channel
  for a receive). And on a send whose `contentType` **disagrees** with the document, a warning that the
  step's value overrides the AsyncAPI declaration, so the published message
  will not match the format the channel's contract describes. Both need a fact outside the Arazzo text,
  so the validator takes a second injected resolver (`WithStepContentTypeResolver`, alongside Phase 9's
  action resolver — the two are now grouped as `diagnostics.StepResolvers`). Indexing resolves each
  channel's declared type at parse time (`ChannelInfo.ContentType`) and records the channel an
  operation targets (`OperationInfo.ChannelKey`), so `channelPath`, `operationId` and `operationPath`
  steps all reach the same declaration. A channel may declare SEVERAL formats (one per message), which
  the document cannot resolve on its own — both layers keep the whole set (`ChannelInfo.ContentTypes`,
  `AsyncInfo.DeclaredContentTypes`) rather than one value, so a third diagnostic warns that more than
  one is declared and names the deterministic pick, and a step naming the channel's SECOND format is
  correctly NOT reported as a disagreement. Comparison lives in `utils.SameMediaType`, shared by the
  indexer and the validator (the runner keeps its own copy — the modules cannot import each other). Media types are compared the way the runtime keys on them
  (parameters dropped, `+json` suffix → JSON), so equivalent spellings never report a mismatch.

- **A structured payload is not text.** `TextSerializer` stringified anything it didn't recognise, so
  an object payload on a text/plain channel went on the wire as Go's own map rendering
  (`map[kind:deploy note:v3]`) — unreadable to any consumer and silently wrong. It now fails with a
  clear message naming the fix. This became reachable *without the author writing `text/plain`
  themselves* once the AsyncAPI declaration started selecting the serializer for them, so the two
  changes ship together. Scalars (numbers, booleans) still stringify — they have an unambiguous text
  form. Registry lookups were also tightened: a `+json` suffix on a registry with no JSON serializer
  reports the content type as unsupported instead of returning a nil `Serializer` with a nil error, and
  `mustGet` panics on a missing alias target (a constructor-order programming error) rather than
  wrapping nil and failing at the first message that uses it.

**Tests:** `serializer_test.go` (registry selection incl. params/case/`+json`/unknown-error; JSON
round-trip + empty/invalid body; text round-trip; structured payload rejected; stub serializers fail
clearly; `+json` on a JSON-less registry) and `async_executor_test.go` cases (receive **deserializes
raw bytes** into `$message.payload`; text/plain send produces raw text; unsupported content type fails
at send; the full step → document → `defaultContentType` → JSON chain; `$ref`'d message declarations;
all three targeting forms resolving to the same channel and content type; an OpenAPI `operationPath`
staying on the HTTP path). LSP: `navigation` covers declared/`$ref`'d/absent content types and the
operation→channel link; `validator` covers both diagnostics incl. severity and normalization; and
`server/contenttype_test.go` drives the **real server resolvers end-to-end**, which is what exposed the
indexing race below. Examples cover **every scenario**:
[examples/development_testing/async_test/phase10_serialization/](../../examples/development_testing/async_test/phase10_serialization) — 01
text/plain, 02 JSON default, 03 unsupported-content-type (fails), 04 protobuf-stub (fails), 05
avro-stub (fails), 06 content-type normalization (`+json` suffix + `; charset` params → JSON), **07 the
AsyncAPI document deciding the format for a step that declares none** (two channels, two formats, one
workflow), **08 a `$ref`'d message declaration reached by `operationPath`**, **09 step/document
disagreement** (the step's value overrides the declaration, warned in both the editor and the run log), **10 document-level
`defaultContentType`** plus a message overriding it, **11 an object payload on a text/plain channel**
(fails), **12 all three targeting forms** reaching the same `$ref`'d declaration — the regression guard
for the `operationPath` routing fix — and **13 a channel declaring two different message formats**,
where the runtime guesses deterministically and says which step had to guess. Two AsyncAPI sources back them: `notifications.asyncapi.yaml`
(per-message declarations, one `$ref`'d, one untyped channel) and `telemetry.asyncapi.yaml` (root
`defaultContentType` + a message that overrides it).

**Which serializer ran is now reported, not just decided.** A workflow's outputs cannot reveal it —
the in-memory adapter hands the receive step the decoded payload alongside the bytes, so the output is
identical either way. Three places now say it explicitly:
- **send log**: the resolved encoder plus the exact bytes, quoted and length-capped
  (`as text/plain (9 bytes): "all clear"` vs `as application/json (6 bytes): "\"beta\""`) — the quoting
  is what makes a text `beta` (4 bytes) distinguishable from a JSON `"beta"` (6);
- **receive log**: `decoded as <content type>`, resolved through the same chain even when the payload
  arrived pre-decoded and no decode was needed — plus a warning when the decoder had to be GUESSED (the
  transport carried no content type and the channel declares several), which is the case that silently
  corrupts a payload against a real broker;
- **the run-log span**: a `messaging.content_type` attribute on both directions, which the visualizer's
  Logs tab renders in the Channel block as **Encoder** (send) or **Decoder** (receive), beside Adapter
  and Correlation ID. `timeout` was dropped from that block — it is a value declared on the step and
  already shown in the properties panel, not something the run produced; the span still carries it.

The README explains how to read all of it, and lists which steps should show the information/warning
diagnostics in the editor, so the LSP half is testable by hand too.
Scenario 02 targets a channel that declares nothing, so it exercises the JSON last resort rather than a
declared `application/json`. The one path not expressible as an example — receive-side deserialize of
raw bytes (real-broker path; the in-memory adapter always carries a decoded payload) — is covered by
unit tests, including the case where the bytes arrive with **no** content type and the AsyncAPI
declaration is the only thing that says how to decode them. All green (both module build/vet/test +
examples e2e).

**Diagnostics race closed here:** the validator's source-backed resolvers (Phase 9's action resolver
and Phase 10's content-type resolver) read the operation index, but `DidOpen`/`DidChange` start
indexing in a **background goroutine** and call `provideDiagnostics` immediately after — so on a fresh
open the index was usually still empty and every source-dependent check silently stayed quiet. Both
resolvers now call `ensureSourcesIndexed` (cache-backed, per-document lock) instead of
`resolveDocSources`, exactly as Definition/Hover already did, making the checks deterministic rather
than dependent on which goroutine wins. Found only by testing the resolvers end-to-end through the
server rather than layer by layer — the per-layer unit tests all passed while nothing worked in situ.

**Phase 9 gap closed here:** async steps could only be targeted by `channelPath` or `operationId` —
`resolveAsyncTarget` never looked at **`operationPath`**, so a step using the third targeting form was
not recognised as async at all, fell through to the HTTP path and failed with "Operation not found",
even though the LSP navigated, hovered and validated it happily. `AsyncFinder.FindOperationByPath`
resolves the pointer and follows the operation's channel `$ref` (shared with `FindOperationByID` via
`attachOperationChannel`), and returns nil for an OpenAPI operation — AsyncAPI 3.0 makes `action`
REQUIRED on an Operation Object and OpenAPI has no such field — so REST steps using `operationPath`
still reach the HTTP executor untouched.

**Deferred:** real Protobuf/Avro/CloudEvents codecs + schema-registry config (Phase 11 alongside the
brokers that need them); binary passthrough is not yet a distinct serializer (add when a broker needs it).

**Known gaps (end-cleanup batch, not blocking):** **Only LOCAL `$ref`s are followed.**
`resolveLocalRef` (runtime) and its LSP twin resolve `#/components/messages/x` and return anything else
— `./messages.yaml#/UserSignedUp`, `../shared/msgs.yaml#/Order`, `https://example.com/m.yaml#/Order` —
**unchanged**, i.e. as the bare `{$ref: …}` map. Everything read through a message object is therefore
invisible behind an external reference: its `contentType` (so the channel looks undeclared and the
JSON last resort applies) and its `correlationId.location` (so correlation falls back to scanning the
whole message, Phase 11). Both fallbacks announce themselves — an `information` diagnostic and a
runtime warning respectively — so the behaviour is not silent, but neither says the *cause* was an
unresolvable external ref, which is the confusing part: the document plainly declares the thing the
tooling reports as missing. Splitting AsyncAPI definitions across files is ordinary practice, so this
is worth closing; it needs the loader's `$self`-aware resolution (Phase 3) reused for `$ref` targets in
both modules, plus a diagnostic naming the unresolved reference rather than reporting a false absence.
REST steps encode through
`httpexec.buildRequestBody`, a separate encoder that never consults the registry and whose rules are
looser (substring `"json"` match; an unknown content type is silently stringified rather than erroring;
form-encoding exists only there) — so the same `contentType` value can behave differently on a REST and
an async step. `serializerRegistry()` lazily assigns `se.Serializers` without a lock — harmless today,
a data race once Phase 14 runs steps in goroutines. `resolveDocSources` re-parses the Arazzo document
once per step during diagnostics (pre-existing; now also takes the per-document indexing lock), which
is wasted work on a large document — hoist it to one resolution per diagnostics pass. On send,
`Message.ContentType` is stamped with the serializer's canonical type, so a vendor type
(`application/vnd.order+json`) reaches the wire as `application/json`; no effect today since neither
MQTT 3.1.1 nor WebSocket carries the field. An empty `text/plain` payload serializes to zero bytes, so
on the real-broker path it decodes back to nil rather than `""`. The LSP does not flag a structured
payload on a text/plain channel — the runtime error is clear, but the editor could catch it earlier.

<details><summary>Original design — kept for reference</summary>

Goal: separate message shape from wire format so adapters don't each reinvent serialization.

Architecture: step builds a logical message (headers/payload/correlationId/contentType) →
serializer → bytes/string → adapter Send/Receive → deserializer → `$message.payload`.

Initial: JSON first; plain text if trivial; binary passthrough only when explicitly configured.
Future: Avro, Protobuf, CloudEvents, custom — via a **serializer registry** keyed by content
type / AsyncAPI message binding (`application/json`→JSON, `text/plain`→text,
`application/x-protobuf`→Protobuf, `application/avro`→Avro). Protobuf needs `.proto`/descriptor
info; Avro needs a schema/registry — both are adapter/serializer config, and runtime should
fail clearly rather than guess when schema info is absent.

Tests: JSON send serializes; JSON receive deserializes into `$message.payload`; unsupported
content type fails clearly; registry selects the right serializer; placeholder tests document
Protobuf/Avro expectations until implemented.

</details>

### Phase 11: Real Broker Adapters — ✅ DONE (WebSocket + MQTT; Kafka deferred)

Goal: real network transports behind the Phase-9 `Adapter` interface, selected from the AsyncAPI
document (Arazzo has no broker field — `servers.protocol`/`host` is the source of truth).

**Where the transport comes from, and why it has to be the AsyncAPI document.** An Arazzo workflow says
"send on this channel"; there is no field anywhere in the Arazzo spec that names a broker, a host, or a
protocol. AsyncAPI has exactly that, in its `servers` section. So the runner reads the transport out of
the *source description* the step targets, not out of the Arazzo document, and the runner itself never
learns anything broker-specific — everything below sits behind the Phase-9 `Adapter` interface.

**Implemented (CLI runner):**
- **Shared `messageBuffer`** — [adapter_buffer.go](../../arazzo-designer-cli/internal/runner/executor/adapter_buffer.go).
  Brokers deliver **asynchronously** (a subscription callback, a reader goroutine) while the runner
  consumes **synchronously** (a blocking `receive` with a timeout); this buffer is the queue between
  those two worlds. The per-channel FIFO + correlation matching + wait-until-deadline logic was
  extracted from the Phase-9 in-memory adapter so ALL adapters reuse one implementation rather than
  each reinventing it — `InMemoryAdapter` shrank to a thin `push`/`receive` wrapper. Correlation gained
  a **raw-bytes fallback** (`bytes.Contains` on `Raw`) for messages that arrive as bytes with no
  decoded payload, which is every message from a real broker.
- **`WSAdapter`** — [adapter_ws.go](../../arazzo-designer-cli/internal/runner/executor/adapter_ws.go)
  (gorilla/websocket). A WebSocket is a bidirectional pipe to one URL, so the **channel address maps to
  the URL path** and the adapter keeps **one connection per channel**
  (`ws(s)://host/<channel address>`). A reader goroutine drains every incoming frame into the buffer;
  `Send` writes **text frames** behind a write mutex (gorilla permits only one concurrent writer) with
  a write deadline; `wss` gets TLS from the dialer. A connection that errors is closed, dropped, and
  redialed on next use.
- **`MQTTAdapter`** — [adapter_mqtt.go](../../arazzo-designer-cli/internal/runner/executor/adapter_mqtt.go)
  (eclipse/paho.mqtt.golang v1.5.1). Channel address = MQTT **topic**; QoS 1 both ways; retain false.
  The load-bearing decision: **`Send` subscribes to the topic BEFORE it publishes.** Without that a
  `send` followed by a `receive` on the same channel can never work against a real broker — the message
  is published and gone before the receive step starts. Subscribing first means the broker echoes our
  own publication back to our own subscription and the receive finds it. The paho client sits behind a
  four-method `mqttClient` interface (`Connect`/`Publish`/`Subscribe`/`IsConnected`) purely so unit
  tests can substitute a fake and exercise the round trip with no network.
- **Adapter selection** — [adapter_select.go](../../arazzo-designer-cli/internal/runner/executor/adapter_select.go).
  `adapterFor(info)` reads the targeted source's `servers` and maps `protocol` to an adapter. The
  server is picked **first by sorted server name** — Go map iteration is randomized and the choice has
  to be repeatable across runs (the same hazard Phase 10 hit with message keys). Servers missing either
  `protocol` or `host` are skipped. Adapters are **cached per `protocol://host`** on
  `StepExecutor.asyncAdapters`, so every step against one broker shares a single connection.

**Protocol → transport mapping (exact forms).** `host` may carry an explicit `:port`; the default port
is applied only when it does not.

| `servers.<name>.protocol` | adapter (`Name()`) | connects to | notes |
|---|---|---|---|
| `ws` | `websocket` | `ws://<host>/<channel address>` | one connection per channel |
| `wss` | `websocket` | `wss://<host>/<channel address>` | TLS via the dialer |
| `mqtt` | `mqtt` | `tcp://<host>:1883` | channel address = topic |
| `mqtts`, `secure-mqtt` | `mqtt` | `ssl://<host>:8883` | AsyncAPI 3.0 spells TLS MQTT `secure-mqtt` |
| `kafka`, `kafka-secure` | — | — | **hard error**, planned future phase |
| *anything else* | — | — | **hard error**, unsupported protocol |
| *no `servers` section* | `in-memory` | nothing | Phase-9 in-process queues |

That last row is why **every Phase 9 and Phase 10 document, example and test kept working untouched**:
absent `servers` means the default adapter, which is the only one those phases ever had.

**Rules — what fails, what warns, what happens silently.**

| condition | outcome |
|---|---|
| `protocol: kafka` / `kafka-secure` | step fails: *the "kafka" protocol is not yet supported: a Kafka adapter (with Avro/Protobuf schema support) is a planned future phase …* |
| any other unrecognized `protocol` | step fails: *unsupported AsyncAPI server protocol "…" — supported: ws, wss, mqtt, mqtts (and in-memory when no servers are declared)* |
| no `servers`, or none with both `protocol` and `host` | in-memory adapter, **no message** — this is the supported Phase 9/10 mode, not a fallback worth warning about |
| broker connect / dial failure | step fails, naming the URL that was tried |
| MQTT connect, subscribe or publish exceeding 10s | step fails: *mqtt \<op\> timed out after 10s* |
| no matching message before the step's `timeout` | step fails via `ErrReceiveTimeout`, with **different wording** for a correlated wait (*no message matching correlationId "x" arrived*) than an uncorrelated one (*no message arrived*) |
| `Send` called with a nil message | adapter refuses rather than publishing an empty message |
| transport carries no content type on receive | resolved from the AsyncAPI document via the Phase-10 chain (see below); a **warning** when the channel declares more than one format |
| `correlationId` resolves to empty | **silent** — the receive becomes an unfiltered FIFO take (see the gotcha below) |

**Kafka is refused loudly and deliberately, not merely "not built yet."** It gets its own error rather
than falling into the generic unsupported-protocol branch because Kafka is precisely where Avro and
Protobuf are actually used — and those are still Phase 10's stubs. The `TODO` in `adapter_select.go`
couples them on purpose: **a Kafka adapter and real Avro/Protobuf codecs (plus schema-registry config)
land together**, because shipping the transport alone would give users a broker that cannot encode its
own ecosystem's formats.

**Content type on the receive path — where Phase 10 stops being theoretical.** MQTT 3.1.1 and WebSocket
carry **no content-type field at all** (MQTT 5.0 added one; a different client library). So on a real
broker the bytes arrive with no format label and the AsyncAPI document is the *only* thing that says
how to read them. Phase 10 built that decode path but nothing exercised it, because the in-memory
adapter always hands the receive step a pre-decoded payload. Phase 11 is where it does real work:
`executeReceive` resolves **transport-carried type → AsyncAPI message `contentType` (through `$ref`)
→ document `defaultContentType` → JSON**, warns when the channel declares several formats, and logs
`decoded as <content type>` either way.

**Correlation matching, in precedence order** (`messageMatchesCorrelation`). An empty id matches
anything; otherwise the first hit wins:
1. `Metadata["correlationId"]` equals the id;
2. any header value equals the id;
3. any scalar anywhere in the decoded payload equals the id (recursing through maps and slices);
4. **for bytes-only messages** (every real-broker message): the id appears as a **substring of `Raw`**.

Step 4 is a deliberately blunt heuristic — it can match a token that happens to appear anywhere in the
body, including inside an unrelated field. Correlation from schema-declared locations is deferred.

**Gotcha worth remembering: a correlation that does not MATCH is indistinguishable from no message at
all.** The four `correlationId` states are Phase 9's (a bare literal **is** honoured as the id; only an
*absent* one means unfiltered FIFO, and an expression resolving to nothing is a hard error). What bites
on a real broker is the fifth situation, which is not an error state at all: the id resolves fine but
**no arriving message carries it**, so every message is skipped and the step times out looking exactly
like a dead channel. Running an example with the wrong `$inputs` value reproduces this — see
`06-mqtt-text-plain`, whose payload hardcodes `txt-8`, so any other token times out. The public-broker
examples depend on this filtering to ignore strangers' traffic on the shared topic and the WebSocket
server's greeting banner.

**Fixed values and defaults** (all constants, none configurable yet):

| value | setting |
|---|---|
| MQTT connect / subscribe / publish timeout | 10s (`mqttOpTimeout`) |
| MQTT QoS (publish and subscribe) | 1 |
| MQTT retain | false |
| MQTT client id | `arazzo-runner-<unix nanos>`, clean session |
| WebSocket dial / write timeout | 10s each |
| WebSocket frame type | text |
| buffer poll interval | 10ms |
| receive timeout when the step declares `<= 0` | 30s |

**Tests** ([adapter_phase11_test.go](../../arazzo-designer-cli/internal/runner/executor/adapter_phase11_test.go)) —
10 tests, all runnable with no network: buffer raw-byte correlation; WS round trip, connect failure,
and a **full `ExecuteStep` end-to-end against a real local WebSocket echo server** (`httptest`); MQTT
subscribe-before-publish, round trip, timeout and broker-URL mapping through the fake client; adapter
selection incl. kafka/unknown errors, in-memory fallback and per-broker caching. Plus an **opt-in real
broker integration test** gated on `ARAZZO_TEST_MQTT_BROKER` (verified green against
broker.hivemq.com), so CI never depends on public infrastructure. Correlation locations and
pre-subscription add 13 and 6 more (`correlation_location_test.go`, `prewarm_test.go`), plus 2 driving
the real LSP server — 31 across both modules, all offline.

**Examples** — [examples/development_testing/async_test/phase11/phase11_common/](../../examples/development_testing/async_test/phase11/phase11_common). Unusually, the network
ones run against the **real public internet**; all ten were re-verified after the Phase-10 restack.

| file | shows | expected |
|---|---|---|
| `01-mqtt-roundtrip` | MQTT publish + subscribe via `channelPath` (HiveMQ) | ✅ `sentBack = 21.5` |
| `02-ws-echo` | WebSocket send + receive over `wss` (echo.websocket.org) | ✅ `echoed` |
| `03-kafka-unsupported` | `kafka` protocol | ❌ planned-future error |
| `04-mqtt-operationid` | MQTT via `operationId` (direction from the operation's `action`) | ✅ `got = 19` |
| `05-mqtt-timeout` | MQTT receive on a quiet topic | ❌ *timed out after 3s: no message arrived* |
| `06-mqtt-text-plain` | **text/plain over MQTT** — the decoder can only come from the document | ✅ bare-string `heard` |
| `07-mqtts-tls` | MQTT over TLS (`mqtts` → `ssl://…:8883`) | ✅ `sentBack = 23.7` |
| `08-ws-timeout` | WebSocket receive with no matching frame | ❌ *no message matching correlationId* |
| `09-unknown-protocol` | `amqp` protocol | ❌ unsupported-protocol error |
| `10-inmemory-fallback` | no `servers` → in-memory, no network | ✅ |

The networked examples need their documented `$inputs` token (`06` uses `txt-8`, the rest `demo-42`);
running them without inputs produces a correlation-filter timeout, not a transport failure — the same
expression gotcha above, and a good reminder that **an example run without its inputs is not a failing
example**. Re-verified after the restack: Phase 11 10 flows (6 complete, 4 failing by design), Phase 10
14 flows (10 / 4), Phase 9 9 flows (5 / 4) — the in-memory path is untouched by this phase.

**Restacked onto Phase 10 (2026-08-14).** Phase 11 was written against a Phase 10 that then moved 52
commits, so it was rebased. Two files conflicted:
- **`async_executor.go`** — seven hunks, all the same collision: Phase 10 rewrote the content-type
  logic in exactly the regions where Phase 11 threaded an `adapter` parameter through. Resolved
  uniformly by keeping Phase 10's logic with Phase 11's adapter; the merged signatures now carry both
  (`executeSend(step, adapter, info, channel, state, stepID, parentSpanID)`, same for `executeReceive`).
- **`asyncapi_plan.md`** — Phase 11's plan commit described Phase 10 in its pre-fix state; Phase 10's
  current text won, keeping Phase 11's link paths (three links here are missing their `../../` prefix
  on the Phase-10 branch and are correct here).

The one judgment call: Phase 11's receive fell back to its own `channelMessageContentType(info)` when
the transport carried no content type. Phase 10 had independently built a fuller chain for the same
problem — `AsyncInfo.DeclaredContentTypes()`, which follows `$ref`s, honours `defaultContentType`, and
warns on ambiguity — so **`channelMessageContentType` was dropped from the call path in favour of it**.
Example 06 is the proof, since MQTT carries no content-type field: it logs `decoded as text/plain` and
returns a bare string rather than failing a JSON parse. `channelMessageContentType` and its unit test
were removed once nothing called them.

**Pre-subscription — the lazy-subscription window, now closed.** `ensureSubscribed` (MQTT) /
`ensureConn` (WS) used to be reached only from `Send` and `Receive`, i.e. by the first step that
touched a channel. In `send→A, receive←A, receive←B`, channel B was not subscribed until the third step
ran, and anything a peer published to B before that moment was lost permanently — a broker does not
replay to a late subscriber (MQTT does that only for `retained` messages, and we publish with
`retained: false`). The `messageBuffer` never covered this: it queues what a subscription delivered, so
it only ever spanned "arrived after subscribing, before the receive step ran".

`ArazzoRunner.ExecuteWorkflow` now calls `StepExecutor.PrewarmAsyncChannels(steps)` before the step
loop, shrinking the window to the workflow's own start — as early as this layer can reach.

- **Only channels a step RECEIVES on are warmed.** Subscribing fills a buffer and only a receive
  drains it, so a send-only channel would accumulate every message published there for the whole run
  with nothing consuming them — unbounded growth on a busy topic, in exchange for nothing, since
  pre-subscription exists to catch messages arriving before a receive step. Sends are unaffected: a
  send still subscribes immediately before publishing (Phase 11's subscribe-before-publish), and a
  channel used in both directions has a receive step and is warmed anyway.
- **All three targeting forms resolve**, via `resolveAsyncTarget` — a channel reached by `operationId`
  or `operationPath` is not written on the step, and those are the spec-preferred forms. Direction
  comes from `asyncDirection`, a quiet twin of `resolveAsyncAction`: prewarm inspects every step before
  any runs, so it must not pre-empt or duplicate the warnings a step emits when it executes.
- **One subscription per channel**, however many steps name it.
- **`Adapter.Subscribe(channel)` joins the interface.** MQTT subscribes to the topic; WebSocket
  **dials** and starts its reader (a WS connection *is* the subscription — the server can push the
  moment it is open, so connecting early is exactly what stops an early frame being missed, at the cost
  of a greeting frame arriving at workflow start); the in-memory adapter is a no-op, its queues having
  existed all along.
- **A failure is a WARNING, never fatal**, naming the channel, adapter and step. It runs before any
  span exists, so it is a plain log line and never becomes step telemetry.

  **Failure ownership is the rule to remember here.** Pre-subscription is a safety layer, not a
  gatekeeper: it must never sink a workflow that would otherwise have run, because a channel can sit
  behind a branch the run never takes. So a connection problem produces exactly two things — a warning
  at warm-up saying the channel could not be listened to early, and, later, a real failure on **the
  step that actually needs it**, which retries the connection itself and reports its own precise error.
  The warm-up never decides a workflow's fate; the step does. Today that step failure fails the whole
  workflow, because execution is sequential; under **Phase 14** the same failure would be recorded on
  the step while the workflow carried on, and would only become a workflow failure where a later step
  `dependsOn` it (Phase 14 decision 10). The ownership does not change — only what a failed step costs.
- **A successful warm-up is visible**, so it can be tested rather than merely assumed:
  `Listening on 2 channel(s) before the first step: "orders/new", "orders/replies"`, emitted before any
  step output.

**Tests:** `prewarm_test.go` drives the fake MQTT broker (which, like a real one, drops messages with
no subscriber) and asserts BOTH halves — a message published before the receive step is lost without
pre-subscription and captured with it — plus send-only exclusion, every targeting form, per-channel
de-duplication, and that a refusing adapter is survived rather than fatal. Four of the five fail when
the feature is disabled, so they are not vacuous.
**Examples:** [examples/development_testing/async_test/phase11/phase11_prewarm/](../../examples/development_testing/async_test/phase11/phase11_prewarm) — 01
channels listed before step 1 (one not touched until the last step), 02 a send-only channel skipped
even though step 1 publishes to it, 03 all three targeting forms collapsing to one subscription, 04 an
unreachable broker warning first and the step failing second. All in-memory, so all offline — and note
what they cannot show: in-memory pre-subscription is a no-op, so the message-capture benefit itself is
only demonstrable against a broker that discards messages for absent subscribers, which is what the
unit test does.

**In-memory is now stated in the editor, not just implied by the run log.** A source with no `servers`
runs on the in-memory adapter — and the runtime already says so per step ("via in-memory adapter"), but
only once you run it. The editor said nothing, which matters because of HOW that mode fails: an
in-memory send/receive pair **always succeeds**, since the workflow receives the message it just sent.
A document that simply forgot `servers` therefore produces a completely green run that never contacted
a broker — a passing workflow that proves nothing.

`OpenAPIFile.DeclaresServers` records whether an indexed AsyncAPI document has a non-empty `servers`
section; `Server.resolveSourceDeclaresServers` (through `ensureSourcesIndexed`, as every source-backed
resolver must) feeds `Validator.validateSourceAdapters`, which reports an **information** diagnostic on
the source description. Information, not a warning: running in-memory is a supported, deliberate mode —
it is what every Phase 9/10 example uses — so it is a default worth stating, not a mistake. It is
emitted **once per source, not per step**, so a document full of async steps does not fill with markers
repeating one fact, and OpenAPI sources are excluded (they have no `servers` concept).

To land the marker on the entry rather than the top of the file, `SourceDescription` gained a
`LineNumber`, extracted the same way workflows and steps already are — matched only inside the
top-level `sourceDescriptions:` block, since `name:` also appears on parameters. Note the other
sourceDescription diagnostics still use `Line: 0` and land at the top of the file; they could reuse
this now.

**Correlation ID locations — Phase 11's own deferred item, now closed.** AsyncAPI 3.0 lets a Message
Object declare where its correlation id lives (`correlationId: {location: "$message.header#/correlationId"}`),
and that declaration is the contract between publisher and subscriber. Until now nothing read it: the
receive searched the entire message, which matches a message that merely CARRIES the same value
somewhere unrelated — the workflow then proceeds on the wrong message and reports success.

**The Arazzo spec requires this, and we were only inferring it.** Arazzo v1.1.0's Step Object describes
`correlationId` as: *"A correlationId in AsyncAPI links a request with its response (or more broadly, to
trace a single logical transaction across multiple asynchronous messages). Only applicable to `asyncapi`
steps with action `receive` and **has to be in-sync with correlationId defined in the AsyncAPI
document**."* That settles two things this section previously argued from first principles: the field is
**receive-only** (so placing the id on a send is the author's job, and inventing a send-side
`correlationId` would contradict the spec), and being "in-sync with the AsyncAPI document" is a stated
requirement rather than a nicety - which is exactly what honouring `correlationId.location` delivers.

**And Arazzo cannot name a message, which is why every declared location is checked.** The Step Object's
only targeting fields are `operationId` ("an existing, resolvable operation"), `operationPath` ("a JSON
Pointer to reference an operation"), `channelPath` ("a JSON Pointer to reference **an event channel**")
and `workflowId`; the Request Body Object offers only `contentType` and `payload`. Nothing addresses a
key under `channels.<x>.messages`. So when a channel carries several message kinds, a step has no way to
say which one it means - the runtime must accept a match at ANY declared location, and on the send side
`requestBody.contentType` is the only lever available (and no lever at all when the kinds share a
format, as in example 04).

- **The declaration is authoritative, with no fall-through.** `AsyncInfo.DeclaredCorrelationLocations()`
  reads every location the channel's messages declare, dereferencing **both** the message and the
  Correlation ID Object (each is commonly a `$ref` into `components.messages` / `components.correlationIds`
  — **local refs only**, so a definition in another file or at a URL stays invisible and falls back to
  the scan; see Phase 10's known gaps).
  When any location is declared the id is read from exactly those places and a message not carrying it
  there simply does not match. Falling back to the scan on a miss would reintroduce the precise failure
  the declaration exists to prevent, so it does not happen.
- **All declared locations are checked**, not the sorted-first one (deliberately unlike Phase 10's
  contentType single-pick): a channel carrying several message kinds has each kind knowing where its
  own id lives, an arriving message is one of those kinds, and checking N locations is cheap. Picking
  one would fail to match the channel's other kinds outright.
- **Locations are compared verbatim** — a JSON Pointer expression has no equivalent spellings the way a
  media type does, so `containsExact` replaces `containsMediaType` here.
- **`Adapter.Receive` now takes a `Correlation`** (`{ID, Locations, Decode}`) instead of a bare id
  string — the matcher needs to know *where* to look, and adapters are cached and shared, so it cannot
  be adapter state. `Decode` is supplied by the executor from the format the document declares for the
  channel, and exists only so a `$message.payload#/…` location is readable on a **bytes-only** message
  (every real-broker message); without a decoder such a location is a MISS, never a scan of the raw
  bytes. Only `$message.header#/…` and `$message.payload#/…` are recognised — anything else is a clean
  miss rather than a match against some other part of the message.
- **Placing the id on send stays the AUTHOR's job**, by design: Arazzo scopes `correlationId` to
  `receive` steps, so a send has no such field and the runtime has no value it could inject; inventing
  one would contradict the spec. A publisher places it with a header parameter or a payload field. The
  cost is that an id put somewhere the document does not name produces a receive timeout, which reads
  like a dead channel.
- **Both layers say when precision is unavailable.** The runtime warns once per receive that had to
  fall back; the editor reports the same as an **information** diagnostic on that step, naming the
  source description to edit (`resolveStepCorrelationLocation` → `WithStepCorrelationLocationResolver`
  → `StepResolvers.CorrelationLocation`, resolving through `ensureSourcesIndexed` — the Phase-10
  indexing race applies here identically). It fires only on a receive that actually declares a
  `correlationId`: without one the receive is unfiltered and there is nothing to locate (that case has
  its own warning), and a send matches nothing.

**The fallback's two distinct failure modes** (worth keeping straight, and now pinned by tests): with a
DECODED payload the scan compares scalars for **equality**, so an unrelated field holding the same
value matches; with a BYTES-ONLY message it is a **substring** search, so `42` matches a body reading
`"see ticket 42"` — a strictly wider net, and the one every real broker takes.

**Tests:** `correlation_location_test.go` — every declaration shape (inline, `$ref`'d message, `$ref`'d
Correlation ID Object, several per channel, absent), location parsing incl. malformed forms, the decoy
that a declared location rejects, both fallback false positives, a declared location NOT falling back,
and a payload location decoding raw bytes (plus missing-decoder). LSP: `server/correlation_test.go`
drives the real server resolvers end-to-end across every targeting form and both `$ref` shapes, and the
diagnostic was verified to FAIL when the check is disabled rather than passing vacuously.
**Examples:** [examples/development_testing/async_test/phase11/phase11_correlation/](../../examples/development_testing/async_test/phase11/phase11_correlation) —
01 declared location (`matched = "42"`, the real order), **02 the byte-for-byte same workflow on a
channel declaring nothing, which returns `"99"` — the decoy**, and 03 a location two `$ref`s away
pointing into the payload. All in-memory: no broker, no network.

**Deferred (TODO in adapter_select.go):** Kafka adapter + real Avro/Protobuf codecs with
schema-registry config (they belong together, see above); MQTT credentials and custom TLS
configuration.

> **✅ FIXED (2026-09-17, branch `bug_fixes_1`)** — the adapter now re-subscribes after paho reconnects;
> see the bug's entry under "Known Issues" at the end. The analysis below is kept as the record of why.

**⚠️ HIGH PRIORITY GAP — fix before this is used against a broker that matters.** Everything else in
this phase fails loudly. This one does not: it produces a correct-looking run that quietly stops
receiving. It is listed first deliberately, ahead of the minor limits below.

- **A dropped-and-restored MQTT connection silently stops delivering.** VERIFIED on both halves, not
  inferred. paho reconnects on its own (`AutoReconnect` defaults true), but with `CleanSession: true` —
  which `newPahoClient` sets — its reconnect path runs `c.persist.Reset()` instead of `c.resume(...)`
  (`client.go:290-294`), and `ResumeSubs` defaults false, so **no subscription is restored**. Meanwhile
  `ensureSubscribed` sees `IsConnected()` true, skips the connect branch, finds `a.subscribed[channel]`
  still true and returns without re-subscribing. A probe against the fake client confirms it:
  `connectCalls` goes 1→2 while `subscribeCalls` stays at 1.
  The result is the worst shape a bug can take — the adapter believes it is subscribed, the broker has
  no subscription, and the channel simply goes quiet. No error, no warning; a receive just times out as
  though the channel were dead, and pre-subscription cannot help because it already ran. The window is
  narrow (a connection has to drop mid-run) but it is silent and would be very hard to diagnose in the
  field. Only the FAILED-connect path is handled today, by dropping the client and clearing
  `subscribed` — the succeeded-after-a-drop path is not. Candidate fixes: clear `subscribed` from a
  `SetOnConnectHandler` (it fires on reconnects too), or track a connection generation and re-subscribe
  when it changes, or switch to `CleanSession(false)` + `ResumeSubs(true)` and let the broker keep the
  session — the last changes session semantics and deserves its own decision.
  **WebSocket does NOT have this gap:** `readLoop` calls `dropConn` when the connection errors, so the
  connection is forgotten entirely and the next use redials AND starts a fresh reader — there is no
  stale "already subscribed" flag to go wrong.

  **How likely is it?** Not an everyday case — it needs a connection to actually drop mid-run. A short
  CLI run against a healthy broker will never see it. It becomes plausible with long workflows, long
  receive timeouts, flaky networks, a broker restart mid-run, or public brokers (HiveMQ drops idle
  connections and rate-limits). **Phase 14 widens the window considerably**: once receives run as
  goroutines they stay in flight for their whole timeout while the workflow does other things, so the
  listening period — the exposure — gets much longer. Worth fixing before then rather than after.

**Known gaps / limits (minor, not blocking):**
- **Adapters are never closed.** There is no shutdown path — no `Close`, no `Disconnect`, no
  `Unsubscribe`. MQTT connections and WebSocket connections live until the process exits (a WS
  connection is dropped only when it errors). Fine for a CLI run, a leak for a long-lived server.
- **`StepExecutor.asyncAdapters` is written without a lock**, same class of problem as
  `serializerRegistry()` — harmless while steps run sequentially, a data race once Phase 14 runs them
  in goroutines. Both should be fixed together.
- **`secure-mqtt` works but is not advertised**: `adapterFor` accepts it, yet both error messages list
  only "ws, wss, mqtt, mqtts", so a user who mistypes it is told the correct spelling is unsupported.
- **The buffer polls rather than signals** (10ms), so every receive has a latency floor and burns a
  little CPU while waiting. A condition variable would fix both.
- **MQTT send is self-echoing by design.** Because `Send` subscribes first, the sender's own message
  comes back to it — which is what makes single-workflow round trips work, but means a receive step
  cannot distinguish "my own message" from "a peer's" except via `correlationId`.
- Subscription is no longer lazy — every channel a step receives on is subscribed to before step 1
  (see the block below). A **send-only** channel is still subscribed to only by the send itself, and
  the window between a run starting and its own first step remains, being outside this layer.
- Correlation now honours the AsyncAPI **Correlation ID Object** where one is declared (see the block
  below); where one is not, the whole-message scan and its false positives remain.
- **No QoS, retain, consumer-group or keepalive configuration** — all fixed constants. No WebSocket
  ping/pong keepalive or reconnect backoff either.
- **The networked examples depend on public infrastructure** (broker.hivemq.com, echo.websocket.org)
  and on the topics being quiet enough that correlation filtering succeeds. The unit tests do not.
- Phase 10's own gap list still applies to the async path (REST steps encoding through a separate
  looser encoder; empty `text/plain` decoding back to nil rather than `""`).

<details><summary>Original design — kept for reference</summary>

Goal: one production-grade adapter after the generic runtime is proven. Candidates: WebSocket
(easiest demo), Kafka (enterprise streaming), MQTT (IoT). Responsibilities per adapter: map
AsyncAPI channel → topic/exchange, publish & consume, match `correlationId` from headers/payload,
use the serializer registry, support auth/TLS (and consumer groups / QoS / routing keys as
applicable).

Tests: integration tests behind opt-in env vars; unit tests with mocked broker clients;
end-to-end sample for the chosen broker.

</details>

### Phase 12: CLI And MCP Surfacing — ✅ DONE (examples + docs moved to the end-of-project batch)

Goal: make what Phases 8–11 built **visible**. Everything the async work added was reachable only by
reading the run log — the CLI's own workflow description and the MCP responses still described a
REST-only tool.

**What shipped:** a workflow description that reports the v1.1.0 and async facts (step 1), and a
failure vocabulary carried beside every error message (step 2). Every new field is additive, and no
step runs differently than before.

**One behaviour DID change**, found by review while classifying failures: a **nested workflow that
failed was silently swallowed**. A step calling another workflow records no status of its own, so
the parent reported `workflow_complete` with no error at all — the failure vanished from `/run`, from
MCP and from the graph. It now fails the calling step and the parent, carrying the child's own class.
A workflow that used to report success will correctly report failure.

Three things followed from that one fix, and are worth knowing before touching span timing again:

- The calling step's span was being closed **before** the nested workflow ran, so it always said
  "error" with no reason — and showed a *successful* nested call as a failed step. It is now closed
  afterwards, with the real outcome.
- The webview held **two workarounds** for that early span (deferring the step's end event, and
  hiding the step's span from its Logs tab). Fixing the producer broke the first one — the deferral
  waited for an event that now arrives earlier, leaving the node stuck on "running". Both are gone.
- A failed workflow's span said only `"step failed"`. It now names the step and the reason, which is
  what the calling step's log entry shows.

**The two remaining steps moved out.** The project-wide example sweep and the user-facing
documentation page are now in the end-of-project batch, after Phase 14 — see
[Steps 3–4](#steps-34--examples-and-documentation--moved-to-the-end-of-project-batch) below for why.

**The three facts that shaped the work**, worth keeping in mind for Phases 13–14: (a) an async step
can be targeted three ways (`channelPath`, `operationId`, `operationPath`) so nothing may assume
`channelPath` is present, (b) direction comes from the *operation* when there is one and only
otherwise from the step's `action`, and (c) which adapter a step runs on is decided by the AsyncAPI
document's `servers`, not by anything in the Arazzo file.

---

#### Step 1 — CLI workflow details — ✅ DONE

**Shipped.** `GetWorkflowDetails` now reports the document level (`arazzoVersion`, `self`,
`sourceDescriptions`), the v1.1.0 step fields as written (`channelPath`, `action`, `correlationId`,
`timeout`, `dependsOn`), and the derived facts (`stepType`, `channel`, `action`, `adapter` /
`adapterError`, `contentTypes`, `correlationIdLocations`). Additive: a REST step gains only
`stepType` and keeps every key it had, asserted key-by-key in
[details_test.go](../../arazzo-designer-cli/internal/runner/details_test.go).

To keep the description and the run from ever disagreeing, `executor` gained two exported entry
points used by both: `TransportForProtocol` / `TransportForSource` (the ONE protocol table, which
`adapterFor` now switches on) and `ResolveAsyncTarget` (the resolver, split out of the StepExecutor
method). Examples and a walkthrough live in
[examples/development_testing/async_test/phase12/step1_workflowInfo/](../../examples/development_testing/async_test/phase12/step1_workflowInfo/README.md).

> **Only the MCP `get_workflow_details` tool calls this** — there is no CLI subcommand for it, and
> the visualizer never touches it (the graph parses the Arazzo file itself, via `arazzo/getModel`).

---

**File:** [runner.go](../../arazzo-designer-cli/internal/runner/runner.go), `GetWorkflowDetails`.

It builds a map with `workflowId`, `summary`, `description`, `parameters`, `steps` (only `stepId`,
`operationId`, `operationPath`, `workflowId`, `description`) and `dependsOn`. Everything v1.1.0 added
is missing.

1. **Document level** — add `arazzoVersion` (the doc's `arazzo`), `self` (`$self`), and
   `sourceDescriptions` as `[{name, url, type}]`. The runner already holds these; `$self` and the
   source objects are on `ExecutionState` (`Self`, `SourceDescriptionObjects`) and the raw doc is on
   the runner.
2. **Step level** — add `channelPath`, `action`, `correlationId`, `timeout` and per-step `dependsOn`.
   Straight passthrough from the step map; omit empty keys so REST steps are unchanged.
3. **Derived `stepType`** — `asyncapi` / `openapi` / `workflow`. Do NOT re-derive it by hand: resolve
   through `executor.NewAsyncFinder(sourceDescriptions)` and the same three targeting forms
   `resolveAsyncTarget` uses, so the CLI cannot disagree with what will actually execute. A step whose
   `operationId` resolves to an AsyncAPI operation is async even with no `channelPath`.
4. **Derived `adapter`** — for each async step report the transport that would carry it
   (`in-memory` / `mqtt` / `websocket`) or the reason it cannot run (`kafka not yet supported`,
   `unsupported protocol "amqp"`). Reuse `firstServer`/`adapterFor`'s mapping rather than
   reimplementing the protocol switch; if that means exporting a small helper from `executor`, export
   one — a second copy of the protocol table WILL drift.
5. **Resolved `contentType` and `correlationIdLocation`** (optional but cheap): `AsyncInfo` already
   exposes `DeclaredContentTypes()` and `DeclaredCorrelationLocations()`. Surfacing them here is what
   lets a user see the JSON fallback and the whole-message scan before running anything.

**Additive only.** Existing keys keep their names and types; new keys are omitted when empty.

#### Step 2 — MCP responses — ✅ DONE

**File:** [server.go](../../arazzo-designer-cli/internal/mcpserver/server.go).

- `detailsTool` — **verified, no code needed.** Its handler is exactly
  `MarshalIndent(GetWorkflowDetails(id))`, so it inherited Step 1 in full. Confirmed end-to-end
  through a live MCP server and through Copilot against examples 02, 05 and 06.
- `listTool` — **DROPPED, deliberately.** See below.
- **Failure classes — shipped.** [internal/failure](../../arazzo-designer-cli/internal/failure/failure.go)
  is the one place the vocabulary lives. **Every runtime failure path carries one** — the plan's
  original five plus five more the enumeration turned up:

  | class | situation |
  |---|---|
  | `adapter_unsupported` | the declared protocol has no adapter |
  | `connect_failed` | the remote endpoint could not be reached — broker **or** HTTP |
  | `receive_timeout` | nothing arrived before the timeout |
  | `correlation_unresolved` | the `correlationId` expression produced no value |
  | `serialize_failed` | the message could not be encoded or decoded |
  | `target_unresolved` | points at something that does not exist (channel, operation, workflow) |
  | `document_invalid` | the document itself is malformed |
  | `criteria_unmet` | it all worked and `successCriteria` did not hold |
  | `dependency_unmet` | the step never ran; a `dependsOn` prerequisite had not completed |
  | `unsupported_feature` | valid per spec, not implemented (cross-document `dependsOn`) |

  Three distinctions are deliberate and worth preserving. `target_unresolved` vs `document_invalid`
  differ by WHERE the fix is — the referenced spec, or this file. `document_invalid` vs
  `unsupported_feature` differ by whether the document is wrong at all: calling a correct file
  invalid sends a user, or an assistant, chasing a problem that is not there. And `criteria_unmet`
  separates a product regression from infrastructure, which is the single most useful split for a CI
  report.

  The class is attached **where the failure is created**, never derived later from the message text —
  otherwise rewording a message would silently change a class, which is the exact fragility the field
  exists to remove. `adapter_select.go`, `adapter_ws.go`, `adapter_mqtt.go` (the connect only, since
  `waitToken` also serves publish/subscribe) and `serializer.go` tag their own errors;
  `async_executor.go` takes the producer's class via `failure.ClassOf(err)` rather than restating it,
  and reads the receive timeout from the existing `ErrReceiveTimeout` **sentinel**, not from wording.

  It rides on `StepResult.ErrorClass` → `WorkflowExecutionResult.ErrorClass` → `RunResponse.error_class`.
  `createFailureResult` takes the class as a **variadic** parameter — which means the compiler cannot
  require it, so a test does (below). A workflow that runs to completion with a failed step carries
  the first failure's class up, and a failed dependency carries its own class rather than a wrapper
  saying only "a dependency failed".

  Reported on all three paths a caller can see a failure through: `POST /run`, `GET /lastResult`
  (inherits it from the cached response), and the per-workflow MCP tool — which prefixes it as
  `Workflow failed [adapter_unsupported]: …`, because MCP reports a tool failure as a *message*, not
  a structured body.

  **HTTP status codes are untouched.** A failed workflow is still `200 OK`: the request succeeded,
  the workflow did not. Reusing HTTP codes for domain failures was considered and rejected — they are
  already spoken for on the transport axis, `receive_timeout` has no HTTP equivalent at all (504 means
  an upstream did not answer a request; nothing sent one), and the MCP path has no HTTP status to use.
  gRPC, JSON-RPC and every major API vendor keep the two axes separate for the same reason.
- **Completeness is enforced by reading the source, not by running it.**
  [coverage_test.go](../../arazzo-designer-cli/internal/failure/coverage_test.go) walks the AST of
  `internal/runner` and `internal/runner/executor` and fails — with file and line — on any
  `createFailureResult` call, or `StepResult`/`WorkflowExecutionResult` literal, that reports an error
  with no class beside it. A behaviour test can only cover the paths someone thought to provoke; this
  catches a new one on the day it is written. **It found three gaps the moment it was added**, one of
  them a whole category (`dependsOn` gate failures).
- Every class is also provoked from a **real** failure in
  [failure_class_test.go](../../arazzo-designer-cli/internal/runner/executor/failure_class_test.go)
  and [runner_phase7_test.go](../../arazzo-designer-cli/internal/runner/runner_phase7_test.go): a
  kafka source, an unregisterable content type, a real timeout, an unresolvable `$inputs` expression,
  a dial to port 1, a missing channel, a directionless step, a failing assertion, an ungated
  prerequisite, a cross-document `dependsOn`.
- `server_run_test.go` — extended. The old shape is pinned on the **wire**, not just the struct: a
  400 response is marshalled and checked key-by-key for the absence of `error_class` and the presence
  of everything that was there before.
- One example per class in
  [step2_errorLabels/](../../examples/development_testing/async_test/phase12/step2_errorLabels/README.md), plus a
  succeeding workflow as the regression check — eleven in all, none needing the internet.

> **Why `listTool` was dropped.** The stated benefit — telling REST-only from event-driven "without a
> second call" — does not survive contact with the data. A workflow is not one source type:
> `orderThenWait` in the step 1 examples has an OpenAPI step, an AsyncAPI step *and* a nested-workflow
> step, so any aggregate is lossy and says only "there is some async in here somewhere". And the
> second call is not saved: anything that picks a workflow from the list then calls
> `get_workflow_details` anyway, because it needs the inputs and steps. Revisit only if a real client
> needs to scan a many-workflow document without per-workflow calls.

#### Steps 3–4 — Examples and documentation → **MOVED to the end-of-project batch**

The phase's remaining two steps were the cross-cutting example sweep and the documentation page.
Both are now in the [end-of-project cleanup batch](#known-issues--bugs-separate-from-the-v110-phases--fix-independently),
because both are best written **once, at the end, against the finished system** rather than
mid-flight:

- Every later phase changes what the examples must show and what the documentation must say. Writing
  them now guarantees rewriting them after Phases 13–14.
- The example headers quote runtime messages **verbatim**, so any message change staleifies them.
  The fewer times that set is written, the fewer times it goes stale.

Each phase still ships its own examples with it — Phase 12's own are in
[step1_workflowInfo/](../../examples/development_testing/async_test/phase12/step1_workflowInfo/README.md) and
[step2_errorLabels/](../../examples/development_testing/async_test/phase12/step2_errorLabels/README.md). What moved is
the **project-wide** sweep and the single user-facing page.

#### Tests / acceptance — all met

- ✅ Existing OpenAPI-only workflows list, describe and run **byte-identically** — the phase's main
  risk, since it touched shared code paths. Pinned key-by-key in `details_test.go` (a REST step gains
  only `stepType`) and on the wire in `server_run_test.go` (a 400 response grows no `error_class`).
- ✅ `GetWorkflowDetails` reports the right `stepType` and adapter for all three targeting forms,
  including an `operationId` that resolves to an AsyncAPI operation with no `channelPath` — the case
  no text-only reader can get right.
- ✅ A kafka/unknown-protocol step reports its reason in details **without running**, character-for-
  character identical to the error the run produces.
- ✅ MCP output for an old workflow is unchanged; new fields appear only where they have a value.
- ✅ Examples parse and run to their documented outcome — verified end-to-end through `handleRun`
  for all eleven of the step-2 set, and through a live MCP server and Copilot for step 1.

### Phase 13: Visualizer UI Enhancements — ✅ DONE (2026-09-17)

Goal: the graph-appearance changes deliberately pulled OUT of Phase 8 — make an async workflow look
like one on the canvas, not only in the properties panel.

**Design agreed with the team (2026-09-11)** — replaces the earlier open questions (send/receive
styling, source badges, `dependsOn` edges, a separate blocked colour):
1. **One icon per step kind** — the OpenAPI, AsyncAPI or Arazzo logo on the node.
2. **Red dashed for a step that never ran** because a `dependsOn` prerequisite did not succeed; red
   solid stays for a step that ran and failed. Red still means "did not succeed" — the dash only says
   which red step is the cause. The reason is in the logs.
3. **`dependsOn` shown on hover, not as lines** — hovering a step highlights the steps it depends on in
   the secondary colour. Retry/goto already draw lines on hover, so more lines would be ambiguous and
   clutter the graph.

**What already exists (reused, not rebuilt):**
- **`traceState`** — [BaseNodeWidget.tsx](arazzo-designer-visualizer/src/components/nodes/BaseNode/BaseNodeWidget.tsx)
  renders `'running' | 'passed' | 'failed'` (running = `ThemeColors.PRIMARY`). Step 2 adds only a
  dashed variant of `'failed'`.
- **`flash`** — the border highlight a retry/goto target gets on click. Step 3 reuses it.
- **The properties panel** already shows Step Type, the AsyncAPI section and Depends On (Phase 8).
- **A step's resolved type** — `arazzo/getModel` now annotates every step with `stepType`
  (`openapi` / `asyncapi` / `arazzo` / `workflow`), resolved through the same operation index
  Definition and Hover use ([definition.go](arazzo-designer-lsp/server/definition.go),
  `resolveStepTargetType`), and the properties panel consumes it. **Done during Phase 12** because it
  was a correctness bug, not a styling one: the panel derived the type from the Arazzo text alone,
  which cannot decide a bare `operationId` — it names no source description, so with two or more
  declared sources the panel fell through to `'OpenAPI'` and mislabelled every bare `operationId`
  belonging to an AsyncAPI document. The old derivation remains as the fallback for what the server
  cannot resolve (a remote source, an unindexed file, an operation nothing owns), and an unresolved
  step is left unannotated rather than guessed at.
  > Demonstrated by [`phase12/step1_workflowInfo/05-mixed-steps.arazzo.yaml`](../../examples/development_testing/async_test/phase12/step1_workflowInfo/05-mixed-steps.arazzo.yaml):
  > its `placeOrder` and `alsoEmit` steps are written identically — a bare `operationId`, no source
  > named — and resolve to `openapi` and `asyncapi` respectively, which is exactly the shape the old
  > panel got wrong (2+ sources, so it fell back to `OpenAPI` for both). Open it and read *Step Type*
  > on each. Also covered in Go by
  > [steptype_test.go](arazzo-designer-lsp/server/steptype_test.go).

---

#### Step 1 — Step icons by kind — ✅ DONE

Each step shows the logo for what it targets: OpenAPI, AsyncAPI or Arazzo. The Arazzo logo covers both
a workflow in another Arazzo document and a nested workflow in this one.

- **The kind comes from the panel's existing derivation, not a second copy.** The Step Type logic moved
  out of [NodePropertiesPanel.tsx](arazzo-designer-visualizer/src/views/WorkflowView/NodePropertiesPanel.tsx)
  unchanged into [utils/stepKind.ts](arazzo-designer-visualizer/src/utils/stepKind.ts) (`getStepKind`),
  which the panel and the node factory both call, so a node's icon and the panel's *Step Type* cannot
  disagree. It still prefers the LSP's resolved `stepType`. Checked against the old in-panel code on 20
  inputs (every LSP value, every fallback branch, no sources, one untyped source): identical results.
- [NodeFactoryVisitorVertical_v2.ts](arazzo-designer-visualizer/src/visitors/NodeFactoryVisitorVertical_v2.ts)
  sets `iconSrc` from `STEP_KIND_ICONS`. The old default — `iconClass = 'fw fw-bi-arrow-outward'`, a glyph
  in WSO2's icon font `@wso2/font-wso2-vscode` — is **left in place** and still used for a step whose kind
  is unknown. Reverting to the arrow everywhere means deleting only the `iconSrc` lines.
- **One colour, following the theme, like the arrow.** `BaseNodeWidget` draws the logo as a CSS mask filled
  with `currentColor` (`NodeStyles.MaskIcon`), so the logos' own colours are ignored. A mask keeps only the
  shape, so a logo must have a transparent background with its details cut out.
- **Assets** in `arazzo-designer-visualizer/src/resources/icons/`: `openapi.svg`, `asyncapi.svg`, and
  `arazzo.svg` (a copy of the extension's own [light-icon.svg](arazzo-designer-extension/assets/light-icon.svg)).

#### Step 2 — Blocked steps render red dashed — ✅ DONE

**What was wrong.** A step refused by its `dependsOn` gate sent no span at all: the gate in
[runner.go](../../arazzo-designer-cli/internal/runner/runner.go) returns before `ExecuteStep`, which is
where every step span is opened. The webview sets a node's state from span events, so the node was
left untouched — not red, nothing — and its Logs tab was empty.

**Fix, in three small pieces:**
- **The blocked step reports itself.** `ReportBlockedStep` ([step_executor.go](../../arazzo-designer-cli/internal/runner/executor/step_executor.go))
  opens and closes the step's span at once, carrying the gate's error. Opening a span was pulled out of
  `ExecuteStep` into `emitStepStart` so both share it, beside the existing `emitStepEnd`.
- **Every failed step's span carries its class** as `error.type` — OpenTelemetry's attribute for the
  class of error an operation ended with. The span had the message but not the class, and the webview
  must not match on error text. This exposes all ten Phase 12 labels to the webview, not just this one.
- **The webview** sets `blocked` on the node's trace status when `error.type` is `dependency_unmet`
  ([WorkflowView.tsx](arazzo-designer-visualizer/src/views/WorkflowView/WorkflowView.tsx); the field
  is on `StepTraceStatus` in [state-machine-types.ts](arazzo-designer-core/src/state-machine-types.ts)),
  and `BaseNodeWidget` draws a blocked node's border dashed. `state` stays `'failed'`, so the fail
  icon, the edge highlight and *view logs* behave exactly as for any other failure.

**Test:** `TestBlockedStepIsReportedWithItsClass` ([runner_phase7_test.go](../../arazzo-designer-cli/internal/runner/runner_phase7_test.go))
— a failing step hands on to one that depends on it. The blocked step's span must exist, say
`dependsOn` and carry `dependency_unmet`; the failing step's must carry its own class. Verified
non-vacuous: removing `ReportBlockedStep` fails it (*no end span for step "gated"*), and removing the
attribute fails it on both classes.

#### Step 3 — `dependsOn` highlighted on hover — ✅ DONE

Hovering a step flashes the border of each step it depends on in `ThemeColors.SECONDARY` (VS Code's
`contrastActiveBorder`, falling back to the lightbulb colour). It reuses `flash`, so it is one handler
in [WorkflowView.tsx](arazzo-designer-visualizer/src/views/WorkflowView/WorkflowView.tsx)
(`flashDependencies`, wired to `onNodeMouseEnter`/`onNodeMouseLeave`) and no new node state. Only a
bare `stepId` names a step in this graph; a `$workflows.<id>.steps.<id>` reference points into another
workflow and matches no node.

**One deliberate side effect.** With `MODERN = false` (the current setting) the border-colour code
returned before it reached `flash`, so a flash was only a faint glow with no colour, and could never
show on a node that already had a run colour. `flash` now wins the border colour while it lasts. That
is what makes the highlight visible after a run — and it makes the existing retry/goto target flash
visible for the first time.

#### Not in this phase

- **`send` vs `receive` styling** — dropped. The graph shows what a step *is*, not its verb; REST steps
  do not distinguish GET from POST either. It may return in Phase 14, where receive steps run in the
  background — as part of that design, not as styling.
- **Source-type badges / consuming `arazzo/getSourceInfo`** — superseded by per-step icons, which key
  off `stepType`. `getSourceInfo` stays unconsumed, and the `TypeMismatch()` it reports is still not
  surfaced anywhere (already noted under Phase 8).
- **`dependsOn` edges** — replaced by the hover highlight.
- **Workflow-level `dependsOn`** — not drawn. Scenario 3 uses one (`echoRoundTrip` depends on `warmUp`,
  so `warmUp` runs first); nothing on the graph shows it.

#### Tests / acceptance

- ✅ A `dependsOn`-blocked step renders red dashed; a step that ran and failed renders red solid.
- ✅ Hovering a step with `dependsOn` highlights its prerequisites; hovering one without it changes
  nothing.
- ✅ A graph with no `dependsOn` and no failures renders as before.
- ✅ Each step shows the logo for its kind, in the theme's text colour, matching the panel's *Step Type*; a
  step whose kind is unknown keeps the arrow.
- ✅ Both Go modules build, vet and test clean; the visualizer type-checks and bundles.
- ✅ All four visual checks above were done by hand in the Extension Development Host (2026-09-17).
- **Examples:** [`examples/development_testing/async_test/phase13/`](../../examples/development_testing/async_test/phase13/README.md) — three
  hover scenarios (one dependency; several and chained; async with a cross-workflow reference) and three
  red-dash scenarios (prerequisite failed; prerequisite skipped by `goto`; async prerequisite timed out),
  all against real endpoints (Toolshop, WebSocket echo). Each was run end-to-end and produced the step
  outcomes its header documents; none raises an editor error or warning. The README also covers the
  icons, pointing at [`phase12/step1_workflowInfo/05-mixed-steps.arazzo.yaml`](../../examples/development_testing/async_test/phase12/step1_workflowInfo/05-mixed-steps.arazzo.yaml)
  for all three logos on one graph.

### Phase 14 (FINAL): Non-Blocking Async Steps — ❌ NOT STARTED

Goal: run an async step **concurrently** with the rest of the workflow, and make `dependsOn` the
point where the workflow actually waits for it. This replaces the Phase-9 blocking model (choice (a))
with the deferred model (b).

**Why this matters.** Phase 9 waits inline, so a workflow halts on an async step even when the steps
that follow have nothing to do with it:

```
step1  async receive        blocking (today): everything stops here, up to `timeout`
step2  REST                 non-blocking (Phase 14): runs immediately, in parallel
step3  REST
step4  REST
step5  REST, dependsOn: [step1]   <- the ONLY place the workflow should wait
```

Worse, blocking makes step-level `dependsOn` almost meaningless for its stated purpose: by the time
step 5 is reached the dependency has already settled, so the "gate" never gates anything. The spec is
explicit that this field exists for the concurrent case:

> "The `dependsOn` field at the step level is primarily intended to coordinate asynchronous
> operations." … "When a step must wait for an asynchronous operation to complete before proceeding,
> `dependsOn` establishes a join point for **in-flight** async work."

*(Verify this second quote against the rendered spec before implementing — it was read via a summarizing
fetch, unlike the first.)*

**Design decisions (agreed):**
1. **No new step status is needed.** `models.go` already defines `StepStatusPending`, `StepStatusRunning`,
   `StepStatusSuccess`, `StepStatusFailure`, `StepStatusSkipped`. An in-flight async step is
   `StepStatusRunning`; it becomes success/failure when its goroutine settles.
2. **The step function returns immediately; the goroutine does not.** `ExecuteStep` spawns a goroutine
   that performs the `Receive` (up to the step's `timeout`) and returns a "started" result right away.
   The goroutine is the long-lived part — it lives for the whole receive, not briefly.
3. **`checkStepDependencies` becomes a join.** Today it reads a status; it must instead: if the
   dependency is `Running`, block until that goroutine settles (bounded by the async step's own
   `timeout`), then apply the existing Phase-7 rule — success ⇒ proceed, failure/timeout ⇒ hard error,
   which fails the dependent step and the workflow.
4. **Nothing is left dangling.** If no step ever joins an in-flight step, the workflow waits for it at
   the end: every spawned goroutine must settle (success or timeout) before the workflow completes.
5. **Telemetry stays correct, ordering gets interleaved.** Step spans will overlap in wall-clock time,
   which is expected for concurrent work. Parent/child links are unaffected because `ParentID` is set
   explicitly (`state.WorkflowSpanID`), not derived from emission order; per-step attributes/outputs are
   emitted exactly as today, just when the goroutine settles rather than inline.
6. **No new graph work.** `BaseNodeWidget` already renders `traceState: 'running' | 'passed' | 'failed'`
   (running = `ThemeColors.PRIMARY`), so an in-flight async step reuses the existing running animation
   and turns green/red on settle. This is the one part of Phase 14 that needs **no** change.

7. **Only `receive` goes async; `send` stays inline.** A publish has no waiting semantics, so making it
   concurrent buys nothing and only adds ordering surprises.
8. **An output reference without `dependsOn` is a USER ERROR, not an implicit join.** If a step reads
   `$steps.<asyncStep>.outputs.x` while that step is still `Running`, the runtime does **not** silently
   wait — it emits a **warning** naming both steps and telling the author to declare `dependsOn`. The
   value resolves as it does today (nil), so behavior is unchanged; the author is simply told why.
   *(Optional extra: the LSP could flag this statically — a step referencing an async step's outputs
   without listing it in `dependsOn` — but the runtime warning is the agreed requirement.)*
9. **Async step outputs are stored like any other step's.** An async step is not special: its result
   lands in `state.StepsData`/`StepsStatus` when the goroutine settles and stays readable, so two
   steps joining the same async step both observe the same settled outcome. Nothing is consumed once.
10. **Cancellation is one-directional.** If the **workflow** fails at some step, all in-flight
    goroutines are cancelled — there is nothing left to wait for. But a **goroutine failing does NOT
    fail the workflow**: an async step that times out only causes a failure where something actually
    `dependsOn` it. An unjoined failure is still recorded (status + telemetry) but does not abort the run.
11. **Goroutine lifetime = until the receive settles.** It ends as soon as a matching message arrives
    **or** the timeout elapses, whichever comes first — it never lingers past that. This already falls
    out of `Adapter.Receive`, which returns on the first match or `ErrReceiveTimeout`.

**Unresolved — decide before implementing:**
- **`goto`/retry jumping backwards past an in-flight async step**: does that re-run the async step, or
  join the one already running? Deliberately left open.

**Implementation note (important).** Today the runner is effectively single-threaded, so
`ExecutionState` (`StepsData`, `StepsStatus`, outputs) is written without synchronization. Once async
steps settle from goroutines, that state becomes **shared mutable state across goroutines** and must be
guarded (a mutex on `ExecutionState`, or funnelling results through a channel the main loop drains).
A concurrent map read/write in Go is a fatal runtime error, not a recoverable one — so this is a
correctness requirement, not an optimization.

**Sequencing.** Do this LAST, after Phase 11. It is only *meaningful* against a real broker: on the
in-memory adapter a receive can only ever return a message the workflow itself sent, so there is
nothing genuinely in-flight to overlap with. It also pairs naturally with Phase 13's status rendering.

**Implementation steps — in this order.** The ordering is not cosmetic: step 1 must land before any
goroutine exists, or every step after it is racy and the race is a fatal crash rather than a wrong
answer.

**1. Guard `ExecutionState` FIRST, with no concurrency yet.**
[models.go](../../arazzo-designer-cli/internal/models/models.go) — `StepsData`, `StepsStatus`,
`WorkflowOutputs` and the dependency maps are written today with no synchronization because the runner
is single-threaded. Pick one of two shapes and apply it consistently:
- a mutex on `ExecutionState` with accessor methods (`SetStepStatus`, `RecordStepData`, …), making
  every write go through one place; or
- a results channel the main loop drains, so only the main goroutine ever writes.

The channel version is harder to retrofit (every writer must be reachable from the loop) but removes
the class of bug entirely. Either way, land it as its own commit with `go test -race` green **while
still sequential** — a clean baseline before the behaviour changes.

**2. Spawn only `receive`.**
[step_executor.go](../../arazzo-designer-cli/internal/runner/executor/step_executor.go) / `async_executor.go`
— `executeReceive` moves into a goroutine; `ExecuteStep` returns a "started" result immediately and the
step is `StepStatusRunning` (decision 1: the status already exists). `executeSend` stays inline
(decision 7). Everything the goroutine settles goes through the step-1 accessors.

**3. Turn the gate into a join.**
[runner.go](../../arazzo-designer-cli/internal/runner/runner.go) `checkStepDependencies` currently
reads a status. It must now: if the dependency is `Running`, block until that goroutine settles
(bounded by that step's own `timeout`), then apply the existing Phase-7 rule unchanged — success
proceeds, failure/timeout is a hard error. Keep the three reference forms working (local `stepId`,
`$workflows.…`, and the cross-document form that still errors as unsupported).

**4. Drain before the workflow completes.**
`ExecuteWorkflow` must wait for every spawned goroutine to settle before returning (decision 4), so a
never-joined receive cannot outlive the run. A `sync.WaitGroup` alongside the state guard is enough.

**5. Cancellation, one direction only.**
A workflow failure cancels in-flight goroutines; a goroutine failure does **not** fail the workflow
(decision 10). Thread a `context.Context` from `ExecuteWorkflow` into the receive goroutine — which
means `Adapter.Receive` needs cancellation. Today it blocks on `messageBuffer.receive`'s polling loop
until its deadline. Either add a `context` parameter to `Receive` (an interface change across all
three adapters, the same shape as the `Correlation` change in Phase 11) or give the buffer a cancel
channel it selects on. **Prefer the context**: it is idiomatic and the adapters already take a timeout,
so the signature is already about lifetime.

**6. Warn on an unjoined output reference.**
A step reading `$steps.<asyncStep>.outputs.x` while that step is `Running` must warn naming both steps
and telling the author to declare `dependsOn` — it must NOT implicitly wait (decision 8). The value
resolves as it does today (nil), so behaviour is unchanged; only the diagnosis is new. Hook it where
`$steps` resolves in [evaluator.go](../../arazzo-designer-cli/internal/evaluator/evaluator.go), which
needs access to the step statuses.

**7. Verify telemetry under overlap.**
Step spans will now overlap in wall-clock time. Parent/child links are set explicitly from
`state.WorkflowSpanID` rather than derived from emission order, so they *should* be unaffected —
verify rather than assume, with a test asserting parentage on interleaved spans.

**8. Re-check the Phase 11 reconnect gap.** ✅ **Fixed 2026-09-17** (see Known Issues) — kept for context.
The high-priority MQTT gap above ("a reconnected client silently stops receiving") gets materially
more likely here: a receive now stays in flight for its whole timeout instead of a few seconds inside
one step, so the exposure window grows a lot. **Fix that first, not after.**

**Watch for:** `serializerRegistry()` lazily assigns `se.Serializers` without a lock, and
`StepExecutor.asyncAdapters` is written unguarded — both are harmless while sequential and both become
races here. They are listed in the Phase 10/11 gaps; fold them into step 1.

Tests: an async step followed by unrelated REST steps does not delay them; a later `dependsOn` step
waits for the in-flight step and then runs; a timed-out async step fails its dependents; a timed-out
async step that nothing depends on does NOT fail the workflow; a workflow failure cancels in-flight
goroutines; a workflow with a never-joined async step still waits for it before completing; two steps
depending on one async step both see the same result; referencing a running step's outputs without
`dependsOn` warns; telemetry keeps correct parent/child links with overlapping spans; the whole suite
runs clean under `go test -race` (the shared-state requirement above).

---

## Final Acceptance Criteria

- `arazzo: 1.1.0` accepted everywhere; `1.0.0`/`1.0.1` still work. *(model layer ✅)*
- `$self` and v1.1.0 source resolution work. *(model ✅ / runtime ❌)*
- `asyncapi` sources load and resolve.
- `channelPath`/`action`/`correlationId`/`timeout`/`dependsOn`/`querystring` modeled, validated,
  completed *(✅)*, and **executed/visualized** *(❌)*.
- Selector Objects & Expression Type Objects work in supported locations *(modeled ✅ / evaluated ❌)*.
- JSONPath, XPath, JSON Pointer selectors/replacements supported.
- `$message` expressions work for AsyncAPI receive steps.
- OpenAPI execution remains stable.
- AsyncAPI execution works through the in-memory/test adapter; missing-real-broker errors are clear.
- Serialization separated from adapters, JSON first; Protobuf/Avro via registry, not hard-coded.

## Assumptions

- Scope is full-product support: editor, validation, visualization, CLI runner, MCP, tests.
- AsyncAPI execution is pluggable, not hard-coded to a specific broker initially.
- Real broker adapters are added incrementally after the adapter interface + serialization are stable.
- JSON is the first serialization format; Protobuf/Avro/CloudEvents/custom are follow-ups.
- Existing `1.0.0`/`1.0.1` behavior stays backward compatible.

## Suggested Execution Order

The model/LSP work (Phases 1–2) is done, so an implementing AI should start at **Phase 3** and
proceed 3 → 12. Phases 4 and 5 share the selector/expression service and are best done together;
Phase 6 depends on Phase 4; Phase 7 is independent and can be parallelized with 4–6; Phases
8–11 form the AsyncAPI runtime track and depend on 3 (resolution) + 4–5 (evaluation) + 9
(adapter) before 10–11. Phase 12 surfaces all of it through the CLI and MCP; Phase 13 (visualizer UI,
design agreed 2026-09-11) and Phase 14 (non-blocking async steps) are the last two — Phase 14 last of
all, since it only becomes meaningful once Phase 11 provides a real broker to wait on.

**The project-wide example sweep and the user-facing documentation page come after Phase 14**, in the
end-of-project batch. They were Phase 12 steps 3–4 and moved deliberately: every later phase changes
what they must say, and example headers quote runtime messages verbatim, so writing them mid-flight
guarantees rewriting them. Each phase still ships its own examples with it — what moved is the
cross-cutting sweep and the single user-facing page.

## Team review follow-ups (Dec 2026) — ✅ DONE (branch `stable2`, released as 0.4.0)

After the v1.1.0 work was presented, the team asked for a set of small changes. Each was built and
verified on its own (build, vet and full tests of every affected module, plus an end-to-end check where
it could run), and most ended in one or two small commits. Writing the user examples then exposed two
runner bugs and two graph gaps, which were fixed in the same round. This section is the record of what
changed and **why**, as source material for the user documentation. The open items it found are under
Known Issues below.

### 1. Extension and visualizer changes

| Change | Why | Where | Commits |
|---|---|---|---|
| The server's terminal is named **Arazzo Server** (was "Arazzo MCP Server") | it shows every server log, not only MCP traffic | [mcpServerTask.ts](arazzo-designer-extension/src/mcp/mcpServerTask.ts) | `9d900ee` |
| A **View traces** button on the canvas, top right below the title bar, opens the *Arazzo Trace Server* output | traces were reachable only through the Output panel's dropdown | `showTraceOutput` notification in [state-machine-types.ts](arazzo-designer-core/src/state-machine-types.ts) → [RpcClient.ts](arazzo-designer-rpc-client/src/RpcClient.ts) → [RPCLayer.ts](arazzo-designer-extension/src/RPCLayer.ts) → `TracerServer.showOutput()` in [tracerServer.ts](arazzo-designer-extension/src/mcp/tracing/tracerServer.ts); the button is an `@xyflow/react` `Panel` in [WorkflowView.tsx](arazzo-designer-visualizer/src/views/WorkflowView/WorkflowView.tsx) | `9f99fd8`, `b17c166`, `8fdb22c` |
| The AsyncAPI step icon is an outline, like the OpenAPI one | it was the only dark-on-white icon | visualizer icons | `2629f5f` |
| The **Start** node's properties list the workflow's `dependsOn`; each workflow of this document is a button that opens it | workflow dependencies were shown nowhere | [NodePropertiesPanel.tsx](arazzo-designer-visualizer/src/views/WorkflowView/NodePropertiesPanel.tsx), `handleOpenWorkflow` in WorkflowView | `209ae08`, `3b775a3` |
| A nested step's **Workflow ID** (Operation Details) is the same button | jump straight to the workflow a step runs | NodePropertiesPanel (`canOpenWorkflow`, `renderWorkflowButton`) | `30d3437` |
| `WorkflowView`'s styled components moved to [WorkflowView.styles.ts](arazzo-designer-visualizer/src/views/WorkflowView/WorkflowView.styles.ts) (4 unused ones deleted) | readability | — | `02d141a` |

Design notes:
- **View traces lives on the canvas, not in the title bar** (team decision). Its click calls
  `stopPropagation()`, because the canvas's own click handler closes an open side panel.
- **Only a workflow of this document can be opened.** A `$sourceDescriptions.<name>.<wf>` dependency, or an id
  no workflow has, stays plain text. Opening reuses the Overview's `openView` call, so the workflow panel
  is recreated on the chosen workflow.
- **Decided: no further refactor of `WorkflowView.tsx`.** Moving its handlers into custom hooks was
  considered and declined. The visualizer has no automated tests, and the risks (refs shared between
  hooks, `useCallback` dependency arrays, the trace listener registered on every render) are invisible to
  the type-checker. Only the styles moved.

### 2. Editor checks added

| Check | Severity | When | Where |
|---|---|---|---|
| No content type declared | warning | neither the step's `requestBody.contentType` nor the AsyncAPI document declares one, so the message is sent (or read) as JSON | `validateMessageContentType`; see Phase 10 (raised from information on 2026-12-07) |
| A cross-workflow step dependency that can never be met | warning | a step `dependsOn: $workflows.<wf>.steps.<s>` while `<wf>` is not in its own workflow's `dependsOn` | `checkCrossWorkflowDependencyRuns`; see Phase 7; example `phase7/09` |
| Where the run goes when no success action matches | information | every `onSuccess` action has criteria, and none of them already goes to the next step | `checkSuccessFallthrough` (§3 below) |
| A step that can never run | warning | no path from the first step reaches it | `checkUnreachableSteps` (§3 below) |

All in [validator.go](arazzo-designer-lsp/validator/validator.go). **The severity rule:** a *warning*
marks something that will surprise the author at run time, or is almost always a mistake. *Information*
states a default the author may want to see, such as the in-memory broker or a fall-through.

### 3. How a step decides where the run goes next

The runner, the graph and the editor now share one model. The documentation should explain it in these
terms, because it confused the team too.

**Two levels of criteria, with different jobs:**
1. **The step's `successCriteria`** decide whether the step **passed or failed**.
   - Failed → its `onFailure` actions. With no `onFailure`, or none matching, the run ends as a failure
     (spec §5.8.5.1's default when `onFailure` is omitted).
   - Passed → its `onSuccess` actions.
2. **The `criteria` on each action** only pick a **direction** after the step has passed (or failed). They
   never change pass/fail. The actions are checked **in the order written**, and the **first** whose
   criteria hold is taken (spec §5.8.5.1). An action with **no** criteria always holds.

**When the step passed but no success action matched, the run continues with the next step in the
list.** Spec §5.8.5.1 only defines the case where `onSuccess` is omitted ("If omitted, the next sequential
step shall be executed as the default behavior."). It says nothing about an `onSuccess` whose actions all
miss. The runner treats both the same way ([action_handler.go](../../arazzo-designer-cli/internal/runner/executor/action_handler.go),
which ports the Python arazzo-runner's ActionHandler).

**Decided (2026-12-14): keep the runner as it is; make the fall-through visible instead.** Ending the
run when no action matches was considered and rejected:
- success actions read naturally as *exceptions* to the normal flow ("go to X if …, otherwise carry on");
- Arazzo has no "continue" action, so "otherwise carry on" would need a `goto` naming the next step,
  which breaks silently when a step is inserted;
- other runners (the Python arazzo-runner this one ports) carry on, and the same file should behave the
  same in every tool;
- the 0.3.x behaviour would change under existing workflows;
- an early end would report **success** with the remaining steps silently skipped.

The risk the team raised, a run falling into a step meant for another path, is real. It is handled by
**showing** the fall-through in two places: the graph draws it, and the editor notes it.

**The graph rules** ([InitVisitor_v2.ts](arazzo-designer-visualizer/src/visitors/InitVisitor_v2.ts)):
- **A step with `onSuccess`** gets an arrow to each action's target. The actions are sorted gotos, then
  retries, then ends, *for layout only*; the order in the file still decides which one wins.
- **Plus an "otherwise" branch** to the next step (or to End on the last step) when no action is always
  taken, unless an action already goes there (`successFallback`). On the last step it is also skipped
  when an `end` action exists.
- **A step without `onSuccess`** gets an arrow to the next step, or to End.
- **`onFailure` targets** are drawn as the failure path. With no `onFailure`, nothing is drawn, because the
  run ends.
- **Each branch carries its own label** (`branchLabels` on the condition node). Labels used to be looked up
  by position in the *unsorted* action list, so whenever the written order differed from the sorted one,
  correct arrows carried the wrong names (example 04's retry arrow read "useFallback"). Fixed in the same
  change.
- **A `goto` to another workflow** (`workflowId`, no `stepId`) is drawn as a normal step node carrying that
  `workflowId`. It gets the Arazzo logo and the panel's open-workflow button, and the panel title shows
  the workflow's name. It used to be an end node labelled "Missing: <action name>". When a goto names
  both, `stepId` wins as before; that form is invalid and the editor flags it (see Known Issues for the
  runner's opposite choice).
- **A step no arrow reaches is not drawn.**

**The editor rules match the graph:**
- `checkSuccessFallthrough` notes the fall-through exactly when the graph adds an "otherwise" branch.
- `checkUnreachableSteps` warns on exactly the steps the graph leaves out. It walks from the first step
  along every success goto, the success fall-through and every failure goto. A `retry` stays on its step
  (the runner re-runs the current step even when the retry names another), and `dependsOn` only gates.
- Reusable `reference` actions are resolved through `components` in both places; one that cannot be
  resolved is never taken.

**Verified on every example in the repository.** The graph tree was built with the old and the new
builder for all 276 workflows in `examples/`, and every arrow was compared:
- 261 were identical;
- 12 changed only their labels, from wrong to right;
- 3 gained the missing fall-through branch;
- the workflow-goto change touched only `trace_architecture/04-goto`.

Across all 205 Arazzo files, the editor's never-runs warning fires on **exactly** the 10 steps the
graph leaves out, with none extra and none missed. User example 03 now writes both of its search branches
out explicitly (`nothingFound` and `found`), so it relies on no fall-through at all.

### 4. Runner fixes

- **`regex` success criteria now test their `context` value** (spec §5.8.11.4.2: the pattern is applied to
  the context, and a null or undefined context fails). The old code kept the context only when it
  resolved to a JSON object. Otherwise it matched the pattern against a `%v` dump of the *whole* step
  context, so anchored patterns on a single value failed (even the spec's own `$statusCode` / `^200$`
  example), and loose ones passed by matching unrelated fields.
  - Now: a context that resolves to a value is matched as that value's text; one that resolves to
    nothing fails the check. With no `context`, the old behaviour stays (a text body, else the whole
    context).
  - Only step `successCriteria` were affected: action criteria in `action_handler.go` were already
    right. The bug dates from the original runner (`90307f8`).
  - Fix and tests: [success_criteria.go](../../arazzo-designer-cli/internal/runner/executor/success_criteria.go),
    `success_criteria_test.go` (`a4c9253`). 4 of its 7 cases failed on the old code.
- **A run that gives up after its retries now says why.** It used to fail with an empty error, no class and
  no step statuses. It now reports `step '<id>' failed after <n> retries: <the last attempt's error>`, the
  last attempt's class (retrying does not change the cause, so no new class was added), the step
  statuses, and the same reason on the workflow's trace span.
  - Fix and tests: the retry-exhausted `end` branch of [runner.go](../../arazzo-designer-cli/internal/runner/runner.go),
    `retry_exhausted_test.go` (`dbcd957`).

### 5. Examples and repository layout

**[`examples/user_examples/`](../../examples/user_examples/)** holds the user-facing examples: 18
workflow files plus a `specs/` folder of shared sources (`toolshop.openapi.yaml`, the in-memory
`shop-events` and `telemetry` AsyncAPI documents, and the public `sensors` (MQTT) and `echo` (WebSocket)
ones). The order is the basics first: REST, success criteria, branching, retries, failure handling. Then
nested workflows, the two kinds of dependencies, selectors, replacements, expressions, `$self`, async
send/receive, correlation IDs, content types, REST and async together, real brokers, and the editor
checks.

The decisions behind them:
- **One feature per file**, with a 1–3 line comment saying what it shows and whether it needs internet.
- **Every input has a default**, so Try with curl runs any example without asking for values.
- **The async examples run on the built-in in-memory broker**, so they work offline. They show only the
  blue in-memory note in the editor.
- **Every receive has a `correlationId`, and every channel declares where it lives**, so the editor shows
  no warnings on them. The public-broker channels locate the id in the payload (`$message.payload#/token`),
  because MQTT 3.1.1 and WebSocket carry no headers.
- **`$self` example 12** uses `$self: specs/12-self-and-source-locations.arazzo.yaml`, so its relative
  source resolves inside `specs/`.
- **Example 18 is deliberately broken**, so it shows the editor's warnings.
- **Verified:** every file was run through the editor's own diagnostics pipeline, and every workflow was
  run with the CLI. All behave as their comments say.
- **Example 04 keeps its warning (decided 2026-12-16).** Its `neverReached` step sits after an
  unconditional `end`, so the editor's never-runs warning fires on it. That is exactly what the step
  demonstrates, and the example itself is correct, so it stays: the only user example besides 18 with a
  warning, and on purpose.

**Everything else** moved to `examples/development_testing/` (`git mv`, so history follows), and
`examples/README.md` points users at `user_examples/`. Every path in this plan, `CLAUDE.md`, the Jaeger
guide and the example READMEs was rewritten; a link check found none broken by the move.

**No code or test reads `examples/` any more.** Two LSP tests used example files as fixtures. They now read
their own copies in `testdata/` folders (`arazzo-designer-lsp/server/testdata/targeting/`,
`arazzo-designer-lsp/validator/testdata/`), and a missing fixture **fails** the test instead of skipping
it. This turned up 4 checks in the old `TestExampleFixtures` that had been **silently skipping** since
their files moved into `phase1/`. They run, and pass, again. Both Go suites pass with `examples/` renamed
away.

**Old working notes** (24 files: session summaries, fix notes, old plans) moved to
`extensions/arazzo-visualizer/temp_instruction_logs/`, with the package ones in subfolders named after
their package so their cross-links still resolve. `ICON_SETUP.md` and `NAVIGATION_GUIDE.md` no longer
ship in the VSIX.

### 6. Release 0.4.0

- The extension's version is **0.4.0**, and `CHANGELOG.md` has an Added / Changed / Fixed entry covering
  everything since 0.3.2. 0.3.2 itself only changed the license name and the publishing workflow, so it
  has no entry.
- **The extension README** (the Marketplace page) kept its structure and voice. It gained "Who Is It For",
  an "Event-Driven Workflows" section, "Try the Examples", the 0.4.0 features in the existing sections,
  and 1.1.0 spec links.
  - It shows **three GIFs**, recorded and added on 2026-12-17 (`a4ed6de`): `v4_copilot_demo.gif`
    (4.5 MB), `v4_run_demo.gif` (3.7 MB) and `v4_tls_demo.gif` (3.6 MB). More than three was judged
    clutter.
  - Marketplace images must be HTTPS and cannot be SVG. Like the existing GIFs, these load from
    `raw.githubusercontent.com/wso2/arazzo-tools/main/...`, so they appear only once merged upstream.
  - The README says plainly that Kafka and brokers needing a username and password are not supported yet.
- **Suggested, not done:**
  - exclude the demo GIFs from the VSIX, about 42 MB with the three new ones, that no install needs (the
    README loads them from GitHub; only `loader.gif` is used at run time);
  - give the Marketplace a proper description, categories and keywords (currently `Other` and none);
  - turn the root `README.md` into a landing page, since `development_setup.md` now holds the setup guide.

### 7. Later changes (2026-12-16 – 2026-12-17)

**The visualizer redraws when the file changes on disk** (`fdd8b3f`). It used to redraw only on VS Code's
save event, which fires only for saves made **inside** VS Code. A file written straight to disk, which is
how an AI agent such as Claude edits files, fired nothing, so the diagram kept showing the old version.
- [webview.ts](arazzo-designer-extension/src/visualizer/webview.ts) adds a file watcher on
  `**/*.{yaml,yml,json}` next to the save listener. When the file the visualizer shows changes or is
  re-created, it calls the same `refreshDiagram()`. Some tools replace a file rather than rewrite it, so
  a create counts too.
- **Same-file test:** file paths are compared, ignoring case on Windows, because the stored document URI
  can be spelled differently from the watcher's (drive-letter case, an encoded `:`).
- **No double redraw:** a VS Code save fires both the save event and the watcher, but `refreshDiagram`
  is debounced (500 ms), so it redraws once.
- **Lifetime:** the watcher is disposed with its panel.
- **Limit:** a workspace glob, so a file opened from outside the workspace still redraws only on save.

**After an outside edit, Try asks to restart the server** (`c4934c1`). The Arazzo server loads the file
once, when it starts ([server.go](../../arazzo-designer-cli/internal/mcpserver/server.go), `NewMCPServer`),
so until it restarts it runs the old version. The extension already tracked "changed since the server
started", but only through the save event, so after an outside edit Try silently ran the old file.
- [extension.ts](arazzo-designer-extension/src/extension.ts): one function, `markServedFileChanged`, is now
  called by **both** the save listener and a file watcher. The two kinds of save cannot drift apart.
- It sets the mark that `arazzo.tryWorkflow` / `arazzo.tryAIWorkflow` read. The visualizer's Try buttons
  run those same commands, so the CodeLens and the visualizer both show the restart prompt. Starting or
  stopping the server clears the mark.
- **Corrected along the way:** the old comments said the CodeLens label switches from "Try" to
  "Retry"/"Rerun". It never did, because the label code does not read the mark. The comments now describe
  what happens. Showing the state on the label was discussed and left out: the prompt is what matters.
- The webview is also notified (`isFileDirty`), but nothing in the visualizer listens for it yet.

**One command opens the Overview** (`089e570`, `e17f77d`). Two palette entries were both titled "Open
Arazzo Visualizer" and opened **different** pages, and a third duplicated one of them:

| Command | Before | After |
|---|---|---|
| `arazzo.visualize` | "Arazzo: Visualize Arazzo Workflow", Overview, palette only | **"Arazzo: Open Arazzo Overview"**, used by the palette, the editor toolbar icon and the workflow view's Home button |
| `ArazzoDesigner.openAPIDesigner` | "ArazzoDesigner: Open Arazzo Visualizer", Overview, toolbar and Home button | hidden from the palette (`menus.commandPalette`, `when: false`); still registered as the code that opens the Overview |
| `arazzo.openDesigner` | "Arazzo: Open Arazzo Visualizer", the workflow graph | unchanged; the **Visualize** CodeLens uses it |

- **Why the old command was hidden, not deleted:** it holds the open logic that has always worked, and it
  handles every way a file is passed in. `arazzo.visualize` now hands over to it instead of keeping its own
  copy, which did not handle them all. The toolbar passes a `Uri`, the Home button a URI string, and the
  palette nothing (the open editor's file is used).
- **Verified:** nothing else in the repository refers to the old names. The extension's UI test config
  points at a folder that does not exist, so no tests depended on them.
- **Still odd, not changed:** two category names ("Arazzo" and "ArazzoDesigner"); *Create OpenAPI/Arazzo
  File* creates only an OpenAPI file; *Create Arazzo Workflow File* starts new files at `arazzo: 1.0.1`.

**README follow-ups:**
- The Copilot section is now **AI Support**: creating and editing workflows works with any assistant that
  writes the file (named: GitHub Copilot and Claude). The Copilot-only parts still name Copilot:
  - **Try with AI**, which opens Copilot Chat;
  - starting the server and switching TLS checking from chat, which use language-model tools only Copilot
    calls;
  - the "Use Copilot as the entry point" line.
- **TLS stays a one-line bullet.** A longer step-by-step paragraph was written and reverted as too long;
  the GIF shows the steps.
- **Quick Start** names the toolbar icon and the command as *Open Arazzo Overview*.
- **Try the Examples** says to start the Arazzo server first, because the Try with curl CodeLens appears
  only while the server runs for that file.

**The TLS example has inputs.** `development_testing/TLS_test/tls-smoke.arazzo.yaml` gained `userId` and
`userName`. They are required with no default, so Try with curl opens the inputs panel for a demo. They
are echoed in the workflow's outputs, and no step uses them. Verified against the self-signed server:
- TLS checking on: the run fails with `x509: certificate signed by unknown authority`;
- TLS checking off: it succeeds and returns both inputs.

## Known Issues / Bugs (separate from the v1.1.0 phases — fix independently)

> **End-of-project cleanup batch.** Best tackled together at the very end, after Phases 1–14, in one
> final pass: (1) the final XPath push (XPath selectors + `targetSelectorType: xpath`, see Phases 4/6), (2) ~~the server-stop UI bug below~~ (could not reproduce, 2026-09-17 — see its entry), (3) executable `type: arazzo` source descriptions below, (4) the two remaining LSP validation blind spots below (goto target existence; $steps refs outside parameters), (5) JSON line mapping in the LSP parser below, (6) **the project-wide example sweep**, (7) **the user-facing documentation page** — those two moved out of Phase 12 — (8) ~~a nested workflow's spans should join the parent's trace~~ (fixed 2026-10-08), and (9) **an unresolvable `channelPath` channel should be flagged in the editor**, and (10) **the runner
gaps found in the Dec 2026 team review**: a handled failure still failing the run, retry targets,
reusable actions, and a goto naming both a step and a workflow. See below.

### Externally reported issues #45–#51 (opened by @notlakshitha, Oct 2026) — all VERIFIED VALID, none fixed

Seven issues filed against `main` @ `fb577d1` by an outside contributor, who offered a PR for each.
Checked against the code on 2026-11-21: **every claim reproduces.** #46 (half), #47, #48, #49, #50
and #51 are fixed (see the table). **#45 is declined:** the MCP Playground's `openMcpPlayground` has
no caller anywhere and the feature was removed from the plugin, so the code is dead and the bug is
unreachable - the right fix is deleting it, not repairing it. Runnable reproductions for all of them live in `examples/development_testing/bug_fix2_examples/`. Listed
worst first; the line numbers are from that check, so re-confirm before editing.

| # | what is wrong | where | impact |
|---|---|---|---|
| 48 | ~~path parameters are substituted with no URL encoding~~ **✅ FIXED 2026-12-03 on `bug_fixes2`** — `url.PathEscape` per value, with `http_executor_test.go` covering a slash, a traversal, a space and a question mark; an ordinary id is untouched and query parameters are unaffected | `httpexec/http_executor.go` `ExecuteRequest` | **highest** — the request goes to a different path |
| 49 | ~~cookie values with `;` are silently corrupted by `AddCookie`~~ **✅ FIXED 2026-12-03 on `bug_fixes2`** — the bytes net/http would DELETE (control, DEL and above so every non-ASCII byte, `"`, `;`, `\`) are percent-encoded instead, and a value needing no encoding is sent byte-identical; space and comma keep Go's lossless quoting. The receiving server must percent-decode, which is the trade for losing nothing | same file | high — silent data loss, step still passes |
| 50 | ~~form bodies render nested values with `fmt.Sprintf("%v")`~~ **✅ FIXED 2026-12-03 on `bug_fixes2`** — an object or array in a form body now fails the step before anything is sent, tagged `document_invalid` and naming the field, rather than guessing an encoding | `buildRequestBody` | high — `map[c:2]` on the wire |
| 51 | ~~the same line renders a JSON `null` as `<nil>`~~ **✅ FIXED with #50** — a null is sent as an empty field (`c=`); omit the key to send no field | same line as #50 | high |
| 45 | the MCP Playground reports success for a 404, and JSON-RPC errors as empty results | `arazzo-designer-extension/src/mcp/mcpPlaygroundWebview.ts` | medium — misleading, dev tool only |
| 47 | ~~a YAML file named `*.arazzo` is parsed as JSON~~ **✅ FIXED 2026-12-03 on `bug_fixes2`** — one `formatOf` helper: `.yaml`/`.yml` → YAML, `.json` → JSON, anything else decided by the first meaningful character. Applied to all THREE places that had the rule, `loadSpecFile` (source descriptions) included, which the issue did not mention. The extension now lists `.arazzo` in its language contribution, without which it never activated for such a file | `loader/loader.go`, `arazzo-designer-extension/package.json` | low — confusing error |
| 46 | ~~`/` is treated as the whole document instead of the empty-string key (RFC 6901)~~ **✅ FIXED (half) 2026-12-03 on `bug_fixes2`** — only the empty pointer is the whole document now; `/` names the `""` member. The issue's OTHER half, rejecting a pointer with no leading `/`, was **deliberately declined**: it is the one case where the RFC-correct answer is to return nothing silently, and user documents may rely on today's leniency | `evaluator/evaluator.go` `ResolveJSONPointer` | low — needs an empty-string key |

**What the check actually produced** (real output, against the real code):

```
#48  path {id}="a/b"            -> server saw "/users/a/b/profile"
#48  path {id}="../admin"       -> server saw "/users/../admin/profile"
#49  cookie sid="abc;def=xyz"   -> server saw "sid=abcdef=xyz"   (Go logs "dropping invalid bytes")
#50  form nested                -> body "a=1&b=map%5Bc%3A2%5D&d=%5B1+2%5D"
#51  form null                  -> body "a=true&b=false&c=%3Cnil%3E&d=0"
#50  the same payload as JSON   -> body {"a":"1","b":{"c":2},"c":null}        (correct)
#46  pointer "/"                -> the whole document, not the "" member
#47  LoadArazzoDoc(workflow.arazzo)      -> failed to parse JSON arazzo file: invalid character 'a'
#47  LoadArazzoDoc(workflow.arazzo.yaml) -> ok, same bytes
```

**Three things the issues do not say, found while checking:**

1. **The `%v` bug is not only in bodies — STILL OPEN after the #50/#51 fix.** `toStringMap` formats
   path, query, header AND cookie values with `fmt.Sprintf("%v", val)`, so an object-valued query
   parameter still becomes `map[c:2]`. The body fix deliberately left it alone: parameters feed four
   different places and deserve their own change, with the same policy (refuse an object, send a null
   as empty).
2. **Three of the proposed tests assert the BUGGY output** (#49, #50, #51) — they pass today and fail
   once fixed. They are reproductions, not regression tests, and need inverting.
3. **#46's second half was declined (2026-12-03).** The function also accepts pointers with no leading
   `/` (`"a"` resolves today). Tightening that is correct per RFC 6901, but it would turn a working
   document into one that silently returns nothing - and a Selector Object lets a user write the
   pointer by hand. Every example, test and internal call site already uses a leading `/`, so nothing
   we ship depends on the leniency; it stays as a kindness to documents we cannot see.

**One caveat on #48:** percent-encoding is right, but it would break any workflow deliberately passing a
multi-segment value through one `{param}`. Non-standard, but grep the examples before shipping.

**On #47, a correction worth keeping:** the extension's content sniffing (`util/specDetection.ts`) only
runs AFTER it has decided the file is YAML or JSON by name, so it did not handle `*.arazzo` either —
the two halves failed differently rather than one being right. Spec §5.8.1.1 (tooling MUST use the
`arazzo` field) is still the reason the name alone cannot decide.

### Project-wide example sweep (was Phase 12 step 3)

Every phase ships examples with it, so this is the **gap-filling pass**, not a rewrite. Deliberately
last: each later phase changes what the set must show, and the headers quote runtime messages
**verbatim** — so the fewer times the set is written, the fewer times it goes stale. When a runtime
message changes, grep the examples for the old text.

Known gaps as of Phase 12:

- **A runnable v1.1.0 OpenAPI-only workflow**, proving v1.1.0 costs a REST user nothing.
  `phase1/v110-openapi-new-fields.arazzo.yaml` looks like this but is **parse-only** — it points at
  `https://api.example.com/openapi.yaml`, which does not resolve, so it proves parsing and nothing
  else. A workflow that actually runs is genuinely missing.
- **Selector objects** — `phase4_selectors/` already has 8 examples and a README. Verify coverage
  before adding anything; the plan's original note assumed a gap that may not exist.
- **XPath** — blocked on the deferred XPath engine (item 1 above). Do these in the same pass.
- A **`target_unresolved` LSP diagnostic** would remove the need for one runtime example, see item 4.

### User-facing documentation page (was Phase 12 step 4)

A real page, not bullet points. Deliberately last, so it describes the finished system once instead
of being rewritten after every phase.

Topics, with the plan sections that are their source material:

| topic | why it trips people up | source |
|---|---|---|
| REST vs AsyncAPI steps | how the tool decides which a step is | Phase 8 |
| `send` vs `receive`, and where direction comes from | the **operation** wins over the step | Phase 8/9 |
| channels vs operations vs topics | three words for adjacent things | Phase 8/11 |
| **broker vs adapter** | the runner implements *adapters*; brokers are external systems | Phase 11 |
| the serializer layer and content-type resolution | the step → document → `defaultContentType` → JSON chain | Phase 10 |
| correlation, and why a declared location matters | the false positive it prevents | Phase 10 |
| the failure vocabulary | what each `error_class` means and whether to retry | Phase 12 step 2 |

The Phase 10/11 sections of this plan are ~370 lines of written material already — this is mostly
reshaping internal notes into user-facing prose, not research.

### A nested workflow's spans should join the parent's trace — ✅ FIXED (2026-10-08)

> **Fix (branch `bug_fixes_1`, [runner.go](../../arazzo-designer-cli/internal/runner/runner.go)):**
> `ExecuteWorkflow` is now a thin wrapper over `executeWorkflowInTrace(workflowID, inputs, parent)`.
> A top-level run passes `nil` and starts its own trace, exactly as before; `executeNestedWorkflow`
> passes the caller's trace id and the calling step's span (the one `ExecuteStep` leaves open for
> this purpose), so the child's workflow span carries `ParentID` and shares the trace. `ParentID`
> already reached OTLP as `parentSpanId`, so a viewer nests the run with no exporter change.
>
> **Tests** ([nested_failure_test.go](../../arazzo-designer-cli/internal/runner/nested_failure_test.go)):
> every span of a nested run shares the caller's trace, the child's start AND end carry the calling
> step's span as parent, a top-level run still has no parent, and two separate runs still get
> different trace ids. Both halves of the fix were removed in turn to confirm the test fails.
>
> **Webview:** unaffected. Node colouring filters by `workflow.id`, and the Logs tab groups runs by
> trace id but builds its cards per span id — so a child called twice in one parent run now shows
> both executions in one run group instead of two groups, which is what one run should look like.
>
> **One run is one trace, everywhere (decided 2026-10-08).** The same applies to the other two ways a
> second workflow is reached, so a single run never splits into unrelated traces:
> - **a workflow-level `dependsOn` dependency** — a CHILD of the workflow that needed it. Its span is
>   open and waiting while the dependency runs, and the dependency's failure becomes the caller's, so
>   the explanation belongs in the same place.
> - **a `goto` to another workflow** — the same trace, but its OWN ROOT, with no parent. A goto hands
>   over rather than waiting: `endWorkflow` closes the caller's span before the target starts, so
>   parenting it would put a child outside its parent's lifetime. A root says "this followed on",
>   which is what happened.
>
> Covered by `TestDependencyAndGotoWorkflowsShareTheCallersTrace`, which also asserts every span of the
> run - all three workflows - carries the one trace id. Verified non-vacuous three ways: giving the
> dependency its own trace, giving the goto target its own trace, and parenting the goto target each
> fail it.

Running a workflow that calls another produces **two unrelated traces**, each with its own trace id
and no parent link:

```
TRACE 8c4dc9ad                     TRACE 10501d07
  workflow parentFails               workflow failingChild      <- parent = (none)
    step   callFailingChild            step   boom
```

It should be one tree, the nested run sitting inside the step that called it:

```
workflow parentFails          start
  step     callFailingChild   start
    workflow failingChild     start
      step     boom           start
        message/http          start / end
      step     boom           end
    workflow failingChild     end
  step     callFailingChild   end
workflow parentFails          end
```

**Most of this already holds.** Phase 12 moved the calling step's span so it is closed *after* the
nested run, so the step span already encloses the child's spans in TIME and in the right order — the
sequence above is exactly what a run emits today. What is missing is only the identity: the child
workflow mints a fresh trace id and sets no `ParentID`.

The fix is to thread the calling step's trace id and span id into `executeNestedWorkflow`, and have
the child's workflow span reuse that trace id with `ParentID` set to the calling step's span. It
touches `ExecuteWorkflow`, which is exported, so it wants an internal variant or an explicit trace
context rather than a signature change on the public method.

**Not urgent.** Nothing is wrong today: both traces are individually correct and complete, and the
webview does not use the tree at all (each workflow has its own graph, and spans are filtered by
`workflow.id`). It shows up in an external trace viewer — Jaeger via `--otlp-endpoint` — where the
nested run currently appears as a second, disconnected trace instead of part of the story.

### An unresolvable `channelPath` channel is not flagged in the editor

The validator checks that a `channelPath`'s **source description** exists and is `type: asyncapi`,
but never that the **channel** it names exists inside that file. So

```yaml
channelPath: localBus#/channels/nosuchchannel
```

gets no squiggle — `localBus` is a real, correctly typed source, and the missing channel is only
discovered when the workflow runs (as `target_unresolved`, see
[step2_errorLabels/06](../../examples/development_testing/async_test/phase12/step2_errorLabels/06-target-unresolved.arazzo.yaml)).

The lookup this needs already exists: `lookupChannelInSources`
([definition.go](arazzo-designer-lsp/server/definition.go)) powers Go-to-Definition and hover on
`channelPath`. It is simply never wired into the validator. Catching it while typing is worth more
than the runtime class that currently reports it, and belongs with the other LSP blind spots in
item 4.

### BUG (HIGH PRIORITY): a reconnected MQTT client silently stops receiving — ✅ FIXED (2026-09-17)

> **Fix (branch `bug_fixes_1`, [adapter_mqtt.go](../../arazzo-designer-cli/internal/runner/executor/adapter_mqtt.go)):**
> re-subscribe after a reconnect. paho calls `SetOnConnectHandler` "both at initial connection time and
> upon automatic reconnect" (its own docs); the adapter's `onConnect` counts the current client's connects
> and, from the second on, subscribes again to every topic `subscribed` still lists (a late callback from a
> client already replaced after a failed connect is ignored). The first connect is skipped —
> `ensureSubscribed` subscribes as it goes, and a second subscribe would make a broker redeliver retained
> messages. A topic whose re-subscribe fails is dropped from `subscribed`, so the next step on it
> subscribes again and reports the failure instead of waiting on nothing. A drop and a reconnect are now
> logged (`mqtt connection to … lost: …; reconnecting`, `mqtt reconnected to …; re-subscribed N topic(s)`),
> so a timeout right after one explains itself.
>
> **Still lost, by decision:** messages published *while* the connection is down. A clean session cannot
> recover them; a persistent session (`CleanSession(false)` + `ResumeSubs(true)`) could, but leaves a
> session on the broker per run and was judged not worth it for a rare, external failure.
>
> **Verified:** two unit tests against the fake client (subscriptions restored and an in-flight receive
> served after a reconnect, the first connect not subscribing twice, a failed re-subscribe retried by the
> next step) — each fails when its part of the fix is removed. End to end with real paho and
> `broker.hivemq.com` through a loopback relay whose connection is cut: paho reconnects by itself, and a
> message published afterwards by a separate client **is received on the new code and times out
> silently on the old**. The real-broker round trip and Phase 11 examples 01 and 04 still pass.

Not part of the end-of-project batch above — this one should be fixed **before Phase 14**, which
widens its window considerably.

If an MQTT connection drops mid-run, paho reconnects by itself, but `CleanSession: true` means the
broker discards the session and restores no subscriptions. `ensureSubscribed` then sees a healthy
connection and a still-true `subscribed[channel]` flag, so it never re-subscribes. The adapter believes
it is listening, the broker has no subscription, and the channel goes quiet with **no error anywhere** —
a receive just times out as though nothing were ever sent. Verified on both halves; full detail,
likelihood and candidate fixes are in Phase 11's limits above. WebSocket is unaffected.

### BUG: stopping the Arazzo server doesn't reset the "server running" UI state — ⚪ COULD NOT REPRODUCE (2026-09-17)

> **Status: could not reproduce, and no code change fixed it.** The start/stop state code is unchanged
> since the initial commit, yet stop now resets all three things listed below — the status-bar button,
> the *Try with curl* CodeLenses and the webview's start-the-server prompt — including start → stop
> repeated, starting on one file then another before stopping, and stopping by closing the terminal.
> Most likely a VS Code change in how a terminated task reports its end.
>
> **Fixed while reviewing the same code** (branch `bug_fixes_1`):
> - **A server that exits at once looked alive for good.** If the process ends before
>   `vscode.tasks.executeTask` resolves, its end event arrives while there is no execution to match, so
>   the task-end listener ignores it and the saved handle points at a dead task: the UI stays "running"
>   and stop cannot reset it — this bug's exact symptom, so the first suspect if it ever returns.
>   `executeMCPServerTask` ([mcpServerTask.ts](arazzo-designer-extension/src/mcp/mcpServerTask.ts)) now
>   notices, drops the handle and runs the normal task-end cleanup. Each start is numbered, so an older
>   server exiting late cannot clear a newer one.
> - **The play button could appear on a file the start then refused.** The server start used an older
>   first-10-lines check than the editor (no quoted version, no JSON, no long comment header). Both now
>   call one helper, [util/specDetection.ts](arazzo-designer-extension/src/util/specDetection.ts).
> - `activateMCPServer` in `mcp/index.ts` is never called; marked `#UNUSED` for a later cleanup.
>
> **Verified** with the real `mcpServerTask.ts` against a fake VS Code API: normal start, stop and file
> switching behave identically before and after; only the two "exits at once" cases differ, and only
> the old code fails them. The shared detection gives the editor identical results on 15 kinds of file.

**Not related to v1.1.0** — a pre-existing extension lifecycle bug; tracked here so it isn't lost.

**Symptoms:**
- Starting a server correctly shows the red **stop** icon + the yellow "Arazzo server: stop" status-bar
  item; while running, the *Try with curl* / *Try with AI* CodeLenses appear and the webview buttons work.
- Clicking stop shows "Arazzo server stopped." and the pseudo-terminal closes (correct), **but the UI
  does not return to the not-running state**: the stop icons remain (the ▶ play button should be the
  only control), the *Try with curl* CodeLenses are still shown, and *Try with curl / Try with AI* in
  the webview no longer prompt "server not running — start it" (they behave as if it's still running).
- For a file whose server was **never started**, all of the above is correct (no stop icon, no
  CodeLenses, webview prompts to start) — so the problem is specifically that **stop doesn't
  propagate the state change** that the never-started case has.

**How it's wired (so the fix is targeted):** a single `notifyStateChange()`
([mcpServerRunner.ts](arazzo-designer-extension/src/mcp/mcpServerRunner.ts) line ~66) drives the refresh — it fires the callback registered via
`onMCPServerStateChange`, which in [extension.ts](arazzo-designer-extension/src/mcp/../extension.ts) (~line 146) does
`setContext('arazzoServerRunning', <running>)`. That context key gates the play/stop status-bar items
and the CodeLens `when` clauses, and the Run-workflow CodeLens provider also refreshes on it.
- **Start** path calls `notifyStateChange()` directly (line ~270) → UI shows "running".
- **Stop** (`stopMCPServer`, ~line 312) deliberately does *not* call it; it relies on the
  **task-end listener** registered in `initializeMCPServerRunner` (~line 340) which, on `onDidEndTask`,
  clears state and calls `notifyStateChange()`.

**Suspected root cause(s) to investigate:**
1. The task-end listener (`registerMCPTaskEndListener`) may not fire (or not match) when the task is
   **terminated** via stop (vs. exiting on its own), so `notifyStateChange()` never runs on stop.
2. Or it fires too early — while `isMCPServerRunning()` (`isMCPTaskRunning()`) still reports `true` —
   so the `setContext('arazzoServerRunning', …)` callback recomputes "running = true" and nothing resets.
3. The **webview's** running state (Try with curl/AI prompt) may be cached/driven separately from the
   `arazzoServerRunning` context key, so even when the others reset, the webview isn't told the server stopped.

**Fix direction:** ensure stop reliably flips the state to not-running — e.g. have `stopMCPServer`
itself call `notifyStateChange()` after stopping (so it doesn't depend solely on the task-end event),
make the `arazzoServerRunning` callback read the post-stop state, and ensure the webview is notified
(or reads `isMCPServerRunning()` live) so its Try-with-curl/AI prompt resets. Then verify all three
reset on stop: status-bar play/stop toggle, CodeLenses, and the webview prompt.

**Files:** `arazzo-designer-extension/src/mcp/mcpServerRunner.ts` (`stopMCPServer`, `notifyStateChange`,
`initializeMCPServerRunner`/task-end listener), `arazzo-designer-extension/src/extension.ts`
(`arazzoServerRunning` context callback, status-bar items), `mcp/runWorkflowCodeLens.ts`,
`mcp/mcpPlaygroundWebview.ts` (webview running state).

### GAP: two remaining LSP validation blind spots (missed detections, not false alarms)
**Found while auditing the validator for misfires during Phase 9.** Items 1–2 are still open: cases the
validator stays silent on when it arguably shouldn't — the opposite of a false positive, so nothing
reports incorrectly today. Additive new rules; fold into the end-of-project batch. Item 3 is kept,
struck through, because it was the root cause the other deferred async checks shared.

1. **A `goto` to a non-existent `stepId` is never validated.** `onSuccess: [{type: goto, stepId:
   doesNotExist}]` produces no diagnostic at all, so a typo there only surfaces at runtime. Both the
   step list and the workflow list are already available to the validator, so this is a small check —
   the same shape as the existing `dependsOn` reference validation.
2. **`$steps.<id>` references are only checked inside `parameters`.** The identical reference in
   `outputs` or `successCriteria` is not validated, so a typo'd step id there is silently unresolved.
   Coverage should be consistent across the three positions.
3. ~~**Async step checks can't see the source document.**~~ **FIXED** (see "Async direction resolution"
   in Phase 9 above). The validator now receives an optional step-action resolver, so an
   `operationId`/`operationPath` step's direction is resolved from the indexed AsyncAPI operation.
   This closed both the "receive with no `correlationId`" gap on that form **and** the
   `operationId`/`action` mismatch diagnostic deferred from Phase 8.

Related and already fixed (recorded so the distinction is clear): the `$steps.<id>` check used to be
a hard **error** whenever the referenced step was declared later, which false-positived on a legal
backward-`goto` loop — declaration order is not execution order. It now errors only when the step does
not exist, and warns when it exists but is declared later.

### BY DESIGN: only a file whose first key is `arazzo` is recognised (decided 2026-09-17, not a gap)

The spec requires the field but not its position — v1.1.0 §5.8.1.1: *"The `arazzo` field MUST be used by
tooling to interpret the Arazzo Description"*, and nothing in §5.2 (Format) constrains key order. The
extension's detection ([util/specDetection.ts](arazzo-designer-extension/src/util/specDetection.ts))
reads only the first meaningful line: a deliberate trade from July that avoids false positives from a
stray `arazzo:` deeper in a file (inside a description, say).

So a valid document such as `info:` followed by `arazzo: 1.1.0`, if its file name also lacks
`.arazzo.`/`-arazzo.`, gets no Arazzo language, no language server and no play button — and since
`bug_fixes_1` the server start refuses it as well (its old first-10-lines check used to accept it). Rare
in practice: generators and hand-written documents put `arazzo` first.

**Decision: keep it.** Reviewed and accepted on 2026-09-17 — `arazzo` comes first in practice, so a file
that does otherwise not being recognised is acceptable. Recorded here so it is not re-opened as a bug.

### GAP: the LSP maps line numbers for YAML keys only, not JSON

`Parser.extractLineNumbers` finds an element's line with regexes shaped for YAML — `workflowId:`,
`stepId:`, and (added in Phase 11) `name:` inside the `sourceDescriptions:` block. An Arazzo document
may equally be JSON, where the same keys are written `"workflowId":`, and none of the patterns match a
quoted key.

The consequence is mild but real: in a JSON Arazzo file every diagnostic that anchors to a
workflow, step or source description falls back to `Line: 0` and the marker lands at the top of the
file instead of on the offending element. Nothing is mis-reported — only mis-placed. The document
still parses, because `yaml.Unmarshal` accepts JSON (YAML is a superset); it is purely the line-number
side that is YAML-shaped.

Raised by a review of the Phase 11 source-description line mapping and **declined there deliberately**:
the new `name:` pattern has exactly the same limitation as the pre-existing `workflowId:`/`stepId:`
ones, so it introduced no new gap, and fixing only the newest of the three would have left the feature
inconsistent. It belongs here, as one change covering all three patterns at once.

**Fix:** widen each pattern to accept an optionally-quoted key (`"?workflowId"?\s*:`), do the same for
the `sourceDescriptions:` block start and the top-level-key terminator, and add a JSON fixture
asserting the mapped lines. Worth pairing with the separate observation that the other
sourceDescription diagnostics still pass `Line: 0` even in YAML and could now use
`SourceDescription.LineNumber`.

### GAP: `type: arazzo` source descriptions (external Arazzo documents) are not executable
**Pre-existing since v1.0.1 — NOT a v1.1.0 item.** Recorded here so it isn't lost; tackle at the very
end alongside the final XPath push and the server-stop bug (do not weave it into the phases).

**Current behavior:**
- `loader.LoadSourceDescriptions` loads/parses *any* source (including `type: arazzo`) into the sources
  map, and Phase 5 can now READ `$sourceDescriptions.<name>.<workflowId>` as a *value* (returns the
  external workflow object — see `findWorkflowIDInSpec`).
- BUT the runner only ever **executes local** workflows: `executeDependencies` explicitly skips
  `$sourceDescriptions.*` deps (`runner.go` ~line 476), and step `workflowId` / `goto` / `dependsOn`
  in the cross-document form are never actually invoked.

**Missing:** invoking a workflow defined in an *external* Arazzo source — i.e. a step `workflowId`
(or `operationId`) / `goto` / `dependsOn` pointing at
`$sourceDescriptions.<name>.<workflowId>[.steps.<stepId>]` should load that external document's
workflow and execute it, threading inputs/outputs across documents. This also covers the deep
§5.5.2 external-Arazzo-document identity matching already flagged as deferred in Phase 3.

**Scope when done:** resolve external workflow references; execute them via a sub-runner over the
loaded external Arazzo doc; map inputs → external workflow inputs and collect its outputs back;
guard against cycles across documents. (The LSP already validates the external `dependsOn` form, so
that side needs no change.)

### GAP: a failure handled by a goto still fails the run, unless the handler ends it (found 2026-12-07)
**Pre-existing runner behaviour, not fixed.** When a step fails and its `onFailure` goto sends the run to a
handler step that succeeds, the run's final status depends on **how** it finishes:
- the handler ends the workflow with an `end` action → **complete**;
- the run simply reaches the last step → **error**, carrying the first failed step's message. The final
  status loop in [runner.go](../../arazzo-designer-cli/internal/runner/runner.go) marks the run failed if
  **any** step failed, handled or not.

This is why `go-runner-test/toolshop/02-goto-and-end-actions` `goto_on_failure` and
`03-retry-action` `retry_then_goto_fallback` fail on both the old and new runner, while user examples 04
and 05 pass (their handler steps end with `end`). **To decide:** whether a failure that an `onFailure`
action handled should still fail the run. The spec does not say. Changing it changes reported results,
so it needs a deliberate decision. Until then, the docs should tell authors to finish a recovery path with
`end`.

### GAP: the runner ignores a retry action's `stepId` / `workflowId` (found 2026-12-16)
The spec's Failure Action Object lets a `retry` name a `stepId` or `workflowId` to transfer to. The
runner always re-runs the **current** step (`runner.go`, `ActionTypeRetry`: `continue`), so the target is
never reached. The graph draws a Retry node for it but no path into the target, and the editor's
never-runs check follows the runner. If the runner learns retry targets, update `checkUnreachableSteps`
and the graph together.

### GAP: the runner does not resolve reusable actions (found 2026-12-14)
`onSuccess` / `onFailure` entries written as `reference: $components.successActions.<name>` (or
`failureActions`) are **never taken** by the runner: [action_handler.go](../../arazzo-designer-cli/internal/runner/executor/action_handler.go)
reads the raw entry, whose `type` is empty. The graph and the editor resolve them through `components`
as the spec intends, so for such a workflow they can show a path the run will not take. **Fix:** resolve
the reference in `handleSuccess` / `handleFailureInternal` before reading `type` and `criteria`.

### GAP: a goto naming both a step and a workflow is read differently (found 2026-12-14)
The spec makes `stepId` and `workflowId` mutually exclusive on an action, and the editor already reports
it as an error. The runner takes the **workflow** ([action_handler.go](../../arazzo-designer-cli/internal/runner/executor/action_handler.go)
checks `workflowId` first), while the graph draws the **step**. Low priority, since the document is
invalid, but if the runner keeps accepting it, the graph should match.

### NOTE: a `regex` criterion on an object context matches Go's text form, not JSON (2026-12-07)
After the regex fix (Team review §4), a context that resolves to an object or array is turned into text
with Go's `%v`, giving `map[id:… name:…]`, not JSON. A pattern written against the JSON text of a whole
body, such as one expecting quotes or `:` without a space, will not match. Kept as it was, for
compatibility. The documentation should advise matching a single value through a JSON Pointer context
(`$response.body#/slug`) rather than a whole body.

### Packaging notes (2026-12-14)
- `build-lsp.js` and `build-cli.js` delete the old binaries before building. If the Extension
  Development Host has the Windows `.exe` open, the build fails with `EPERM` **after** the macOS and Linux
  binaries are already gone. Close the Extension Development Host before rebuilding. Making the script
  build into a temporary folder and swap at the end would remove the trap.
- The VSIX packs about 29.6 MB of demo GIFs that no install needs (Team review §6).
- `go-runner-test/toolshop/01-basic-sequential` `shopping_cart_flow` gets a 404 from the live Toolshop
  API, the same on the old and new runner, so the public API has most likely changed.

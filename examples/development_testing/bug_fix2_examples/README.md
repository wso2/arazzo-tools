# bug_fixes2 — reproducing issues #45–#51

Temporary folder for the `bug_fixes2` branch. One file per reported issue, each one runnable from the
**Run button in the visualizer**, so the bug shows up in the workflow's own outputs — no need to read
terminal logs. Delete the folder when the fixes are merged.

Every example calls **httpbin.org**, a public echo service that replies with what it actually
received. That is the trick: the output you read *is* what went on the wire. **Internet required.**

Everything below was run on `bug_fixes2` at the current code, and the "what you see today" values are
copied from those runs.

## How to run one

1. Open the `.arazzo.yaml` file in VS Code (Extension Development Host).
2. Open the visualizer, pick the workflow, press **Run**.
3. For `01`, type the input value when prompted — the other files need no input.
4. Read the **outputs** on the finished run.

No rebuild is needed to see the bugs: they are all in today's code. **After each fix, rebuild the CLI
the extension uses**, or you will still be running the old binary:

```bash
pnpm --dir extensions/arazzo-visualizer/arazzo-designer-extension run build-cli
```

---

## 01 — path parameters are not URL-encoded (#48)

**File:** `01-path-encoding.arazzo.yaml` · **Workflow:** `pathEncoding` · **Input:** `productId`

Run it three times, changing `productId`:

| `productId` | `urlTheServerSaw` | `landedOnCookies` | |
|---|---|---|---|
| `plain-123` | `https://httpbin.org/anything/plain-123` | blank | fine |
| `a/b` | `https://httpbin.org/anything/a/b` | blank | **bug** — one id became two path segments |
| `../cookies` | blank | `{}` | **bug** — the request hit a *different endpoint*, and still passed |

The third row is the one to look at. `landedOnCookies` only has a value when the response came from
`/cookies` instead of `/anything`, so a value there means the id walked up a level and the workflow
never noticed. The run still reports success.

**After the fix** (verified 2026-12-03, ✅ #48 is fixed on this branch):

| `productId` | result |
|---|---|
| `plain-123` | unchanged |
| `a/b` | `urlTheServerSaw` = `https://httpbin.org/anything/a%2Fb` — one segment |
| `../cookies` | the run **fails with 404** — the request goes to `/anything/..%2Fcookies` |

**That 404 is not "no such product".** `/anything` is an echo endpoint: it accepts any id and reflects
it back, so `asdfdjf` returns 200 and so does `a%2Fb`. The 404 is httpbin's own traversal guard, which
refuses a segment starting with `..` even when the slash is encoded — `..%2Fasdfdjf` is 404 too, while
`dots..inside` is 200.

What matters is that the runner now sends the id as **one literal segment** and lets the server decide,
instead of rewriting the path. Before the fix the same input reached `/cookies` and returned 200 with
another endpoint's data. The cleanest proof of the fix is the `a/b` row: echoed back as `a%2Fb`.

---

## 02 — cookie values are silently corrupted (#49)

**File:** `02-cookie-corruption.arazzo.yaml` · **Workflow:** `cookieCorruption`

Press Run and read `cookieTheServerSaw`.

| sent | received today |
|---|---|
| `abc;def=xyz` | `abcdef=xyz` |

The `;` and everything around it is gone, the step passes, and nothing reports a problem. The only
trace is a line in the Arazzo server's terminal: `net/http: invalid byte ';' in Cookie.Value;
dropping invalid bytes`.

**After the fix** (✅ #49, verified 2026-12-03): nothing is lost — the bytes a Cookie header cannot
carry are percent-encoded rather than deleted.

| input `cookieValue` | server sees |
|---|---|
| `abc;def=xyz` | `abc%3Bdef=xyz` |
| `héllo` | `h%C3%A9llo` |
| `plain123` | `plain123` — legal values untouched |

The output shows the encoded text because httpbin echoes the header without decoding it. That is the
trade: the value now survives, and a server that percent-decodes its cookies gets back exactly what
was written. Before, the characters were gone for good. Space and comma are left alone — Go already
quotes those, which loses nothing.

---

## 03 — nested values in a form body (#50)

**File:** `03-form-nested.arazzo.yaml` · **Workflow:** `formNested`

Press Run and read the three outputs — these are the form fields httpbin parsed.

| output | sent | today |
|---|---|---|
| `fieldA` | `"1"` | `1` ✅ |
| `fieldB_object` | `{"c": 2}` | `map[c:2]` ❌ Go's map printed as text |
| `fieldD_array` | `[1, 2]` | `[1 2]` ❌ Go's slice printed as text |

**After the fix** (✅ #50, verified 2026-12-03): the step **fails before sending anything**:

```
error_class: document_invalid
error:       form field "b" holds an object, which a form-encoded body cannot carry
             (content type "application/x-www-form-urlencoded"): send the body as JSON, or
             write the field as a single value
```

A form body cannot hold an object, so the runner refuses rather than inventing an encoding the server
never agreed to. Send it as JSON (example 05) or flatten the field yourself.

---

## 04 — a null in a form body (#51)

**File:** `04-form-null.arazzo.yaml` · **Workflow:** `formNull`

| output | sent | today |
|---|---|---|
| `fieldA_true` | `true` | `true` ✅ |
| `fieldB_false` | `false` | `false` ✅ |
| `fieldC_null` | `null` | `<nil>` ❌ Go's nil printed as text |
| `fieldD_zero` | `0` | `0` ✅ |

**After the fix** (✅ #51, verified 2026-12-03): `fieldC_null` comes back **empty** — the field is sent
as `c=`, present but blank, as a browser submits an empty input. To send no field at all, leave the
key out of the payload.

Same line of code as 03, so one fix covered both.

---

## 05 — control: the same payload as JSON (not a bug)

**File:** `05-form-same-as-json.arazzo.yaml` · **Workflow:** `jsonControl`

| output | today |
|---|---|
| `nestedObject` | `{"c": 2}` ✅ intact |
| `arrayField` | `[1, 2]` ✅ intact |
| `nullField` | blank — a real null, which is exactly the contrast with `<nil>` in 04 |

This proves the payload is fine and only the form branch is broken. **This file must produce the same
output after the fix** — if it changes, the fix went too far.

---

## 06 — the JSON pointer `/` (#46)

**File:** `06-json-pointer-root.arazzo.yaml` · **Workflow:** `pointerRoot`

| output | today | should be |
|---|---|---|
| `pointerSlash` | the **entire** response body | blank — the body has no `""` member |
| `pointerUrl` | `https://httpbin.org/anything` | unchanged |

RFC 6901: `""` is the whole document, `/` is the member *named* by the empty string.

**After the fix** (✅ #46, verified 2026-12-03): `pointerSlash` comes back blank, because httpbin's
response has no `""` member; `pointerUrl` is unchanged.

**Deliberately not changed:** a pointer missing its leading `/` (`data/0/id`) is invalid per the RFC
but still accepted, read as though it had one. Rejecting it would make such a document silently
return nothing — the opposite of what this branch is for.

---

## 07 — a YAML file named `*.arazzo` (#47)

**Folder:** `07-extension-detection/` — two files with **identical content**, different names.

Run both from `arazzo-designer-cli/` (and, since the fix, `workflow.arazzo` also opens properly in
VS Code with a Run button):

```bash
go run ./test_runner ../examples/development_testing/bug_fix2_examples/07-extension-detection/workflow.arazzo loadsFine
```
```bash
go run ./test_runner ../examples/development_testing/bug_fix2_examples/07-extension-detection/workflow.arazzo.yaml loadsFine
```

| file | before | after |
|---|---|---|
| `workflow.arazzo` | `failed to parse JSON arazzo file: invalid character '#'` | ✅ runs fine |
| `workflow.arazzo.yaml` | runs fine | runs fine |

**After the fix** (✅ #47, verified 2026-12-03): a known extension still decides outright
(`.yaml`/`.yml` → YAML, `.json` → JSON); anything else — `*.arazzo`, or no extension at all — is
decided by the first meaningful character, so a `.arazzo` file holding JSON works too. The same rule
now applies to source descriptions, so a spec named `catalog.openapi` loads as well.

VS Code also recognises `*.arazzo` now, so such a file gets highlighting, the language server and a
Run button — previously the extension did not even activate for it.

---

## #45 — not reproducible by clicking

The MCP Playground's `openMcpPlayground` has **no caller** anywhere in the extension, and
"playground" appears nowhere else in `src/` or `package.json`. The panel cannot be opened from the UI,
so the bug is real in code but unreachable in the product.

Decide first whether the playground is a live feature or dead code. If it's live, wire up a command to
open it; if it's dead, #45 is lower priority than its severity suggests.

---

## Quick checklist

| run | watch | today |
|---|---|---|
| `01` with `a/b` | `urlTheServerSaw` | ✅ fixed — now `.../anything/a%2Fb` |
| `01` with `../cookies` | status | ✅ fixed — now a 404 instead of a wrong endpoint |
| `02` | `cookieTheServerSaw` | ✅ fixed — now `abc%3Bdef=xyz`, nothing lost |
| `03` | status | ✅ fixed — fails with `document_invalid`, naming field `b` |
| `04` | `fieldC_null` | ✅ fixed — now empty (`c=`) |
| `05` | all | correct — must stay correct |
| `06` | `pointerSlash` | ✅ fixed — now blank, not the whole body |
| `07` terminal | `workflow.arazzo` | ✅ fixed — loads like the `.yaml` twin |

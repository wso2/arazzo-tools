# Change Log

All notable changes to the "arazzo-visualizer" extension will be documented in this file.

## 0.4.0

### Added
- **Arazzo 1.1.0 support**: Validate, visualize and run Arazzo 1.1.0 documents. Arazzo 1.0.x documents keep working unchanged.
- **AsyncAPI steps**: Steps can target an AsyncAPI document through `channelPath` with `action`, `operationId` or `operationPath`
  - `send` publishes a message and `receive` waits for one, with a `timeout` and `$message` in success criteria and outputs
  - Runs against real MQTT (`mqtt`, `mqtts`) and WebSocket (`ws`, `wss`) brokers taken from the AsyncAPI document's `servers`, or a built-in in-memory broker when none are declared
  - **Correlation IDs**: a receive picks the matching message, reading the ID from the location the AsyncAPI document declares
  - **Message formats**: JSON and plain text, chosen from the step's `requestBody.contentType`, then the message's `contentType`, then the document's `defaultContentType`
- **Step dependencies**: A step's `dependsOn` makes it run only after the named steps, in its own or another workflow, have succeeded. Circular step and workflow dependencies are detected.
- **Selector Objects**: Pick values with JSON Pointer or JSONPath in outputs, parameter values and payload replacements. Replacements can target JSONPath as well as JSON Pointer.
- **New runtime expressions**: `$self`, `$message`, `$sourceDescriptions.<name>.<ref>` and `$components`, plus `&&`, `||`, `!` and parentheses in success criteria.
- **`$self`**: A document's `$self` sets the location that relative source URLs are resolved against.
- **Editor**:
  - Validation, completion, hover and Go to Definition for the 1.1.0 fields, including AsyncAPI channels and operations
  - Warnings for unknown fields, a receive without a `correlationId`, a message with no declared content type (sent as JSON), a step that depends on a step of a workflow missing from its workflow's `dependsOn`, and a step that can never run
  - A note on an AsyncAPI source with no `servers`, which runs on the in-memory broker, and a note on where the run goes when none of a step's success actions match
- **Visualizer**:
  - An OpenAPI, AsyncAPI or Arazzo icon on each step, and the AsyncAPI details (channel, action, correlation ID, timeout) in the properties panel
  - Hovering a step highlights the steps it depends on. A step that never ran because a dependency failed has a dashed red border.
  - The Start node's properties list the workflow's `dependsOn`. Each listed workflow, and the workflow a nested step calls, is a button that opens it.
  - A **View traces** button on the canvas opens the Arazzo Trace Server output
  - When none of a step's success actions match, the diagram shows the step the run moves on to, as an "otherwise" branch
  - A goto to another workflow shows as a node for that workflow, with a button that opens it
- **Error classes**: Every failure reported by the runner and to Copilot carries a class such as `criteria_unmet`, `receive_timeout` or `dependency_unmet`, and workflow descriptions report async steps and dependencies.

### Changed
- The server's terminal is now named **Arazzo Server**.
- A nested workflow's trace spans now join the parent workflow's trace.
- **Arazzo: Open Arazzo Overview** is now the one command that opens the Overview, from the Command Palette, the editor toolbar and the workflow view's Home button. It replaces *Arazzo: Visualize Arazzo Workflow* and *ArazzoDesigner: Open Arazzo Visualizer*.
- The visualizer now redraws when the file changes on disk, so edits made by another tool, such as an AI assistant, show up straight away. It used to redraw only when the file was saved in VS Code.
- After the file changes on disk, **Try with curl** and **Try with AI** ask to restart the server before running, as they already did after a save in VS Code.

### Fixed
- `regex` success criteria now test the value their `context` points at, not the whole response.
- A run that gives up after its retries now reports which step failed and why.
- Path parameters are URL-encoded, and cookie values with `;` or non-ASCII characters are no longer corrupted.
- Form bodies with a nested object or array fail with a clear error instead of sending unreadable text, and a `null` form value is sent empty.
- A YAML file named `*.arazzo` is no longer read as JSON.
- The JSON Pointer `/` now refers to the empty-string key, as RFC 6901 specifies.
- An MQTT connection that reconnects keeps receiving messages.
- The labels on a condition's branches in the diagram now name the right action.
- A goto to another workflow no longer shows as a missing step in the diagram.

## 0.3.1

### Fixed
- **Operation resolution**: Fixed runner support for Arazzo operation references scoped through source descriptions.
  - `operationPath` now supports expressions such as `{$sourceDescriptions.<name>.url}#/paths/...`
  - `operationPath` can resolve path-item pointers without an explicit HTTP method when the path has a single operation
  - `operationId` now supports qualified references such as `$sourceDescriptions.<name>.<operationId>`

## 0.3.0

### Added
- **Try with curl**: Added a standard execution mode for running workflows directly in the terminal
  - Workflow-level CodeLens and visualizer webview button to execute workflows via curl
  - Performance animations in the diagram synchronized with terminal execution
- **Advanced Copilot Capabilities**: Enhanced AI integration to control the running environment
  - Copilot can now start the Arazzo server, execute specific workflows, and manage security settings such as disabling TLS certification validation.
- **Automatic TLS Error Handling**: Added smart detection for certificate validation failures
  - Detection of "certificate signed by unknown authority" errors in the runner
  - One-click shortcut to disable TLS validation and retry the workflow
  - Manual toggle available in VS Code settings under `Arazzo Visualizer > Disable TLSCertification Validation`
- **Workflow Input Configuration**: Added a dedicated panel for managing workflow input parameters
  - Inline validation for required fields
  - Visual feedback and hover descriptions for configuration errors
- **Server Control**: Added a central stop button in the editor toolbar to shut down the runner engine

## 0.2.0

### Added
- **Built-in Workflow Runner**: Added support for running Arazzo workflows directly from VS Code without installing a separate runner
  - Execute workflows from the visualizer or workflow CodeLens actions
  - Packaged runner binaries with extension build support
  - Automatic Arazzo server startup for the active workflow file
- **GitHub Copilot Workflow Execution**: Added a **Try with AI** experience for running workflows through Copilot
  - Workflow-level CodeLens actions for Try and Retry
  - Visualizer Try action that opens the selected workflow and starts the execution flow
  - MCP configuration support for connecting the active Arazzo workflow to Copilot
- **Execution Logs and Tracing**: Added workflow execution observability in the visualizer
  - Live execution status for workflow, step, retry, HTTP, and nested workflow spans
  - Logs tab with grouped execution runs, request/response details, failures, and raw trace data
  - Node and path highlighting for successful, failed, retry, goto, condition, and nested workflow execution paths

## 0.1.0

### Added
- **Language Server Protocol (LSP) Integration**: Integrated Go-based Arazzo Language Server for procode features
  - Real-time validation with detailed diagnostics
  - Context-aware code completion (triggered by `:`, `-`, `$`, `.`, `/`, `#`)
  - Code Lens actions: Visualize and Open Visualizer buttons appear above workflows
  - Full YAML and JSON support with automatic format detection
- **Arazzo File Support**: Added comprehensive support for `.arazzo.yaml`, `.arazzo.yml`, and `.arazzo.json` files
  - File type associations and language IDs
  - Syntax highlighting via TextMate grammar
  - Activation on Arazzo files
- **New Commands**:
  - `arazzo.visualize` - Visualize workflow from Code Lens
  - `arazzo.openDesigner` - Open visual visualizer from Code Lens
  - `ArazzoDesigner.createArazzoFile` - Create new Arazzo workflow file with template
- **File Detection**:
  - Detects both OpenAPI and Arazzo files
  - Context variables for UI state management (`isFileArazzo`, `isViewArazzo`)
- **Language Server Logging**: View detailed LSP logs in Output panel ("Arazzo Language Server")
- **Custom File Icons**: Added custom icon theme for Arazzo files
  - Displays a unique green workflow icon for `.arazzo.yaml`, `.arazzo.yml`, and `.arazzo.json` files
  - User-selectable icon theme: "Arazzo File Icons"
  - Works alongside existing icon themes



# Arazzo Visualizer for VS Code

Arazzo Visualizer helps you understand, edit, and run [Arazzo Specification](https://www.openapis.org/arazzo-specification) workflows directly inside VS Code.

It turns Arazzo files into interactive diagrams, keeps the diagram in sync with your code, and includes a built-in runner engine so you can try workflows against real APIs without leaving the editor.

Now with **Arazzo 1.1.0** support, your workflows can do more than call REST APIs. They can send and receive messages over MQTT and WebSocket, wait for other steps to finish, and mix both kinds of steps in one flow.

## Who Is It For

- **API developers** who chain several API calls into one flow and want to see it work.
- **Testers** who check complete user journeys, not just single endpoints.
- **Teams building event-driven systems** that talk over message brokers.
- **Anyone documenting API flows** who wants a diagram instead of a wall of YAML.

## Quick Start

1. Install the extension from the VS Code Marketplace.
2. Open an Arazzo file, such as `.arazzo.yaml`, `.arazzo.yml`, or `.arazzo.json`.
3. Click the **Arazzo Overview** icon in the editor toolbar, or open the Command Palette (`Ctrl+Shift+P` / `Cmd+Shift+P`) and run **ArazzoDesigner: Open Arazzo Visualizer**.

The visualizer opens beside your file and updates as you edit.

## Main Features

### Visualize Workflows

Read complex API flows as a clear diagram instead of scanning long YAML or JSON files.

- **See the full flow:** View workflows, steps, decisions, and connections in one place.
- **Know each step at a glance:** An icon on every step tells you if it calls a REST API, sends or receives a message, or runs another workflow.
- **Focus on one workflow:** Open a specific workflow when you want a closer look.
- **Inspect details:** Select a step to understand the request, response, inputs, outputs, and success checks.
- **Follow dependencies:** Hover over a step to light up the steps it waits for. Click the Start node to see which workflows run first, and click any of them to open it.
- **Stay in sync:** Update the file and the diagram refreshes automatically.

### CodeLens and Quick Actions

The extension adds helpful actions above workflow definitions.

- **Visualize:** Open the selected workflow in the visualizer.
- **▶ Try with curl:** Execute the workflow directly from the editor and see the result in a terminal. If the workflow has input fields, a panel opens so you can fill them in before running.
- **▶ Try with AI:** Hand the workflow off to GitHub Copilot and run it through a natural language conversation.

### GitHub Copilot Support

Arazzo Visualizer works with GitHub Copilot so you can create, change, and run workflows using plain English.

Starting from scratch? Open Copilot Chat and ask for the workflow you need:

> "Create a sample Arazzo file named toolshop.arazzo.yaml with 3 steps using the Toolshop OpenAPI specification below to list all products and create a cart:
>  https://api.practicesoftwaretesting.com/docs"

Editing an existing file? Ask Copilot for a change:

> "Add a retry step if the tool list fetch fails."

> "Add success criteria to the 'create cart' step to check that the status code is 200."

After you save, the visualizer updates to match the latest file.

Copilot can also control the runner engine for you. Ask it to start the server, run a specific workflow, or turn off TLS validation when working with self-signed certificates:

> "Start the Arazzo server for this file."

> "Run the create-cart workflow."

> "Disable TLS validation and try again."

![Create a workflow with Copilot](https://raw.githubusercontent.com/wso2/arazzo-tools/main/extensions/arazzo-visualizer/arazzo-designer-extension/assets/v4_copilot_demo.gif)

### Run Workflows

The visualizer shows how a workflow is designed. The built-in **Runner Engine** helps you prove that the workflow actually works.

Use it to execute an Arazzo workflow from VS Code and see how each API call behaves in a real run. This makes the extension useful not only for reading workflows, but also for testing, validating, and improving them as you build.

- **Run real API sequences:** Execute workflow steps in the order defined by your Arazzo file.
- **Validate each step:** Check responses, status codes, success criteria, and output values as the workflow runs.
- **Pass data between steps:** Use values returned by one API call in later steps, just like the workflow describes.
- **Wait for what matters:** Use `dependsOn` to make a step wait until other steps succeed, even steps in another workflow. If a step can't run because something it depends on failed, the diagram marks it with a dashed red border.
- **Start from anywhere:** Run a workflow from the visualizer, or via CodeLens actions above each workflow.
- **Use Copilot as the entry point:** Ask Copilot to run a workflow in plain English, such as `List all available products in the tool shop and create a cart`.
- **Review what happened:** Use the execution logs and trace details to understand failures, slow steps, and unexpected results.
- **No separate setup:** The runner is packaged with the extension, so you do not need to install another tool to try a workflow.

![Run a workflow and check the logs](https://raw.githubusercontent.com/wso2/arazzo-tools/main/extensions/arazzo-visualizer/arazzo-designer-extension/assets/v4_run_demo.gif)

### Event-Driven Workflows

Not every API answers a request. Some publish messages and wait for replies. With AsyncAPI support, your workflows can handle both.

- **Send and receive messages:** Add steps that publish to a channel or wait for a message, right next to your REST calls.
- **Use a real broker:** Connect to MQTT and WebSocket brokers. The extension reads the broker address from your AsyncAPI document.
- **Or skip the broker:** No broker yet? Leave the servers out of your AsyncAPI document and the built-in broker runs the workflow for you.
- **Get the right message:** When several messages wait on one channel, a correlation ID picks the one that belongs to your run.
- **Send the right format:** Messages go out as JSON or plain text. The extension takes the format from your step or your AsyncAPI document.

Kafka and brokers that need a username and password aren't supported yet.

### Try with curl

For a direct, terminal-based run (without Copilot), use the **▶ Try with curl** action. It is available both as a CodeLens above each workflow in the editor and as a button in the visualizer diagram.

When you click it, the extension builds the curl request for you, displays the response in a terminal, and animates the execution path live in the diagram. If the workflow has input fields, the input configuration panel provides a way to review and fill them in before the run starts.

- **Configure inputs:** Required fields are clearly marked. The panel prevents you from running with missing values and provides visual feedback to show exactly which fields still need attention.
- **Server control:** A stop button is available in the editor toolbar while the server is running, so you can shut it down at any time without leaving the editor.

**Self-signed certificates:** Testing against a local or staging server with a self-signed certificate? The first run fails with a certificate error, and the extension tells you why. Click **Go to Settings**, turn on **Disable TLS Certification Validation**, and click **Restart Server** when asked. Run the workflow again and it goes through. You can also ask Copilot: *"Disable TLS validation and try again."* Only do this for servers you trust, and turn the setting back off when you're done.

![Fix a TLS certificate error](https://raw.githubusercontent.com/wso2/arazzo-tools/main/extensions/arazzo-visualizer/arazzo-designer-extension/assets/v4_tls_demo.gif)

### Execution Logs

When a workflow runs, the extension shows what happened step by step.

- **Live progress:** Watch the workflow as it runs.
- **Clear results:** See which steps passed, which failed, and why. Every failure tells you what went wrong, like a check that didn't pass or a message that never arrived.
- **Trace details:** Review timing and request flow information when you need to troubleshoot a slow or failing workflow.
- **All traces in one place:** Click **View traces** on the diagram to open the full trace output.

### Smart Editing Support

The extension also improves the normal editing experience for Arazzo files.

- **Syntax highlighting** for Arazzo keywords and runtime expressions like `$statusCode` and `$response.body`
- **Suggestions** for valid fields and values while you type
- **Validation** for missing fields, invalid references, and structure issues
- **Early warnings** for mistakes that would only show up in a run, like a misspelled field, a dependency that can never be met, or a message with no format
- **Go to definition:** `Ctrl+Click` an operation or channel to jump straight to it in your OpenAPI or AsyncAPI file. Hover over it to see what it points to.
- **File recognition** for `.arazzo.yaml`, `.arazzo.yml`, `.arazzo.json`, and matching `-arazzo` file names

## Try the Examples

Want to see a feature in action? Try our [ready-to-run examples](https://github.com/wso2/arazzo-tools/tree/main/examples/user_examples).
Open one, click **▶ Try with curl**, and watch it run. 

## About Arazzo

The [Arazzo Specification](https://spec.openapis.org/arazzo/latest.html) is an OpenAPI Initiative standard for describing API workflows. It is useful when you need to show or test how several API calls work together. Version 1.1.0 adds AsyncAPI, so a workflow can include event-driven steps too.

This extension supports Arazzo 1.0.x and 1.1.0.

Common use cases include:

- Documenting multi-step API flows
- Testing end-to-end API journeys
- Describing real user or system workflows
- Connecting REST APIs with event-driven services
- Supporting SDK, code generation, and compliance automation

## Resources

- [Arazzo Specification v1.1.0](https://spec.openapis.org/arazzo/latest.html)
- [Arazzo GitHub Repository](https://github.com/OAI/Arazzo-Specification)
- [AsyncAPI Specification](https://www.asyncapi.com/docs/reference/specification/v3.0.0)
- [OpenAPI Initiative](https://www.openapis.org/)
- [Ready-to-run examples](https://github.com/wso2/arazzo-tools/tree/main/examples/user_examples)

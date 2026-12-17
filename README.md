# Arazzo Tools

Tools for the OpenAPI Initiative's [Arazzo Specification](https://spec.openapis.org/arazzo/latest.html). Design, see, and run multi-step API workflows, from REST calls to event-driven messaging, right in VS Code or from the command line.

![Run a workflow and check the logs](extensions/arazzo-visualizer/arazzo-designer-extension/assets/v4_run_demo.gif)

## What's in This Repo

| Tool | What it does | Where |
|---|---|---|
| **Arazzo Visualizer** | A VS Code extension that turns Arazzo files into interactive diagrams, checks them as you type, and runs them against real APIs | [VS Code Marketplace](https://marketplace.visualstudio.com/items?itemName=WSO2.arazzo-visualizer) · [features](extensions/arazzo-visualizer/arazzo-designer-extension/README.md) |
| **Arazzo runner** | A command-line tool that runs workflows and serves them to AI assistants over MCP | [`arazzo-designer-cli`](arazzo-designer-cli) |
| **Language server** | Validation, suggestions, and Go to Definition for Arazzo files, used by the extension | [`arazzo-designer-lsp`](extensions/arazzo-visualizer/arazzo-designer-lsp) |
| **Examples** | Ready-to-run workflows, one feature each | [`examples/user_examples`](examples/user_examples) |

## Get Started

1. Install **Arazzo Visualizer** from the [VS Code Marketplace](https://marketplace.visualstudio.com/items?itemName=WSO2.arazzo-visualizer).
2. Open one of the [examples](examples/user_examples), or your own `.arazzo.yaml` file.
3. Click the **Open Arazzo Overview** icon in the editor toolbar to see the workflow as a diagram.
4. Start the Arazzo server and click **▶ Try with curl** to run it.

The [extension README](extensions/arazzo-visualizer/arazzo-designer-extension/README.md) covers every feature, from AI support to event-driven workflows.

## Run Workflows from the Command Line

You don't need VS Code to run a workflow. Build the runner and point it at an Arazzo file (on Windows, name the binary `arazzo-designer-cli.exe`):

```sh
cd arazzo-designer-cli
go build -o arazzo-designer-cli ./cmd
./arazzo-designer-cli serve -f ../examples/user_examples/01-rest-basics.arazzo.yaml
```

Then run a workflow by its id:

```sh
curl -X POST http://localhost:8080/run/browseCatalog \
  -H "Content-Type: application/json" \
  -d '{"inputs": {"searchTerm": "pliers"}}'
```

The same server also speaks MCP at `http://localhost:8080/mcp`, so an AI assistant can list and run your workflows as tools.

| Option | What it does |
|---|---|
| `-f` | The Arazzo file to serve (required) |
| `-p` | The port to listen on (default `8080`) |
| `--disable-tls` | Accept self-signed certificates, for development servers only |
| `--otlp-endpoint` | Send traces to an OTLP backend such as Jaeger, for example `http://localhost:4318` (see the [Jaeger guide](arazzo-designer-cli/using_jaeger.md)) |
| `--bearer-token`, `--api-key` | Add authentication to every API call |

## Supported Versions

Arazzo 1.0.x and 1.1.0, including AsyncAPI steps. See the [changelog](extensions/arazzo-visualizer/arazzo-designer-extension/CHANGELOG.md) for what's new.

## Contributing

To build and debug the tools yourself, follow the [development setup guide](development_setup.md). Please use the [issue](issue_template.md) and [pull request](pull_request_template.md) templates.

## License

[Apache License 2.0](LICENSE)

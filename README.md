# Go-Xmind

Analyzes a Go project and writes a **call graph** as OPML for import into [XMind](https://www.xmind.net/).

The tool itself uses only the **Go standard library** (and the `go` command to list packages). Dependencies of the target project do not need to be downloaded for analysis to work.

## Project layout

```
Go-Xmind/
├── main.go       # CLI entrypoint
├── libs/         # analysis and OPML generation
│   └── …
├── go.mod
└── README.md
```

## What it does

- Discovers packages with `go list ./...` and parses source files
- Builds a static call graph starting from `main.main()` and `init()` in the primary `main` package
- Expands **your module’s** functions recursively
- Lists calls to the **standard library** and **third-party packages** as leaf nodes
- Uses **short import names** in labels (e.g. `fmt.Println()`, `proto.Marshal()`), never full paths like `github.com/.../proto.Marshal()`
- Detects CLI-style command handlers registered via `Command{Run: …}` literals and `cmd.Run = handler` assignments (when the project uses that pattern)
- Writes **`{project-name}-callgraph.opml`** into the **analyzed project’s root** (`project-name` is the last segment of the module path from `go.mod`, or the folder name if there is no module)

## Requirements

- Go 1.21+
- `go` on your `PATH`

## Build

```bash
go build -o Go-Xmind .
```

Windows:

```powershell
go build -o Go-Xmind.exe .
```

## Usage

```bash
Go-Xmind /path/to/go/project
```

Examples:

```bash
Go-Xmind ./my-app
# creates ./my-app/my-app-callgraph.opml

Go-Xmind C:\projects\xray-core
# creates C:\projects\xray-core\xray-core-callgraph.opml
```

## Open in XMind

1. Run the tool on your project.
2. In XMind: **File → Import**, or drag the `.opml` file onto the canvas.
3. Open the generated `{name}-callgraph.opml` file.

Each node is one function. Children are functions it calls:

- **Same module** — nested further when the callee is defined in your project
- **Stdlib / external** — shown as leaves (not expanded into their source)

## Example output

```xml
<outline text="main.main()">
  <outline text="getArgsV4Compatible()"/>
  <outline text="flag.Parse()"/>
  <outline text="base.Execute()">
    <outline text="executeRun()">
      <outline text="fmt.Println()"/>
      <outline text="startXray()">
        <outline text="core.LoadConfig()"/>
        <outline text="os.Exit()"/>
      </outline>
    </outline>
  </outline>
</outline>
```

## Limitations

- **Static analysis** — calls through interfaces, reflection, or plugins may be missing unless wired through a detected `Run` handler
- **External code** — third-party and stdlib calls appear as leaves only; their internals are not analyzed
- **Reachability** — only functions reachable from `main` / `init` (and linked command handlers) are included; uncalled project functions are omitted

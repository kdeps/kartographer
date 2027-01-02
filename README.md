# kartographer

Kartographer makes a map of your code, so that you or your AI coding agent can ask "where is this?", "what calls this?" and "what breaks if I change this?" and get the exact functions back, with their source.

It reads a project, and records each function and type (a *symbol*), each call from one to another, and which tests cover what. You ask from the command line, or an agent asks through [MCP](https://modelcontextprotocol.io). Everything runs on your computer. [kdeps](https://github.com/kdeps/kdeps) uses it for the code tools of its agents.

## Quick start

**1. Install.** You need Go 1.26 or newer and a C compiler (`gcc` or `clang`).

```bash
go install github.com/kdeps/kartographer/cmd/kartographer@main
go install github.com/kdeps/kartographer/cmd/kartographer-mcp@main   # only for MCP
```

**2. Get a rules file.** Each command needs one: it has the numbers that rank the results. Start with the file that kdeps ships:

```bash
curl -LO https://raw.githubusercontent.com/kdeps/kdeps/main/assets/codegraph/rules.yaml
```

**3. Index a project and ask.** Run the commands in the root of a project. To get the same output as on this page, use the code of kartographer itself:

```bash
git clone https://github.com/kdeps/kartographer && cd kartographer
mv ../rules.yaml .
kartographer -rules rules.yaml update                      # build the index
kartographer -rules rules.yaml query "Leiden"              # find code by a name or a question
kartographer -rules rules.yaml explain "Leiden"            # one symbol, its source and neighbours
kartographer -rules rules.yaml affected "Leiden" --depth 2 # what depends on it
```

In your own project, use your own words, for example `query "where is the retry"`. `no matches` means that no symbol has one of the words in its name or its path. Go projects get the most exact map; for other languages see [Language support](#language-support).

`update` prints what it found (the two counts grow with the code):

```text
indexed github.com/kdeps/kartographer: 1024 symbols, 1848 call edges
```

and `query` prints each match with its file, line, score and source:

```text
github.com/kdeps/kartographer/community.Leiden  community/leiden.go:7  score 4.40
func Leiden(n int, edges []Edge) (assign []int, modularity float64) {
	return detect(n, edges, splitDisconnected)
}
```

A line such as `missing: c: none of [clangd] is installed` only says that files of that language are not indexed. See [Language support](#language-support).

## Use it from an AI coding agent (MCP)

`kartographer-mcp` gives the same map to any MCP client. For most clients, add this to the MCP settings, with your own paths:

```json
{
  "mcpServers": {
    "kartographer": {
      "command": "kartographer-mcp",
      "args": ["-rules", "/path/to/rules.yaml", "-dir", "/path/to/project", "-refresh", "5s"]
    }
  }
}
```

Or start it yourself:

```bash
kartographer-mcp -rules rules.yaml -dir /path/to/project                 # stdio
kartographer-mcp -rules rules.yaml -dir /path/to/project -listen :8080   # HTTP instead of stdio
```

With `-refresh 5s`, the server looks for changed files each 5 seconds and indexes the project again when there are. Until the new index is ready, or while the code does not build, the answers come from the old one. To index a large Go project takes time and memory (see [Speed and memory](#speed-and-memory)), so leave `-refresh` out there. Without `-refresh`, the answers stay those of the moment the server started.

The tools are:

| Group | Tools |
|---|---|
| Symbols | `find_symbol`, `node`, `search`, `find_seeds`, `query`, `rank_files` |
| Changes | `impact_of_diff` (the symbols a unified diff touches, and their dependents) |
| Calls | `callers`, `callees`, `trace`, `shortest_path`, `expand`, `render_subgraph` |
| Impact and tests | `impact`, `impact_and_risk`, `tests_for` |
| Files and references | `file_neighbors`, `references` (every language with a server), `imports_exports` (Go only) |
| Memory | `remember`, `recall`, `memories_about` |
| Workspace | `list_modules`, `list_workspaces`, `set_workspace`, `stats`, `fetch` |

Over HTTP, each client POSTs one JSON-RPC request to `/` and reads the JSON response; a notification gets `202`. Requests are handled one at a time. The server has no accounts or TLS, so these rules keep your code private:

- An address without a host, such as `:8080`, is reachable from this computer only. To serve a network, give the host (`-listen 0.0.0.0:8080`), and put the server behind a reverse proxy that adds accounts and TLS.
- A request from a web page is refused, unless the page is on localhost or you allow its origin: `-allow-origin https://app.example.com` (separate more than one with commas).

## All commands

```bash
kartographer -rules rules.yaml update [dir]                  # build or refresh the index
kartographer -rules rules.yaml query "where is the retry"    # matching symbols with source
kartographer -rules rules.yaml path "Entry" "leaf"           # shortest connection
kartographer -rules rules.yaml path "Entry" "leaf" --directed
kartographer -rules rules.yaml explain "helper"              # source and neighbours
kartographer -rules rules.yaml affected "leaf" --depth 2     # dependents, nearest first
kartographer -rules rules.yaml changes [base]                # symbols touched since base (default HEAD), and what they affect
kartographer -rules rules.yaml watch [dir] [-interval 2s]    # rebuild when files change
kartographer -rules rules.yaml hook install                  # rebuild after commits and checkouts
kartographer -rules rules.yaml hook uninstall|status
kartographer -rules rules.yaml export graphml [-o FILE]      # graphml, html, svg, neo4j, falkordb
kartographer -rules rules.yaml export obsidian -o vault/     # one note per symbol, linked by calls
kartographer -rules rules.yaml export wiki -o site/          # index plus one page per file
kartographer -rules rules.yaml add "https://example.com/a"   # fetch a page into ./raw
kartographer help                                            # every command, no rules needed
kartographer version                                         # which build this is, no rules needed
```

`-rules FILE` is required, except for `help` and `version`, and goes before the command. Each command also takes `-dir DIR` (the project root, default `.`) and `-no-cache` (build the index again) after its name: `kartographer -rules rules.yaml query "retry" -dir ../other`.

`query` takes `--k`, `--budget` and `--skeleton`. `add` takes `--dir-raw` (default `raw`), `--author` and `--contributor`; it uses `--dir-raw` rather than `--dir` because `-dir` selects the module root.

`callers` and `callees` rows, and the GraphML and Cypher exports, carry a `confidence` of `EXTRACTED` (a direct call site or language server reference) or `INFERRED` (an interface method call that VTA resolved by type propagation, so the target is an approximation).

Exit codes: 0 success, 1 a lookup or rules error, 2 bad usage.

The git hooks rebuild only when `KARTOGRAPHER_RULES` is set to the rules file path. They never guess one.

## Rules file

Kartographer has no built-in thresholds: ranking weights, result limits and stopwords come from the YAML file that you give with `-rules`. This is a complete, small one:

```yaml
ranking:
  name_weight: 3
  path_weight: 1
  degree_weight: 0.1
  body_lines: 30
  stopwords: [the, of, is]
paths:
  max_depth: 8
  max_paths: 10
limits:
  max_result: 300
```

kdeps ships a tuned one at [`assets/codegraph/rules.yaml`](https://github.com/kdeps/kdeps/blob/main/assets/codegraph/rules.yaml).

## Index cache

`BuildCached` saves the index under `os.UserCacheDir()/kartographer/index`. It is reused until a file's path, size or modification time changes. `-no-cache` rebuilds it. When the index cannot be saved, the command still works and prints a warning.

## Speed and memory

To index Go code, kartographer also analyses the source of every dependency. That finds calls that go through a library, and it is the main cost. Measured on a computer with 4 cores:

| Project | Symbols | First index | Memory | Query after that |
|---|---|---|---|---|
| kartographer | about 1,100 | 6 s | 1.3 GB | under 1 s |
| kdeps | 36,905 | 145 s | 11 GB | 0.2 s |

## Language support

| Language | How |
|---|---|
| Go | `go/types`, SSA and call-graph analysis. Supports references and imports. With a `go.work` file at the root, every module it `use`s is indexed together, so a call from one module into another is an edge. Files must sit under the root. |
| Other, with a language server | The language server listed in `lsp/registry.yaml` for the file's extension, if it is on PATH. Its call hierarchy supplies the call edges, and its references answers supply the non-call uses. Both are read at index time, one request per function, so indexing a large module with a server takes longer. |
| Other, with no language server | A tree-sitter grammar, for Python, JavaScript, TypeScript (and TSX), Java and Rust. A call is matched to every function of the same name in the module, so each such edge is tagged `INFERRED`. |

Tree-sitter uses cgo, so building Kartographer needs a C compiler.

When a language server stops, or does not answer a request in 2 minutes, `update` prints a `missing:` line for that language and indexes the rest. Languages with a tree-sitter grammar use it instead.

`lsp/registry.yaml` lists 13 languages, from C and C++ to Swift and C#. The first server on PATH for a language is used.

## Go libraries

The repository also has packages that you can import in your own Go program. You do not need them to use the command line or MCP.

### `community`: group the nodes of a graph

`community.Leiden(n, edges)` groups the nodes of a weighted undirected graph, and returns each node's community and the partition's modularity. It adds the connectivity step of the Leiden method: after each pass, every community is split into its connected parts, so no community holds nodes that cannot reach each other inside it. The full Leiden method also refines partitions before aggregating, which this does not do. `community.Detect` is the same procedure without that split (Louvain). Both are deterministic.

### `graph`: a dependency graph over names

The `graph` package is a separate, lower-level library: a dependency graph over string keys. It does not read source code. Make one with `graph.NewDependencyGraph(fs, logger, dependencies)`, where `dependencies` is a `map[string][]string`. Each method below belongs to `*DependencyGraph`.

| Method | What it does |
|---|---|
| `ListDirectDependencies(node)` | Lists the direct dependencies of a node |
| `ListDependencyTree(node)` | Lists the whole dependency tree of a node |
| `ListDependencyTreeTopDown(node)` | Lists the tree in top-down order |
| `ListDependenciesRecursive(node, path, visited)` | Lists all dependencies recursively and prints each path |
| `ListReverseDependencies(node)` | Lists what depends on a node |
| `TraverseDependencyGraph(node, dependencies, visited)` | Walks the graph from a node and prints the paths |
| `BuildDependencyStack(node, visited) []string` | Returns a stack of dependencies, starting from a node |
| `InvertDependencies() map[string][]string` | Swaps dependencies with their dependents |
| `ConstructDependencyPath(path, dir) string` | Returns a path as one string |
| `PrintDependencyPath(path)` | Prints a path that `ConstructDependencyPath` made |

### `graph`: index a folder of documents

`IndexedGraph` indexes an existing folder into a persistent [bbolt](https://github.com/etcd-io/bbolt) database and
lets you query the resulting graph by file or by topic, reusing the same tree-printing machinery as
`DependencyGraph`.

Two kinds of edges are derived automatically while indexing, using a per-file-extension extractor:

- **References** — resolved relative to the file, kept only if they resolve to another file inside the indexed root
  (a link outside the root, or to an external URL/stdlib/third-party package, is dropped, not guessed at):
  - `.md` / `.markdown` / `.txt` — markdown links (`[text](path)`) and wikilinks (`[[path]]`)
  - `.html` / `.htm` — `href`/`src` attribute values
  - Source code — import/include statements, both relative (`from . import x`, `#include "local.h"`) and
    non-relative/module-style (`import "github.com/x/pkg"`, `import foo.bar`), the latter resolved by matching
    against the files actually present in the indexed root. Covers Go, Python, Rust, TypeScript/JavaScript, C/C++,
    Ruby, and Java. This is heuristic regex extraction, not a full parser — it won't catch every construct a
    language's import system supports, and ambiguous non-relative matches (multiple files with the same name) are
    dropped rather than guessed.
  - `.json` / `.yaml` / `.yml` (bare, not paired with a `---` frontmatter block) — no reference extraction; too
    ambiguous which string values are paths.
- **Topics** — a `topics:` or `tags:` list, either declared in a leading YAML frontmatter block (`---\n...\n---`,
  any file type) or, for a bare `.yaml`/`.yml`/`.json` file with no frontmatter markers, a top-level key in the
  whole document. Files sharing a topic are considered related.

The default extension allowlist (`.md`, `.markdown`, `.txt`, `.yaml`, `.yml`) is unchanged — source code, HTML, and
JSON support is opt-in via an explicit `extensions` argument to `IndexFolder`, so indexing a docs folder never
silently starts walking an entire adjacent source tree.

```go
import (
    "github.com/charmbracelet/log"
    "github.com/spf13/afero"
    graph "github.com/kdeps/kartographer/graph"
)

ig, err := graph.NewIndexedGraph(afero.NewOsFs(), log.Default(), "index.db")
if err != nil {
    // handle error
}
defer ig.Close()

// Walk ./docs and index every .md/.markdown/.txt/.yaml/.yml file.
// Pass a non-nil []string to override the default extension allowlist.
// Returns the number of files indexed.
n, err := ig.IndexFolder("./docs", nil)
if err != nil {
    // handle error
}

// Show the reference tree for a single file, plus every file that shares a topic with it.
ig.ShowFile("docs/intro.md")

// Show every file tagged with a given topic, and each of those files' own references.
ig.ShowTopic("getting-started")

// Show the reference tree for every root file in the index (files nothing else references) --
// i.e. graph everything that's been indexed.
ig.ShowAll()
```

`Show*` print to stdout via the logger. For structured (non-printing) access to the same data — e.g. to feed a UI or an API response — use the `Graph*` counterparts, which return the data directly instead of printing it:

```go
// references is the full indexed reference graph (map[file][]references).
// relatedByTopic is every other file that shares a topic with docs/intro.md.
references, relatedByTopic, err := ig.GraphFile("docs/intro.md")

// files is every file tagged "getting-started"; references is the full reference graph.
files, references, err := ig.GraphTopic("getting-started")

// references is the full reference graph; roots is every file nothing else references.
references, roots, err := ig.GraphAll()
```

Re-running `IndexFolder` on the same database fully re-indexes the folder, overwriting prior records for files that
still exist and updating the topic index accordingly.

## Contributing and security

[CONTRIBUTING.md](CONTRIBUTING.md) has the checks that CI runs. [SECURITY.md](SECURITY.md) says what kartographer trusts, and how to report a vulnerability.

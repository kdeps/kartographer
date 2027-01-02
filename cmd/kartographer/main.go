// Command kartographer queries the code graph of a module from the command
// line, with the same commands as Graphify's CLI: update, query, path, explain
// and affected.
//
//	kartographer -rules rules.yaml update [dir]
//	kartographer -rules rules.yaml query "<question>" [--dir D] [--k N] [--budget N] [--skeleton]
//	kartographer -rules rules.yaml path "<source>" "<target>" [--dir D] [--directed]
//	kartographer -rules rules.yaml explain "<symbol>" [--dir D]
//	kartographer -rules rules.yaml affected "<symbol>" [--dir D] [--depth N] [--limit N]
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/kdeps/kartographer/codegraph"
	"github.com/kdeps/kartographer/internal/version"
)

const usage = `usage: kartographer -rules FILE <command> [flags] [args]

commands:
  update [dir]                       build or refresh the code index
  query "<question>"                 find the symbols that match a question
  path "<source>" "<target>"         the connection between two symbols
  explain "<symbol>"                 a symbol with its source and neighbours
  affected "<symbol>"                symbols that depend on it, by distance
  watch [dir]                        rebuild the index when files change
  hook install|uninstall|status      rebuild after commits and checkouts (set KARTOGRAPHER_RULES)
  export FORMAT [-o FILE|DIR]        write the graph: graphml, html, svg, obsidian, wiki, neo4j, falkordb
  changes [base]                     the symbols that changes against base (default HEAD) touch, and what they affect
  add "<url>" [--dir-raw raw]        fetch a page into the raw directory (--author, --contributor)
  version                            print the version (no -rules needed)
  help                               print this text (no -rules needed)

flags: -rules FILE (required, before the command)
       -dir DIR (default .) and -no-cache, after the command`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes one command and returns the process exit code.
func run(args []string, out, errw io.Writer) int {
	global := flag.NewFlagSet("kartographer", flag.ContinueOnError)
	global.SetOutput(errw)
	rulesPath := global.String("rules", "", "YAML file of business rules")
	global.Usage = func() { _, _ = fmt.Fprintln(errw, usage) }
	showVersion := global.Bool("version", false, "print the version")
	if err := global.Parse(args); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}
	rest := global.Args()
	if *showVersion || (len(rest) > 0 && rest[0] == "version") {
		_, _ = fmt.Fprintln(out, "kartographer", version.String())
		return 0
	}
	if len(rest) > 0 && rest[0] == "help" {
		_, _ = fmt.Fprintln(out, usage)
		return 0
	}
	if len(rest) == 0 {
		_, _ = fmt.Fprintln(errw, usage)
		return 2
	}
	if *rulesPath == "" {
		_, _ = fmt.Fprintln(errw, "kartographer: -rules is required")
		return 2
	}
	raw, err := os.ReadFile(*rulesPath)
	if err == nil {
		err = codegraph.Configure(raw)
	}
	if err != nil {
		_, _ = fmt.Fprintln(errw, "kartographer: rules:", err)
		return 1
	}
	if err := execute(rest[0], rest[1:], out); err != nil {
		_, _ = fmt.Fprintln(errw, "kartographer:", err)
		if errors.Is(err, errUsage) {
			return 2
		}
		return 1
	}
	return 0
}

var errUsage = errors.New("bad usage")

// options are the flags of a command and its arguments.
type options struct {
	args                []string
	dir                 string
	noCache             bool
	k, budget           int
	skeleton, directed  bool
	depth, limit        int
	interval            time.Duration
	outPath, rawDir     string
	author, contributor string
}

// command is one command: what it needs as arguments, and what it does.
type command struct {
	minArgs int
	needs   string // named in the error when arguments are missing
	run     func(out io.Writer, o options) error
}

//nolint:gochecknoglobals // fixed command list
var commands = map[string]command{
	"update":   {run: updateCommand},
	"query":    {1, `"<question>"`, queryCommand},
	"path":     {2, `"<source>" "<target>"`, pathCommand},
	"explain":  {1, `"<symbol>"`, explainCommand},
	"affected": {1, `"<symbol>"`, affectedCommand},
	"watch": {run: func(out io.Writer, o options) error {
		return watchCommand(out, o.target(), o.interval, 0, o.noCache)
	}},
	"hook": {1, "install, uninstall or status", func(out io.Writer, o options) error {
		return hookCommand(out, o.dir, o.args[0])
	}},
	"changes": {run: func(out io.Writer, o options) error {
		base := "HEAD"
		if len(o.args) > 0 {
			base = o.args[0]
		}
		return changesCommand(out, o.dir, base, o.depth, o.limit, o.noCache)
	}},
	"add": {1, "a URL", func(out io.Writer, o options) error {
		return addCommand(out, o.args[0], o.rawDir, o.author, o.contributor)
	}},
	"export": {1, "a format (graphml, html, svg, obsidian, wiki, neo4j, falkordb)", func(out io.Writer, o options) error {
		return exportCommand(out, o.args[0], o.outPath, o.dir, o.noCache)
	}},
}

// execute parses one command's flags and arguments, then runs it.
func execute(name string, args []string, out io.Writer) error {
	cmd, ok := commands[name]
	if !ok {
		return fmt.Errorf("%w: unknown command %q", errUsage, name)
	}
	o, err := parseOptions(name, args)
	if errors.Is(err, flag.ErrHelp) {
		_, _ = fmt.Fprintln(out, usage)
		return nil
	}
	if err != nil {
		return fmt.Errorf("%w: %w", errUsage, err)
	}
	if len(o.args) < cmd.minArgs {
		return fmt.Errorf("%w: %s needs %s", errUsage, name, cmd.needs)
	}
	return cmd.run(out, o)
}

func parseOptions(name string, args []string) (options, error) {
	var o options
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.dir, "dir", ".", "module root")
	fs.BoolVar(&o.noCache, "no-cache", false, "rebuild instead of reusing the saved index")
	fs.IntVar(&o.k, "k", 5, "query: symbols to return")
	fs.IntVar(&o.budget, "budget", 5000, "query: characters of source to return")
	fs.BoolVar(&o.skeleton, "skeleton", false, "query: locations only, no source")
	fs.BoolVar(&o.directed, "directed", false, "path: follow calls one way only")
	fs.IntVar(&o.depth, "depth", 2, "affected: how many caller hops to follow")
	fs.IntVar(&o.limit, "limit", 60, "affected: symbols to return")
	fs.DurationVar(&o.interval, "interval", 2*time.Second, "watch: how often to check for changes")
	fs.StringVar(&o.outPath, "o", "", "export: file or directory to write (default stdout)")
	fs.StringVar(&o.rawDir, "dir-raw", "raw", "add: directory for the fetched page")
	fs.StringVar(&o.author, "author", "", "add: author recorded in the front matter")
	fs.StringVar(&o.contributor, "contributor", "", "add: contributor recorded in the front matter")
	positional, flagArgs := splitArgs(args)
	if err := fs.Parse(flagArgs); err != nil {
		return options{}, err
	}
	o.args = append(positional, fs.Args()...)
	return o, nil
}

// target is the module root of a command that takes it as an argument or as -dir.
func (o options) target() string {
	if len(o.args) > 0 {
		return o.args[0]
	}
	return o.dir
}

func updateCommand(out io.Writer, o options) error {
	ix, err := load(o.target(), o.noCache)
	if err != nil {
		return err
	}
	symbols, edges := ix.Stats()
	_, _ = fmt.Fprintf(out, "indexed %s: %d symbols, %d call edges\n", ix.Module, symbols, edges)
	for _, m := range ix.Missing {
		_, _ = fmt.Fprintf(out, "missing: %s\n", m)
	}
	return nil
}

func queryCommand(out io.Writer, o options) error {
	ix, err := load(o.dir, o.noCache)
	if err != nil {
		return err
	}
	return printHits(out, ix.Query(strings.Join(o.args, " "), o.k, o.budget, o.skeleton), o.skeleton)
}

func pathCommand(out io.Writer, o options) error {
	ix, err := load(o.dir, o.noCache)
	if err != nil {
		return err
	}
	var path []string
	arrow := " -- "
	if o.directed {
		arrow = " -> "
		var paths [][]string
		if paths, err = ix.Trace(o.args[0], o.args[1], 1); len(paths) > 0 {
			path = paths[0]
		}
	} else {
		path, err = ix.ShortestPath(o.args[0], o.args[1])
	}
	if err != nil {
		return err
	}
	if path == nil {
		_, _ = fmt.Fprintln(out, "no path")
		return nil
	}
	_, _ = fmt.Fprintln(out, strings.Join(path, arrow))
	return nil
}

func explainCommand(out io.Writer, o options) error {
	ix, err := load(o.dir, o.noCache)
	if err != nil {
		return err
	}
	sym, body, neigh, err := ix.Node(o.args[0], 12)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "%s  %s:%d\n\n%s\n\nneighbours:\n", sym.Name, sym.File, sym.Line, body)
	for _, n := range neigh {
		_, _ = fmt.Fprintf(out, "  %s  %s:%d\n", n.Name, n.File, n.Line)
	}
	return nil
}

func affectedCommand(out io.Writer, o options) error {
	ix, err := load(o.dir, o.noCache)
	if err != nil {
		return err
	}
	syms, err := ix.Affected(o.args[0], o.depth, o.limit)
	if err != nil {
		return err
	}
	for _, s := range syms {
		_, _ = fmt.Fprintf(out, "%s  %s:%d\n", s.Name, s.File, s.Line)
	}
	return nil
}

// splitArgs separates positional arguments from flags, so flags may come
// before or after the arguments, as in Graphify's CLI.
func splitArgs(args []string) (positional, flags []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") && a != "-" {
			flags = append(flags, a)
			if !strings.Contains(a, "=") && i+1 < len(args) && !isBoolFlag(a) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positional = append(positional, a)
	}
	return positional, flags
}

func isBoolFlag(a string) bool {
	switch strings.TrimLeft(a, "-") {
	case "no-cache", "skeleton", "directed", "h", "help":
		return true
	}
	return false
}

func printHits(out io.Writer, hits []codegraph.Hit, skeleton bool) error {
	if len(hits) == 0 {
		_, _ = fmt.Fprintln(out, "no matches")
		return nil
	}
	for _, h := range hits {
		_, _ = fmt.Fprintf(out, "%s  %s:%d  score %.2f\n", h.Symbol.Name, h.Symbol.File, h.Symbol.Line, h.Score)
		if !skeleton && h.Body != "" {
			_, _ = fmt.Fprintln(out, h.Body)
			_, _ = fmt.Fprintln(out)
		}
	}
	return nil
}

// load returns the index of dir, from the saved copy unless noCache is set.
func load(dir string, noCache bool) (*codegraph.Index, error) {
	if noCache {
		return codegraph.Build(dir)
	}
	cache, err := codegraph.CacheDir()
	if err != nil {
		return nil, err
	}
	return codegraph.BuildCached(dir, cache)
}

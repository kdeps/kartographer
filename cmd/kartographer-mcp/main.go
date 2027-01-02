// Command kartographer-mcp serves the code graph of a Go module over MCP on
// stdio, with the tool names.
//
//	kartographer-mcp -dir /path/to/module
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/kdeps/kartographer/codegraph"
	"github.com/kdeps/kartographer/internal/version"
	"github.com/kdeps/kartographer/mcp"
)

func main() {
	dir := flag.String("dir", ".", "module root to index")
	noCache := flag.Bool("no-cache", false, "rebuild the index instead of reusing the saved one")
	listen := flag.String("listen", "", "serve MCP over HTTP at this address (POST /) instead of stdio, e.g. :8080; without a host it is this computer only")
	origins := flag.String("allow-origin", "", "comma-separated web origins whose pages may use the HTTP server, besides localhost")
	rulesPath := flag.String("rules", "", "YAML file of business rules (ranking, limits, stopwords); kdeps ships one")
	refresh := flag.Duration("refresh", 0, "look for changed files this often, e.g. 5s, and index the module again when there are; 0 means never")
	showVersion := flag.Bool("version", false, "print the version")
	flag.Parse()

	if *showVersion {
		fmt.Println("kartographer-mcp", version.String())
		return
	}

	if *rulesPath == "" {
		fmt.Fprintln(os.Stderr, "kartographer-mcp: -rules is required")
		os.Exit(2)
	}
	raw, err := os.ReadFile(*rulesPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "kartographer-mcp:", err)
		os.Exit(1)
	}
	if err := codegraph.Configure(raw); err != nil {
		fmt.Fprintln(os.Stderr, "kartographer-mcp: rules:", err)
		os.Exit(1)
	}

	// Taken before the build, so a change during it is seen.
	seen, err := codegraph.Fingerprint(*dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "kartographer-mcp:", err)
		os.Exit(1)
	}
	ix, err := load(*dir, *noCache)
	if err != nil {
		fmt.Fprintln(os.Stderr, "kartographer-mcp:", err)
		os.Exit(1)
	}
	symbols, edges := ix.Stats()
	fmt.Fprintf(os.Stderr, "kartographer-mcp: indexed %s: %d symbols, %d call edges\n", ix.Module, symbols, edges)

	for _, m := range ix.Missing {
		fmt.Fprintln(os.Stderr, "kartographer-mcp: missing:", m)
	}

	srv := &mcp.Server{Name: "kartographer", Version: version.String(), Tools: codegraph.Tools(ix)}
	if *refresh > 0 {
		go keepFresh(context.Background(), srv, *dir, seen, *refresh, os.Stderr)
	}
	if *listen != "" {
		if *origins != "" {
			srv.AllowedOrigins = strings.Split(*origins, ",")
		}
		hs := httpServer(*listen, srv.Handler())
		fmt.Fprintf(os.Stderr, "kartographer-mcp: serving on %s\n", hs.Addr)
		if err := hs.ListenAndServe(); err != nil {
			fmt.Fprintln(os.Stderr, "kartographer-mcp:", err)
			os.Exit(1)
		}
		return
	}
	if err := srv.Serve(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "kartographer-mcp:", err)
		os.Exit(1)
	}
}

// httpServer serves h at addr. An address without a host, such as ":8080", is
// this computer only, since the server has no accounts: to serve a network, give
// the host, such as "0.0.0.0:8080". The timeouts drop a client that stalls.
func httpServer(addr string, h http.Handler) *http.Server {
	if host, port, err := net.SplitHostPort(addr); err == nil && host == "" {
		addr = net.JoinHostPort("127.0.0.1", port)
	}
	return &http.Server{
		Addr: addr, Handler: h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
}

// keepFresh indexes dir again when its files change, until ctx ends. Requests
// use the old index while the new one is built, and also when the code does not
// build, as in the middle of an edit. seen is the fingerprint of the index that
// srv has now.
func keepFresh(ctx context.Context, srv *mcp.Server, dir, seen string, every time.Duration, log io.Writer) {
	wait := time.NewTimer(every)
	defer wait.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-wait.C:
		}
		start := time.Now()
		now, err := codegraph.Fingerprint(dir)
		if err != nil || now == seen {
			wait.Reset(every)
			continue
		}
		seen = now
		ix, err := load(dir, false)
		// A large module takes long to index. Rest for as long as that took, so
		// that steady edits do not keep the computer busy all the time.
		wait.Reset(max(every, time.Since(start)))
		if err != nil {
			_, _ = fmt.Fprintln(log, "kartographer-mcp: still on the old index:", err)
			continue
		}
		srv.SetTools(codegraph.Tools(ix))
		symbols, edges := ix.Stats()
		_, _ = fmt.Fprintf(log, "kartographer-mcp: indexed %s again: %d symbols, %d call edges\n", ix.Module, symbols, edges)
	}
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

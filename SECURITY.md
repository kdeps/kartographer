# Security policy

Only the latest release and the `main` branch get security fixes.

## Report a vulnerability

Do not open a public issue. Write to **security@kdeps.com** with the affected
version or commit, the steps to reproduce it, and the impact that you expect.

## What kartographer trusts

- **The project that you index.** To index a Go module, kartographer runs the Go
  tools on it, and for other languages it runs the language server on your PATH.
  Some of these run code of the project, such as build scripts. Index only a
  project that you would also build.
- **The client of the MCP server.** The server has no accounts. A client can read
  the source of the indexed project, and can add notes. Over HTTP the server is
  reachable from this computer only, unless you give a host to `-listen`, and it
  refuses web pages of other sites. To serve a network, put it behind a reverse
  proxy that adds accounts and TLS.

Kartographer itself sends nothing over the network, except for `add`, which
fetches the page that you name.

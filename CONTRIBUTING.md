# Contributing

You need the Go version that `go.mod` names and a C compiler.

```bash
make test    # every package
make lint    # golangci-lint, with .golangci.yml
make cover   # the tests, and the lowest coverage allowed
make race    # the packages with goroutines, with the race detector
make vuln    # known vulnerabilities in the dependencies
```

CI runs all of them, and runs the tests on Linux, macOS and Windows too.

- Add a test for each change in behaviour. A bug fix gets a test that fails without it.
- Increase `cacheVersion` in `codegraph/cache.go` when the saved format or the analysis changes.
- Keep numbers that rank or limit results in the rules file, not in the code.

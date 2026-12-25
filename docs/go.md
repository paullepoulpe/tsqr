# Your first Go rule

Migrate `render(value)` to `show(value)` when the argument is a literal or a call to a particular imported function. Ask a human about everything else.

## Try it from a checkout

With Go 1.27, run `go run ./examples/render` from the tsqr repository. To build a standalone program instead, create an empty directory and run these commands.

```sh
go mod init example.com/render
shim=github.com/microsoft/TypeScript/tsc/shim/ast
adapter=github.com/paullepoulpe/tsqr/shim/ast
version=v0.0.0-20261225190418-42864b9a7670
go mod edit -replace="$shim=$adapter@$version"
go get github.com/paullepoulpe/tsqr@42864b9a7670
```

The adapter exposes the compiler’s internal node types. Go only honors replacements in your main module. Keep both dependencies on the same revision.

## Read the rule

`On` gives the callback every one-argument call. The callback tests `value` and chooses exactly one action. Putting the test in `Where` would filter out the cases we want to report.

Save this as `main.go` and run `go run .`.

<<< @/../examples/render/main.go

## Inspect the result

<<< @/../examples/render.txt

The finding points at `input`. The edited file still contains `clean(input)` because the template reuses the entire outer capture. The final `render(input)` stays in place. The callback reported it without attaching a patch.

The literal source here is a known fixture. For arbitrary input check `file.Diagnostics()` on the result of `tsqr.Parse` before scanning. [Scan a project](./projects.md#go) to get a checker, or [look up the Go API](./go-api.md).

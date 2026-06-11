module github.com/paullepoulpe/tsqr/rules

go 1.26.1

require (
	github.com/microsoft/typescript-go/shim/ast v0.0.0-00010101000000-000000000000
	github.com/microsoft/typescript-go/shim/checker v0.0.0-00010101000000-000000000000
	github.com/paullepoulpe/tsqr v0.0.0
)

require (
	github.com/dlclark/regexp2 v1.11.5 // indirect
	github.com/go-json-experiment/json v0.0.0-20260214004413-d219187c3433 // indirect
	github.com/klauspost/cpuid/v2 v2.2.10 // indirect
	github.com/microsoft/typescript-go v0.0.0-20260309214900-4a59cd78390d // indirect
	github.com/microsoft/typescript-go/shim/bundled v0.0.0-00010101000000-000000000000 // indirect
	github.com/microsoft/typescript-go/shim/compiler v0.0.0-00010101000000-000000000000 // indirect
	github.com/microsoft/typescript-go/shim/core v0.0.0-00010101000000-000000000000 // indirect
	github.com/microsoft/typescript-go/shim/parser v0.0.0-00010101000000-000000000000 // indirect
	github.com/microsoft/typescript-go/shim/scanner v0.0.0-00010101000000-000000000000 // indirect
	github.com/microsoft/typescript-go/shim/tsoptions v0.0.0-00010101000000-000000000000 // indirect
	github.com/microsoft/typescript-go/shim/vfs v0.0.0-00010101000000-000000000000 // indirect
	github.com/microsoft/typescript-go/shim/vfs/osvfs v0.0.0-00010101000000-000000000000 // indirect
	github.com/zeebo/xxh3 v1.1.0 // indirect
	golang.org/x/sync v0.19.0 // indirect
	golang.org/x/sys v0.41.0 // indirect
	golang.org/x/text v0.34.0 // indirect
)

replace github.com/paullepoulpe/tsqr => ../

replace (
	github.com/microsoft/typescript-go/shim/ast => ../shim/ast
	github.com/microsoft/typescript-go/shim/bundled => ../shim/bundled
	github.com/microsoft/typescript-go/shim/checker => ../shim/checker
	github.com/microsoft/typescript-go/shim/compiler => ../shim/compiler
	github.com/microsoft/typescript-go/shim/core => ../shim/core
	github.com/microsoft/typescript-go/shim/parser => ../shim/parser
	github.com/microsoft/typescript-go/shim/scanner => ../shim/scanner
	github.com/microsoft/typescript-go/shim/tsoptions => ../shim/tsoptions
	github.com/microsoft/typescript-go/shim/vfs => ../shim/vfs
	github.com/microsoft/typescript-go/shim/vfs/osvfs => ../shim/vfs/osvfs
)

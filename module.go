package tsqr

// Module represents an importable package.
type Module struct {
	Path string
}

// Export returns an Import matcher for a named export of this module.
func (m *Module) Export(name string) *Import {
	return &Import{Module: m, ExportName: name}
}

// Default returns an Import matcher for the default export of this module.
func (m *Module) Default() *Import {
	return &Import{Module: m, ExportName: "default"}
}

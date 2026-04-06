package tsqr

// TextEdit represents a text replacement in a source file.
type TextEdit struct {
	Pos     int    // start position in source
	End     int    // end position in source
	NewText string // replacement text
}

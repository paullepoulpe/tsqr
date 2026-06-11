// Package checker re-exports Microsoft tsgo's internal checker types so tsqr
// can perform type-aware matching. Exported methods on *Checker come for free
// through the type alias; unexported methods are bridged via //go:linkname.
package checker

import (
	"github.com/microsoft/typescript-go/internal/checker"
	_ "unsafe"
)

type (
	Checker   = checker.Checker
	Type      = checker.Type
	Signature = checker.Signature
	TypeFlags = checker.TypeFlags
)

// Type flags used to detect non-informative receiver types.
const (
	TypeFlagsAny     = checker.TypeFlagsAny
	TypeFlagsUnknown = checker.TypeFlagsUnknown
)

// IsTypeAssignableTo bridges the unexported (*Checker).isTypeAssignableTo.
// It reports whether source is assignable to target.
//
//go:linkname IsTypeAssignableTo github.com/microsoft/typescript-go/internal/checker.(*Checker).isTypeAssignableTo
func IsTypeAssignableTo(c *Checker, source *Type, target *Type) bool

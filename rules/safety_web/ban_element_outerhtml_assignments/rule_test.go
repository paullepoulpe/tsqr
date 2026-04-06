package ban_element_outerhtml_assignments_test

import (
	"testing"

	"github.com/paullepoulpe/tsqr"
	safety_web "github.com/paullepoulpe/tsqr/rules/safety_web"
)

func TestRule(t *testing.T) {
	tsqr.TestRule(t, safety_web.BanElementOuterHTMLAssignments, "testdata")
}

package ban_document_write_calls_test

import (
	"testing"

	"github.com/paullepoulpe/tsqr"
	safety_web "github.com/paullepoulpe/tsqr/rules/safety_web"
)

func TestRule(t *testing.T) {
	tsqr.TestRule(t, safety_web.BanDocumentWriteCalls, "testdata")
}

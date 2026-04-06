package migrate_logger

import (
	"testing"

	"github.com/paullepoulpe/tsqr"
)

func TestMigrateLogger(t *testing.T) {
	tsqr.TestRule(t, Rule, "testdata")
}

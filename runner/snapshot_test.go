package runner

import (
	"testing"

	"github.com/paullepoulpe/tsqr"
)

func TestMigrateLoggerSnapshots(t *testing.T) {
	tsqr.TestRule(t, MigrateLogger, "testdata/migrate_logger")
}

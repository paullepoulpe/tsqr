package safety_web

import (
	"testing"

	"github.com/paullepoulpe/tsqr"
)

// combinedRule wraps all safety-web rules into a single RuleFunc for testing.
func combinedRule(r tsqr.Rule) {
	for _, ruleFunc := range AllRules() {
		ruleFunc(r)
	}
}

func TestSafetyWebRules(t *testing.T) {
	tsqr.TestRule(t, combinedRule, "testdata")
}

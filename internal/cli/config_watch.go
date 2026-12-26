package cli

import (
	"time"

	"github.com/kubebao/openbao-operator-client/diagnose"
	shared "github.com/kubebao/openbao-operator-client/evidence"
)

// observedMatch retains one verified comparison for a single watch. A write
// receipt and the Ready transition time cannot establish an earlier match.
type observedMatch struct {
	binding    DecisionBinding
	generation int64
	sync       time.Time
}

func (m *observedMatch) observe(r *configReport) {
	p, v := r.Policy, r.Verification
	if r.ExitCode != 0 || p == nil || p.DriftPolicy != shared.Observe || p.Generation == nil || p.LastSyncTime == nil ||
		p.Enforcement == nil || p.Enforcement.DecisionBinding == nil || v == nil {
		*m = observedMatch{}
		return
	}
	current := observedMatch{binding: *p.Enforcement.DecisionBinding, generation: *p.Generation, sync: *p.LastSyncTime}
	switch {
	case v.ResultCode == diagnose.Satisfied:
		*m = current
	case v.ResultCode == diagnose.Unmet && current.binding == m.binding && current.generation == m.generation && current.sync.After(m.sync):
		r.earlierMatch = new(m.sync)
	default:
		*m = observedMatch{}
	}
}

package cli

import (
	"time"

	"github.com/kubebao/openbao-operator-client/adapter"
	"github.com/kubebao/openbao-operator-client/diagnose"
	shared "github.com/kubebao/openbao-operator-client/evidence"

	"github.com/kubebao/openbao-operator-cli/internal/collect"
)

type configReport struct {
	earlierMatch *time.Time // Only for the current text watch.
	envelope
	configFacts
	FailureThreshold string                  `json:"failureThreshold,omitempty"`
	ExpectedMode     shared.DriftPolicy      `json:"expectedMode,omitempty"`
	Inventory        *shared.ConfigInventory `json:"inventory,omitempty"`
	Verification     *policyVerification     `json:"verification,omitempty"`
	Dependents       *configDependents       `json:"dependents,omitempty"`
}

type policyVerification struct {
	ResultCode diagnose.RequirementState `json:"resultCode"`
	Reason     string                    `json:"reason"`
}

type configFacts struct {
	FirstHoldReason shared.EnforcementReason `json:"firstHoldReason,omitempty"`
	Established     *bool                    `json:"established,omitempty"`
	APIVersion      string                   `json:"apiVersion,omitempty"`
	ReferenceTime   *time.Time               `json:"referenceTime,omitempty"`
	MaxAge          string                   `json:"maxAge,omitempty"`
	Policy          *policyStatus            `json:"policy,omitempty"`
	Connection      *connectionStatus        `json:"connection,omitempty"`
	Comparison      *configComparison        `json:"comparison,omitempty"`
}

type configStatus struct {
	Problem              *shared.ConfigProblem     `json:"problem,omitempty"`
	Stalled              shared.ConditionStatus    `json:"stalled,omitempty"`
	StalledGeneration    *int64                    `json:"stalledGeneration,omitempty"`
	MissingEvidence      []string                  `json:"missingEvidence"`
	Attention            []string                  `json:"attention"`
	Name                 string                    `json:"name"`
	Namespace            string                    `json:"namespace"`
	UID                  string                    `json:"uid"`
	Generation           *int64                    `json:"generation,omitempty"`
	ObservedGeneration   *int64                    `json:"observedGeneration,omitempty"`
	Ready                shared.ConditionStatus    `json:"ready,omitempty"`
	ReadyReason          string                    `json:"readyReason,omitempty"`
	ReadyGeneration      *int64                    `json:"readyGeneration,omitempty"`
	GenerationState      shared.GenerationState    `json:"generationState"`
	ReadyGenerationState shared.GenerationState    `json:"readyGenerationState"`
	CollectedAt          *time.Time                `json:"collectedAt,omitempty"`
	LastSyncTime         *time.Time                `json:"lastSyncTime,omitempty"`
	LastSyncAgeSeconds   *int64                    `json:"lastSyncAgeSeconds,omitempty"`
	Freshness            shared.Freshness          `json:"freshness"`
	Paused               bool                      `json:"paused"`
	Deleting             bool                      `json:"deleting"`
	Mode                 shared.DriftPolicy        `json:"mode,omitempty"`
	ModeSource           diagnose.ConfigModeSource `json:"modeSource"`
}

type policyStatus struct {
	EnforcementIssue  shared.EnforcementIssue  `json:"enforcementIssue,omitempty"`
	InitialSyncPolicy shared.InitialSyncPolicy `json:"initialSyncPolicy,omitempty"`
	Enforcement       *enforcementReport       `json:"enforcement,omitempty"`
	ReadStartedAt     *time.Time               `json:"readStartedAt,omitempty"`
	LastWrite         *shared.PolicyWrite      `json:"lastWrite,omitempty"`
	configStatus
	ConnectionName   string             `json:"connectionName"`
	Path             string             `json:"path"`
	OpenBaoNamespace string             `json:"openBaoNamespace"`
	DriftPolicy      shared.DriftPolicy `json:"driftPolicy,omitempty"`
	DeletionPolicy   string             `json:"deletionPolicy"`
}

type connectionStatus struct {
	configStatus
	ClusterID          string             `json:"clusterID,omitempty"`
	DefaultDriftPolicy shared.DriftPolicy `json:"defaultDriftPolicy,omitempty"`
}

type configComparison struct {
	Action               shared.PolicyAction `json:"action"`
	EffectiveDriftPolicy shared.DriftPolicy  `json:"effectiveDriftPolicy"`
	DifferingFields      []string            `json:"differingFields"`
	UnverifiedFields     []string            `json:"unverifiedFields"`
	ConnectionUID        string              `json:"connectionUID"`
	ConnectionGeneration *int64              `json:"connectionGeneration,omitempty"`
	ClusterID            string              `json:"clusterID"`
	OpenBaoNamespace     string              `json:"openBaoNamespace"`
	Path                 string              `json:"path"`
}

func configResourceStatus(r shared.ConfigResource, i diagnose.ConfigInspection) configStatus {
	attention := make([]string, 0, len(i.Findings))
	for _, finding := range i.Findings {
		attention = append(attention, string(finding.Rule))
	}
	var seconds *int64
	if i.ObservationAge != nil {
		seconds = new(int64(*i.ObservationAge / time.Second))
	}
	return configStatus{
		LastSyncAgeSeconds: seconds,
		Problem:            i.Problem, Stalled: r.Stalled, StalledGeneration: r.StalledGeneration.Value,
		Attention: attention, MissingEvidence: i.Missing,
		Name: r.Reference.Identity.Name, Namespace: r.Reference.Identity.Namespace, UID: r.Reference.Identity.UID,
		Generation: r.Generation.Value, ObservedGeneration: r.ObservedGeneration.Value,
		Ready: r.Ready, ReadyReason: r.ReadyReason, ReadyGeneration: r.ReadyGeneration.Value,
		GenerationState: i.Generation, ReadyGenerationState: i.ReadyGeneration,
		CollectedAt: r.Reference.CollectedAt.Value, LastSyncTime: r.LastSyncTime.Value, Freshness: i.Freshness,
		Paused: r.Paused, Deleting: r.Deleting, Mode: i.Mode, ModeSource: i.ModeSource,
	}
}

func projectConfigPolicy(p shared.ConfigPolicy, i diagnose.ConfigInspection) policyStatus {
	return policyStatus{
		EnforcementIssue: p.EnforcementIssue, InitialSyncPolicy: p.InitialSyncPolicy, Enforcement: projectEnforcement(p.Enforcement),
		ReadStartedAt: p.ReadStartedAt.Value, LastWrite: p.LastWrite,
		configStatus: configResourceStatus(p.ConfigResource, i), ConnectionName: p.ConnectionName,
		Path: shared.PolicyPath(p.PolicyName), OpenBaoNamespace: p.OpenBaoNamespace,
		DriftPolicy: p.DriftPolicy, DeletionPolicy: p.DeletionPolicy,
	}
}

func projectConfigConnection(c shared.ConfigConnection, i diagnose.ConfigInspection) connectionStatus {
	return connectionStatus{
		configStatus: configResourceStatus(c.ConfigResource, i), ClusterID: c.ClusterID, DefaultDriftPolicy: c.DefaultDriftPolicy,
	}
}

func projectComparison(c *shared.PolicyComparison) *configComparison {
	if c == nil {
		return nil
	}
	return &configComparison{
		Action: c.Action, EffectiveDriftPolicy: c.EffectiveDriftPolicy,
		DifferingFields: c.DifferingFields, UnverifiedFields: c.UnverifiedFields,
		ConnectionUID: c.ConnectionUID, ConnectionGeneration: c.ConnectionGeneration.Value,
		ClusterID: c.ClusterID, OpenBaoNamespace: c.OpenBaoNamespace, Path: c.Path,
	}
}

func configEnvelope(command string, s collect.ConfigSnapshot) envelope {
	scope := reportScope{
		reportInterval: reportInterval{s.StartedAt, s.CompletedAt}, Collection: s.Collection,
		Target: reportTarget{Target: s.Target, Kind: string(s.Kind), ConnectionName: s.ConnectionName, ConnectionUID: s.ConnectionUID},
	}
	result := newEnvelope(command, scope, s.ResultCode)
	if s.Reason != "" {
		result.Reason = s.Reason
		if result.ExitCode == 3 {
			result.missing(s.Reason)
		}
	}
	return result
}

// inspectConfig keeps the first policy when the selected connection or the
// confirmation GET fails. A reported comparison is never a verified match.
func inspectConfig(command string, s collect.ConfigSnapshot, options diagnose.ConfigOptions) configReport {
	r := configReport{envelope: configEnvelope(command, s), configFacts: configFacts{
		APIVersion: string(adapter.ConfigV1Alpha1), ReferenceTime: &options.ReferenceTime, MaxAge: options.MaxAge.String(),
	}}
	var selected *shared.ConfigConnection
	if len(s.Input.Connection.Observations) == 1 {
		selected = &s.Input.Connection.Observations[0]
		inspection := diagnose.InspectConnection(*selected, options)
		connection := projectConfigConnection(*selected, inspection)
		r.Connection = &connection
		r.addFindings(inspection.Findings)
		r.missing(inspection.Missing...)
	}
	if len(s.Input.Policy.Observations) == 1 {
		policy := s.Input.Policy.Observations[0]
		if len(s.Input.Confirm.Observations) == 1 && s.ResultCode == "completed" {
			first := policy.Enforcement
			policy = s.Input.Confirm.Observations[0]
			if first != nil && first.State == shared.EnforcementHeld &&
				(policy.Enforcement == nil || first.Reason != policy.Enforcement.Reason) {
				r.FirstHoldReason = first.Reason
			}
		}
		inspection := diagnose.InspectPolicy(policy, selected, options)
		status := projectConfigPolicy(policy, inspection)
		r.Policy = &status
		r.Comparison = projectComparison(policy.Comparison)
		r.addFindings(inspection.Findings)
		r.missing(inspection.Missing...)
	}
	return r
}

func adoptionReport(
	command string,
	s collect.ConfigSnapshot,
	options diagnose.ConfigOptions,
	assessment diagnose.ConfigAssessment,
) configReport {
	r := inspectConfig(command, s, options)
	r.ExpectedMode = options.ExpectedMode
	r.Established = new(assessment.Established)
	if !s.Input.Inventory.ExportedAt.IsZero() {
		r.Inventory = &s.Input.Inventory
	}
	// Preserve the collection result for an absent initial target. A failed
	// binding or confirmation still belongs to the selected policy assessment.
	if r.ResultCode == "not_found" {
		return r
	}
	r.ResultCode, r.Reason, r.ExitCode = string(assessment.State), assessment.Reason, 3
	switch assessment.State {
	case diagnose.ConfigMatching:
		r.ExitCode = 0
	case diagnose.ConfigChanges:
		r.ExitCode = 2
	case diagnose.ConfigUnknown, diagnose.ConfigUnverified:
		r.missing(assessment.Reason)
	}
	return r
}

type configExclusion struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Reason    string `json:"reason"`
}

func exclusions(rows []shared.ConfigRejection) []configExclusion {
	var result []configExclusion
	for _, row := range rows {
		id := row.Reference.Identity
		result = append(result, configExclusion{Namespace: id.Namespace, Name: id.Name, Reason: string(row.Reason)})
	}
	return result
}

// The v1 reason describes a difference. It does not imply a write in Observe.
func configV1Reason(reason string) string {
	if reason == "observe_drift" {
		return "write_pending"
	}
	return reason
}

func (r configReport) v1() configReport {
	r.Reason = configV1Reason(r.Reason)
	if r.Verification != nil {
		v := *r.Verification
		v.Reason = configV1Reason(v.Reason)
		r.Verification = &v
	}
	return r
}

type configDependents struct {
	Excluded   []configExclusion `json:"excluded,omitempty"`
	Confirmed  []policyStatus    `json:"confirmed"`
	Unverified []policyStatus    `json:"unverified"`
	Complete   bool              `json:"complete"`
	Reason     string            `json:"reason,omitempty"`
}

func (r *configReport) dependents(s collect.ConfigSnapshot, options diagnose.ConfigOptions) {
	if len(s.Input.Connection.Observations) != 1 {
		return
	}
	connection := s.Input.Connection.Observations[0]
	group := diagnose.PolicyDependents(connection, s.Policies)
	r.Dependents = &configDependents{
		Excluded:   exclusions(group.Rejections),
		Confirmed:  []policyStatus{},
		Unverified: []policyStatus{},
		Complete:   group.Complete,
		Reason:     group.Reason,
	}
	for _, policy := range group.Confirmed {
		inspection := diagnose.InspectPolicy(policy, &connection, options)
		r.Dependents.Confirmed = append(r.Dependents.Confirmed, projectConfigPolicy(policy, inspection))
		r.addFindings(inspection.Findings)
		r.missing(inspection.Missing...)
	}
	for _, policy := range group.Unverified {
		inspection := diagnose.InspectPolicy(policy, nil, options)
		r.Dependents.Unverified = append(r.Dependents.Unverified, projectConfigPolicy(policy, inspection))
		r.missing("dependent_binding_unconfirmed")
	}
	if !group.Complete {
		r.incomplete(group.Reason)
	}
}

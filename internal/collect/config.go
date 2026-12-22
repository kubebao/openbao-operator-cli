package collect

import (
	"context"
	"errors"
	"time"

	"github.com/kubebao/openbao-operator-client/adapter"
	clientcollect "github.com/kubebao/openbao-operator-client/collect"
	"github.com/kubebao/openbao-operator-client/diagnose"
	shared "github.com/kubebao/openbao-operator-client/evidence"

	"github.com/kubebao/openbao-operator-cli/internal/evidence"
)

type ConfigKind string

const (
	Policy      ConfigKind = "OpenBaoPolicy"
	Connection  ConfigKind = "OpenBaoConnection"
	ConfigGroup            = "config.kubebao.org"
)

// ConfigSnapshot contains one collection only. An absent observation never
// falls back to a comparison or identity from a previous poll.
type ConfigSnapshot struct {
	StartedAt      time.Time
	CompletedAt    time.Time
	Target         evidence.Target
	Kind           ConfigKind
	ConnectionName string
	ConnectionUID  string
	Collection     []evidence.Step
	ResultCode     string
	Reason         string
	Input          diagnose.ConfigInput
	Policies       diagnose.ResourceInput[shared.ConfigPolicy]
	Connections    diagnose.ResourceInput[shared.ConfigConnection]
}

// ConfigClient retains only identities across samples. All GET names come
// from the caller or a validated inventory, never from a resource reference.
type ConfigClient struct {
	client         *Client
	kind           ConfigKind
	connectionName string
	connectionUID  string
}

func NewConfigClient(options Options, kind ConfigKind, connection string) (*ConfigClient, error) {
	if !shared.ValidConfigName(options.Name) || kind != Policy && kind != Connection {
		return nil, errors.New("select policy/NAME or connection/NAME with a valid Kubernetes name")
	}
	if connection != "" && (kind != Policy || !shared.ValidConfigName(connection)) {
		return nil, errors.New("--connection requires a policy and a valid namespaced connection name")
	}
	client, err := configClient(options)
	if err != nil {
		return nil, err
	}
	return &ConfigClient{client: client, kind: kind, connectionName: connection}, nil
}

func configClient(options Options) (*Client, error) {
	if options.APIGroup != "" {
		return nil, errors.New("--api-group applies only to lifecycle resources")
	}
	client, err := newClient(options)
	if err != nil {
		return nil, err
	}
	client.target.APIGroup, client.target.APIVersion = ConfigGroup, string(adapter.ConfigV1Alpha1)
	return client, nil
}

func (c *ConfigClient) Namespace() string { return c.client.target.Namespace }

func (c *ConfigClient) Collect(ctx context.Context, dependents bool) ConfigSnapshot {
	ctx, cancel := context.WithTimeout(ctx, c.client.timeout)
	defer cancel()
	s := ConfigSnapshot{
		StartedAt: time.Now().UTC(), Kind: c.kind, Target: c.client.target, ConnectionName: c.connectionName,
		ConnectionUID: c.connectionUID, ResultCode: "completed", Collection: []evidence.Step{},
	}
	if c.kind == Policy {
		c.readPolicy(ctx, &s)
	} else if c.readConnection(ctx, &s, s.Target.Name, s.Target.UID) && dependents {
		c.client.listConfig(ctx, &s, Policy, false)
	}
	s.CompletedAt = time.Now().UTC()
	return s
}

func (c *ConfigClient) readPolicy(ctx context.Context, s *ConfigSnapshot) {
	request := c.client.request(adapter.ConfigV1Alpha1, ConfigGroup, "v1alpha1", "openbaopolicies", shared.ReadGet)
	request.ExpectedUID = s.Target.UID
	s.Input.Policy = configRead(ctx, request, c.client.shared.ConfigPolicy)
	if !s.named("policy", s.Input.Policy.Collection, len(s.Input.Policy.Observations)) {
		return
	}
	policy := s.Input.Policy.Observations[0]
	s.pin(policy.ConfigResource, &c.client.target.UID)
	if c.connectionName == "" {
		return
	}
	if reason := diagnose.PolicyBinding(policy, c.connectionName); reason != "" {
		s.ResultCode, s.Reason = "incomplete", reason
		return
	}
	if !c.readConnection(ctx, s, c.connectionName, c.connectionUID) {
		return
	}
	request.ExpectedUID = s.Target.UID
	s.Input.Confirm = configRead(ctx, request, c.client.shared.ConfigPolicy)
	if !s.named("confirmation", s.Input.Confirm.Collection, len(s.Input.Confirm.Observations)) {
		return
	}
	last := s.Input.Confirm.Observations[0]
	s.record(last.ConfigResource)
	if reason := diagnose.PolicyBinding(last, c.connectionName); reason != "" {
		s.ResultCode, s.Reason = "incomplete", reason
	} else if policy.Generation.Value != nil && last.Generation.Value != nil && *policy.Generation.Value != *last.Generation.Value {
		s.ResultCode, s.Reason = "incomplete", "policy_changed"
	}
}

func (c *ConfigClient) readConnection(ctx context.Context, s *ConfigSnapshot, name, uid string) bool {
	request := c.client.request(adapter.ConfigV1Alpha1, ConfigGroup, "v1alpha1", "openbaoconnections", shared.ReadGet)
	request.Scope.Name, request.ExpectedUID = name, uid
	s.Input.Connection = configRead(ctx, request, c.client.shared.ConfigConnection)
	if !s.named("connection", s.Input.Connection.Collection, len(s.Input.Connection.Observations)) {
		return false
	}
	connection := s.Input.Connection.Observations[0]
	if c.kind == Connection {
		s.pin(connection.ConfigResource, &c.client.target.UID)
	} else {
		s.record(connection.ConfigResource)
		c.connectionUID = connection.Reference.Identity.UID
		s.ConnectionUID = c.connectionUID
	}
	return true
}

func (s *ConfigSnapshot) named(label string, read shared.Collection, count int) bool {
	s.Collection = append(s.Collection, collectionStep(read))
	if read.Outcome == shared.CollectionComplete && count == 1 {
		return true
	}
	s.ResultCode, s.Reason = "incomplete", label+"_"+string(read.Outcome)
	if read.Outcome == shared.CollectionNotFound && s.Target.UID == "" {
		s.ResultCode, s.Reason = "not_found", label+"_not_found"
	}
	if read.Outcome == shared.CollectionComplete {
		s.Reason = label + "_ambiguous"
	}
	return false
}

func (s *ConfigSnapshot) pin(resource shared.ConfigResource, uid *string) {
	s.record(resource)
	*uid = resource.Reference.Identity.UID
	s.Target.UID = *uid
}

func (s *ConfigSnapshot) record(resource shared.ConfigResource) {
	step := &s.Collection[len(s.Collection)-1]
	step.UID, step.Generation = resource.Reference.Identity.UID, resource.Generation.Value
}

func ConfigList(ctx context.Context, access Options, kind ConfigKind, all bool) (ConfigSnapshot, error) {
	if access.Name != "" || kind != Policy && kind != Connection {
		return ConfigSnapshot{}, errors.New("select policies or connections for a configuration list")
	}
	client, err := configClient(access)
	if err != nil {
		return ConfigSnapshot{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, access.RequestTimeout)
	defer cancel()
	s := ConfigSnapshot{StartedAt: time.Now().UTC(), Kind: kind, Target: client.target, ResultCode: "completed"}
	if all {
		s.Target.Namespace = ""
	}
	client.listConfig(ctx, &s, kind, all)
	s.CompletedAt = time.Now().UTC()
	return s, nil
}

func (c *Client) listConfig(ctx context.Context, s *ConfigSnapshot, kind ConfigKind, all bool) {
	request := c.request(adapter.ConfigV1Alpha1, ConfigGroup, "v1alpha1", "openbaopolicies", shared.ReadList)
	if all {
		request.Scope.Namespace, request.AllowAllNamespaces = "", true
	}
	var read shared.Collection
	label := "policies"
	if kind == Policy {
		s.Policies = configRead(ctx, request, c.shared.ConfigPolicies)
		read = s.Policies.Collection
	} else {
		label, request.Scope.Resource = "connections", "openbaoconnections"
		s.Connections = configRead(ctx, request, c.shared.ConfigConnections)
		read = s.Connections.Collection
	}
	s.Collection = append(s.Collection, collectionStep(read))
	if read.Outcome != shared.CollectionComplete {
		s.ResultCode, s.Reason = "incomplete", label+"_"+string(read.Outcome)
	}
}

func configRead[T any](ctx context.Context, request clientcollect.Request,
	get func(context.Context, clientcollect.Request) (clientcollect.Result[T], error),
) diagnose.ResourceInput[T] {
	result, err := get(ctx, request)
	if err != nil {
		return diagnose.ResourceInput[T]{Collection: shared.Collection{Scope: request.Scope, Outcome: shared.CollectionNotCollected}}
	}
	return diagnose.ResourceInput[T]{Collection: result.Collection, Observations: result.Observations}
}

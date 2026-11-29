package linter_test

import (
	"context"
	"testing"

	"github.com/speakeasy-api/openapi/linter"
	"github.com/speakeasy-api/openapi/validation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type panickingRule struct{}

func (r *panickingRule) ID() string                           { return "test-panicking-rule" }
func (r *panickingRule) Category() string                     { return "test" }
func (r *panickingRule) Description() string                  { return "test rule that panics" }
func (r *panickingRule) Summary() string                      { return "test rule that panics" }
func (r *panickingRule) Link() string                         { return "" }
func (r *panickingRule) DefaultSeverity() validation.Severity { return validation.SeverityError }
func (r *panickingRule) Versions() []string                   { return nil }
func (r *panickingRule) Run(_ context.Context, _ *linter.DocumentInfo[string], _ *linter.RuleConfig) []error {
	panic("unexpected nil dereference")
}

func TestLinter_RecoversRulePanic(t *testing.T) {
	t.Parallel()

	registry := linter.NewRegistry[string]()
	registry.Register(&panickingRule{})

	cfg := &linter.Config{
		Extends: []string{"all"},
	}

	l := linter.NewLinter(cfg, registry)
	doc := "test"
	out, err := l.Lint(context.Background(), linter.NewDocumentInfo(doc, "spec.yaml"), nil, nil)
	require.NoError(t, err)
	require.NotNil(t, out)
	require.Len(t, out.Results, 1)

	var vErr *validation.Error
	require.ErrorAs(t, out.Results[0], &vErr)
	assert.Equal(t, "test-panicking-rule", vErr.Rule)
	assert.Equal(t, validation.SeverityError, vErr.Severity)
	assert.Contains(t, vErr.UnderlyingError.Error(), "panicked")
	assert.Contains(t, vErr.UnderlyingError.Error(), "panickingRule")
}

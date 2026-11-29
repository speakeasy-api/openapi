package linter

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"runtime/debug"
	"sort"
	"sync"

	"github.com/speakeasy-api/openapi/linter/format"
	"github.com/speakeasy-api/openapi/validation"
)

// Linter is the main linting engine
type Linter[T any] struct {
	config    *Config
	registry  *Registry[T]
	overrides map[string]ruleOverride
	filters   []matchFilter
}

type ruleOverride struct {
	present  bool
	severity *validation.Severity
	disabled *bool
}

type matchFilter struct {
	ruleID   string
	pattern  *regexp.Regexp
	severity *validation.Severity
	disabled *bool
}

// NewLinter creates a new linter with the given configuration
func NewLinter[T any](config *Config, registry *Registry[T]) *Linter[T] {
	l := &Linter[T]{
		config:   config,
		registry: registry,
	}
	l.overrides = l.buildOverrides()
	l.filters = l.buildMatchFilters()
	return l
}

// Registry returns the rule registry for documentation generation
func (l *Linter[T]) Registry() *Registry[T] {
	return l.registry
}

// Lint runs all configured rules against the document
func (l *Linter[T]) Lint(ctx context.Context, docInfo *DocumentInfo[T], preExistingErrors []error, opts *LintOptions) (*Output, error) {
	var allErrs []error

	if len(preExistingErrors) > 0 {
		allErrs = append(allErrs, preExistingErrors...)
	}

	// Run lint rules - these also return validation.Error instances
	lintErrs := l.runRules(ctx, docInfo, opts)
	allErrs = append(allErrs, lintErrs...)

	// Apply severity overrides from config
	allErrs = l.applySeverityOverrides(allErrs)

	allErrs = l.FilterErrors(allErrs)

	// Sort errors by location
	validation.SortValidationErrors(allErrs)

	// Format output
	return l.formatOutput(allErrs), nil
}

func (l *Linter[T]) runRules(ctx context.Context, docInfo *DocumentInfo[T], opts *LintOptions) []error {
	// Determine enabled rules
	enabledRules := l.getEnabledRules()

	type ruleJob struct {
		ruleID string
		runner RuleRunner[T]
		config RuleConfig
	}

	// Pre-filter rules and build job list
	var jobs []ruleJob
	for _, rule := range enabledRules {
		ruleID := rule.ID()
		ruleConfig := l.getRuleConfig(ruleID)

		// Skip if disabled (though getEnabledRules should handle this, double check)
		if ruleConfig.Enabled != nil && !*ruleConfig.Enabled {
			continue
		}

		// Filter rules based on version if VersionFilter is set
		if opts != nil && opts.VersionFilter != nil && *opts.VersionFilter != "" {
			ruleVersions := rule.Versions()
			// If rule specifies versions, check if current version matches
			if len(ruleVersions) > 0 {
				versionMatches := false
				for _, ruleVersion := range ruleVersions {
					// Match against rule's supported versions
					// Support both "3.1" and "3.1.0" formats
					if ruleVersion == *opts.VersionFilter ||
						(len(*opts.VersionFilter) > len(ruleVersion) &&
							(*opts.VersionFilter)[:len(ruleVersion)] == ruleVersion) {
						versionMatches = true
						break
					}
				}
				if !versionMatches {
					continue // Skip this rule - doesn't apply to this version
				}
			}
			// If rule.Versions() is nil/empty, it applies to all versions
		}

		// Set resolve options if provided
		if opts != nil && opts.ResolveOptions != nil {
			resolveOpts := *opts.ResolveOptions
			// Set document location as target location if not already set
			if resolveOpts.TargetLocation == "" && docInfo.Location != "" {
				resolveOpts.TargetLocation = docInfo.Location
			}
			ruleConfig.ResolveOptions = &resolveOpts
		}

		jobs = append(jobs, ruleJob{ruleID: ruleID, runner: rule, config: ruleConfig})
	}

	// Each goroutine writes to its own slot — no mutex needed
	results := make([][]error, len(jobs))
	var wg sync.WaitGroup

	for i, job := range jobs {
		wg.Add(1)
		go func(idx int, ruleID string, r RuleRunner[T], cfg RuleConfig) {
			defer wg.Done()
			defer func() {
				if recovered := recover(); recovered != nil {
					results[idx] = []error{
						&validation.Error{
							UnderlyingError: fmt.Errorf("rule panicked: %v\n%s", recovered, debug.Stack()),
							Severity:        validation.SeverityError,
							Rule:            ruleID,
						},
					}
				}
			}()
			results[idx] = r.Run(ctx, docInfo, &cfg)
		}(i, job.ruleID, job.runner, job.config)
	}

	wg.Wait()

	// Merge results lock-free
	var totalLen int
	for _, r := range results {
		totalLen += len(r)
	}
	errs := make([]error, 0, totalLen)
	for _, r := range results {
		errs = append(errs, r...)
	}
	return errs
}

func (l *Linter[T]) getEnabledRules() []RuleRunner[T] {
	// Start with all rules if "all" is extended (default)
	// Or specific rulesets

	// For now, simple implementation: check config for enabled rules
	// If config.Extends contains "all", include all rules unless disabled

	// Map to track enabled status: ruleID -> enabled
	ruleStatus := make(map[string]bool)

	// Apply rulesets
	for _, ruleset := range l.config.Extends {
		if ids, ok := l.registry.GetRuleset(ruleset); ok {
			for _, id := range ids {
				ruleStatus[id] = true
			}
		}
	}

	// Apply category config
	// Category config overrides ruleset config but is overridden by individual rule config
	for _, rule := range l.registry.AllRules() {
		if catConfig, ok := l.config.Categories[rule.Category()]; ok {
			if catConfig.Enabled != nil {
				ruleStatus[rule.ID()] = *catConfig.Enabled
			}
		}
	}

	// Apply rule config from list entries without match
	for id, override := range l.overrides {
		if override.disabled != nil {
			ruleStatus[id] = !*override.disabled
			continue
		}
		if override.present {
			ruleStatus[id] = true
		}
	}

	var enabled []RuleRunner[T]
	for id, enabledFlag := range ruleStatus {
		if enabledFlag {
			if rule, ok := l.registry.GetRule(id); ok {
				enabled = append(enabled, rule)
			}
		}
	}

	// Sort for deterministic order
	sort.Slice(enabled, func(i, j int) bool {
		return enabled[i].ID() < enabled[j].ID()
	})

	return enabled
}

func (l *Linter[T]) getRuleConfig(ruleID string) RuleConfig {
	// Start with default config
	config := RuleConfig{}

	// Apply category config
	if rule, ok := l.registry.GetRule(ruleID); ok {
		if catConfig, ok := l.config.Categories[rule.Category()]; ok {
			if catConfig.Severity != nil {
				config.Severity = catConfig.Severity
			}
		}
	}

	// Apply rule config from list entries without match
	if override, ok := l.overrides[ruleID]; ok {
		if override.severity != nil {
			config.Severity = override.severity
		}
		if override.disabled != nil {
			enabled := !*override.disabled
			config.Enabled = &enabled
		}
	}

	return config
}

func (l *Linter[T]) applySeverityOverrides(errs []error) []error {
	for _, err := range errs {
		var vErr *validation.Error
		if errors.As(err, &vErr) {
			config := l.getRuleConfig(vErr.Rule)
			if config.Severity != nil {
				vErr.Severity = *config.Severity
			}
		}
	}
	return errs
}

// FilterErrors applies rule-level overrides and match filters to any errors.
func (l *Linter[T]) FilterErrors(errs []error) []error {
	var filtered []error
	for _, err := range errs {
		var vErr *validation.Error
		if !errors.As(err, &vErr) {
			filtered = append(filtered, err)
			continue
		}

		updatedErr, include := applyMatchFilters(vErr, l.filters)
		if include {
			filtered = append(filtered, updatedErr)
		}
	}

	return filtered
}

func (l *Linter[T]) formatOutput(errs []error) *Output {
	return &Output{
		Results: errs,
		Format:  l.config.OutputFormat,
	}
}

func (l *Linter[T]) buildOverrides() map[string]ruleOverride {
	overrides := make(map[string]ruleOverride)
	for _, entry := range l.config.Rules {
		if entry.Match != nil {
			continue
		}
		if entry.ID == "" {
			continue
		}
		override := overrides[entry.ID]
		override.present = true
		if entry.Severity != nil {
			override.severity = entry.Severity
		}
		if entry.Disabled != nil {
			override.disabled = entry.Disabled
		}
		overrides[entry.ID] = override
	}
	return overrides
}

func (l *Linter[T]) buildMatchFilters() []matchFilter {
	var filters []matchFilter
	for _, entry := range l.config.Rules {
		if entry.ID == "" {
			continue
		}

		if entry.Match == nil {
			if entry.Severity == nil && entry.Disabled == nil {
				continue
			}
			filters = append(filters, matchFilter{
				ruleID:   entry.ID,
				pattern:  nil,
				severity: entry.Severity,
				disabled: entry.Disabled,
			})
			continue
		}
		filters = append(filters, matchFilter{
			ruleID:   entry.ID,
			pattern:  entry.Match,
			severity: entry.Severity,
			disabled: entry.Disabled,
		})
	}
	return filters
}

func applyMatchFilters(vErr *validation.Error, filters []matchFilter) (*validation.Error, bool) {
	var (
		matched  bool
		severity *validation.Severity
		disabled *bool
	)

	message := ""
	if vErr.UnderlyingError != nil {
		message = vErr.UnderlyingError.Error()
	}

	for _, filter := range filters {
		if filter.ruleID != "" && filter.ruleID != vErr.Rule {
			continue
		}
		if filter.pattern != nil && !filter.pattern.MatchString(message) {
			continue
		}

		matched = true
		if filter.severity != nil {
			severity = filter.severity
		}
		if filter.disabled != nil {
			disabled = filter.disabled
		}
	}

	if !matched {
		return vErr, true
	}

	if disabled != nil && *disabled {
		return nil, false
	}

	if severity != nil {
		modifiedErr := *vErr
		modifiedErr.Severity = *severity
		return &modifiedErr, true
	}

	return vErr, true
}

// Output represents the result of linting
type Output struct {
	Results []error
	Format  OutputFormat
}

func (o *Output) HasErrors() bool {
	for _, err := range o.Results {
		var vErr *validation.Error
		if errors.As(err, &vErr) {
			if vErr.Severity == validation.SeverityError {
				return true
			}
		} else {
			// Non-validation errors are treated as errors
			return true
		}
	}
	return false
}

func (o *Output) ErrorCount() int {
	count := 0
	for _, err := range o.Results {
		var vErr *validation.Error
		if errors.As(err, &vErr) {
			if vErr.Severity == validation.SeverityError {
				count++
			}
		} else {
			count++
		}
	}
	return count
}

func (o *Output) FormatText() string {
	f := format.NewTextFormatter()
	s, _ := f.Format(o.Results)
	return s
}

func (o *Output) FormatJSON() string {
	f := format.NewJSONFormatter()
	s, _ := f.Format(o.Results)
	return s
}

func (o *Output) FormatSummary() string {
	f := format.NewSummaryFormatter()
	s, _ := f.Format(o.Results)
	return s
}

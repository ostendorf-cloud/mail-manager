// SPDX-License-Identifier: Elastic-2.0

// Package metrics holds the counters of the domain. No label holds anything of a mail.
package metrics

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// The results a counter distinguishes.
var (
	syncResults    = []string{"ok", "failed", "sign_in_failed"}
	summaryResults = []string{"ok", "unusable", "provider_error"}
	actionResults  = []string{"done", "failed", "obsolete"}
	cleanupResults = []string{"done", "failed"}
	runResults     = []string{"done", "failed"}
	replyResults   = []string{"ok", "unusable", "provider_error"}
	pushResults    = []string{"ok", "failed", "gone"}
)

// Metrics counts syncs, summaries, actions, cleanups, runs of rules, replies and notifications.
type Metrics struct {
	syncs, messages, summaries, actions, cleanups, runs, replies, notifications metric.Int64Counter
}

// New makes the counters and sets every series to 0.
func New(ctx context.Context, provider metric.MeterProvider) (*Metrics, error) {
	meter := provider.Meter("github.com/ostendorf-cloud/mail-manager")
	m := &Metrics{}
	for _, c := range []struct {
		to                      *metric.Int64Counter
		name, description, unit string
	}{
		{&m.syncs, "mail_manager.syncs", "Looks for new mail.", "{sync}"},
		{&m.messages, "mail_manager.messages", "Mails that were new.", "{message}"},
		{&m.summaries, "mail_manager.summaries", "Requests to the model.", "{request}"},
		{&m.actions, "mail_manager.actions", "Actions that ended.", "{action}"},
		{&m.cleanups, "mail_manager.cleanups", "Cleanups that ended.", "{cleanup}"},
		{&m.runs, "mail_manager.rule_runs", "Runs of a rule over an inbox that ended.", "{run}"},
		{&m.replies, "mail_manager.replies", "Replies asked from the model.", "{request}"},
		{&m.notifications, "mail_manager.notifications", "Web pushes sent to a browser.", "{push}"},
	} {
		counter, err := meter.Int64Counter(c.name, metric.WithDescription(c.description), metric.WithUnit(c.unit))
		if err != nil {
			return nil, fmt.Errorf("counter %s: %w", c.name, err)
		}
		*c.to = counter
	}
	for counter, results := range map[metric.Int64Counter][]string{m.syncs: syncResults, m.summaries: summaryResults, m.actions: actionResults, m.cleanups: cleanupResults, m.runs: runResults, m.replies: replyResults, m.notifications: pushResults} {
		for _, result := range results {
			counter.Add(ctx, 0, label(result))
		}
	}
	m.messages.Add(ctx, 0)
	return m, nil
}

func label(result string) metric.MeasurementOption {
	return metric.WithAttributes(attribute.String("result", result))
}

// Sync counts one look for new mail.
func (m *Metrics) Sync(ctx context.Context, result string) { m.syncs.Add(ctx, 1, label(result)) }

// Messages counts new mails.
func (m *Metrics) Messages(ctx context.Context, n int) { m.messages.Add(ctx, int64(n)) }

// Summary counts one request to the model.
func (m *Metrics) Summary(ctx context.Context, result string) { m.summaries.Add(ctx, 1, label(result)) }

// Reply counts one reply a person asked the model for.
func (m *Metrics) Reply(ctx context.Context, result string) { m.replies.Add(ctx, 1, label(result)) }

// Notification counts one web push to one browser.
func (m *Metrics) Notification(ctx context.Context, result string) {
	m.notifications.Add(ctx, 1, label(result))
}

// Action counts one action that ended.
func (m *Metrics) Action(ctx context.Context, result string) { m.actions.Add(ctx, 1, label(result)) }

// Cleanup counts one cleanup that ended.
func (m *Metrics) Cleanup(ctx context.Context, result string) { m.cleanups.Add(ctx, 1, label(result)) }

// RuleRun counts one run of a rule that ended.
func (m *Metrics) RuleRun(ctx context.Context, result string) { m.runs.Add(ctx, 1, label(result)) }

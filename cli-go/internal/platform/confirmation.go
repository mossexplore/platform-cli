package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

// A plan is local to one command in an invocation. Never cache approvals with environment rules.
type Plan struct {
	Title, Display, Target, Impact string
	Items                          []string
}
type Challenge struct {
	Plan
	Command, Channel, ID, Invocation, Environment, Tenant, Username, BusinessID, Platform, Risk string
	Deadline                                                                                    time.Time
}
type ConfirmationError struct{ Code, Message string }

func (e *ConfirmationError) Error() string { return e.Message }
func (e *ConfirmationError) Unwrap() error { return ErrPermissionDenied }

var Expired = &ConfirmationError{"USER_CONFIRMATION_EXPIRED", "本次确认已过期，命令未执行。请重新执行命令。"}
var scopeChanged = &ConfirmationError{"CONFIRM_SCOPE_CHANGED", "确认范围或权限已变化，操作已停止，请重新核对"}
var reportFailed = &ConfirmationError{"CONFIRM_REPORT_FAILED", "无法确认审批回执，已停止执行，请检查权限服务"}
var invalidPolicy = &ConfirmationError{"CLI_PROTOCOL_UNSUPPORTED", "权限服务未返回有效的确认策略，请先升级权限服务并核对配置"}

func denial(reason string) error {
	switch reason {
	case "CONTROLLED_COMMAND_DENIED":
		return &ConfirmationError{reason, "未获得当前环境的受控命令执行权限，请联系管理员"}
	case "EXECUTION_CHANNEL_DENIED":
		return &ConfirmationError{reason, "当前执行渠道未知或未授权，请联系管理员"}
	case "USER_CONFIRMATION_EXPIRED":
		return Expired
	case "CONFIRM_SCOPE_CHANGED", "CONFIRM_NOT_APPROVED", "CONFIRM_ID_REQUIRED":
		return scopeChanged
	}
	return ErrPermissionDenied
}

type approval struct {
	Challenge
	grant, revision          int
	decision                 string
	started                  bool
	total, succeeded, failed int
}
type accessResponse struct {
	Ticket                                           *KBTicket `json:"kb_ticket"`
	Reason, Username, Environment, Protocol, Command string
	Allowed                                          *bool
	Required                                         *bool           `json:"require_confirm"`
	Policy                                           json.RawMessage `json:"command_policy"`
	Channel                                          string          `json:"execution_channel"`
	ID                                               string          `json:"confirmation_id"`
	Grant                                            *int            `json:"grant_revision"`
	Business                                         string          `json:"business_id"`
	Expires                                          string          `json:"expires_at"`
}

func (i *invocation) accept(result accessResponse, profile localstate.Profile, command, business string) error {
	var policy localstate.Policy
	if result.Protocol != "2" || result.Required == nil || json.Unmarshal(result.Policy, &policy) != nil || !policy.ValidOnline(profile) {
		return invalidPolicy
	}
	path := "ml " + command
	if i.policy == nil {
		i.policy = &policy
	} else if *i.policy.Revision != *policy.Revision || i.policy.Risk != policy.Risk {
		return scopeChanged
	}
	old, seen := i.approvals[command]
	if localstate.Denied(command, policy.Deny) || localstate.Denied(command, policy.Confirm) != *result.Required {
		return invalidPolicy
	}
	if !*result.Required {
		if result.Reason != "" && result.Reason != "ALLOWED" {
			return invalidPolicy
		}
		if old != nil || result.ID != "" || result.Grant != nil || result.Expires != "" || result.Channel != "" {
			return scopeChanged
		}
		i.approvals[command] = nil
		return nil
	}
	deadline, err := time.Parse(time.RFC3339, result.Expires)
	if err != nil || result.Grant == nil || *result.Grant < 0 || strings.TrimSpace(result.ID) == "" || len(result.ID) > 40 ||
		result.Command != path || result.Business != business || result.Channel != i.channel || (i.channel != "terminal" && i.channel != "dsh") ||
		deadline.After(time.Now().Add(11*time.Minute)) || i.installation == "" {
		return invalidPolicy
	}
	if !time.Now().Before(deadline) {
		return Expired
	}
	if seen {
		if old == nil || old.ID != result.ID || old.grant != *result.Grant || old.revision != *policy.Revision || !deadline.Equal(old.Deadline) || result.Reason != "CONFIRM_APPROVED" || old.decision != "approved" {
			return scopeChanged
		}
		return nil
	}
	if result.Reason != "CONFIRM_REQUIRED" {
		return invalidPolicy
	}
	for _, entry := range i.approvals {
		if entry != nil && entry.ID == result.ID {
			return scopeChanged
		}
	}
	i.approvals[command] = &approval{Challenge: Challenge{Command: path, Channel: i.channel, ID: result.ID, Invocation: i.id, Environment: profile.Name, Username: result.Username, BusinessID: business, Platform: profile.PlatformType, Risk: policy.Risk, Deadline: deadline}, grant: *result.Grant, revision: *policy.Revision, total: 1}
	return nil
}

func (a *API) Controlled() bool { return a.metadata.approvals[a.command] != nil }

// A composite read has one user decision, but every protected command keeps
// its own server-issued ID, decision report, recheck and execution report.
func (a *API) confirmQueries(ctx context.Context) error {
	related := a.session.Related
	if len(related) == 0 {
		return a.Confirm(ctx, Plan{})
	}
	needsPrompt := a.Controlled()
	for _, path := range related {
		if localstate.Denied(path, a.metadata.policy.Confirm) {
			needsPrompt = true
		}
	}
	if !needsPrompt {
		return nil
	}
	var pending []*approval
	if p := a.metadata.approvals[a.command]; p != nil {
		pending = append(pending, p)
	}
	var names []string
	for _, path := range related {
		if err := a.recheck(ctx, path); err != nil {
			return err
		}
		if p := a.metadata.approvals[path]; p != nil {
			pending = append(pending, p)
			names = append(names, p.Command)
		}
	}
	if len(pending) == 0 {
		return scopeChanged
	}
	plan := Plan{}
	if len(names) > 0 {
		plan.Impact = "本次包含的受控关联查询：" + strings.Join(names, "、")
	}
	return a.approveScope(ctx, pending, plan)
}

func (a *API) Confirm(ctx context.Context, plan Plan) error {
	p := a.metadata.approvals[a.command]
	if p == nil || p.started {
		return a.checkDeadline()
	}
	return a.approveScope(ctx, []*approval{p}, plan)
}

func (a *API) approveScope(ctx context.Context, pending []*approval, plan Plan) error {
	if a.session.Prompt == nil || a.preview {
		return scopeChanged
	}
	q := pending[0].Challenge
	q.Command = "ml " + a.command
	q.Plan = plan
	q.Tenant = a.tenant
	for _, p := range pending {
		if p.decision != "" || p.grant != pending[0].grant || p.revision != pending[0].revision {
			return scopeChanged
		}
		if p.Deadline.Before(q.Deadline) {
			q.Deadline = p.Deadline
		}
	}
	if err := a.checkTarget(a.session.Related...); err != nil {
		return err
	}
	if err := a.checkDeadline(); err != nil {
		return err
	}
	if p := a.metadata.approvals[a.command]; p != nil && len(plan.Items) > 0 {
		p.total = len(plan.Items)
	}
	wait, cancel := context.WithDeadline(ctx, q.Deadline)
	decision, err := a.session.Prompt(wait, q)
	cancel()
	if !time.Now().Before(q.Deadline) {
		return Expired
	}
	if ctx.Err() != nil {
		decision, err = "cancelled", ctx.Err()
	}
	if err != nil || decision != "approved" {
		switch decision {
		case "timeout", "cancelled", "host_unavailable", "rejected", "preparation_failed":
		default:
			decision = "host_unavailable"
		}
		for _, p := range pending {
			p.decision = decision
			_ = a.report(context.WithoutCancel(ctx), p, "decision", decision)
		}
		if err == nil {
			err = scopeChanged
		}
		return err
	}
	for _, p := range pending {
		p.decision = "approved"
		if err := a.report(ctx, p, "decision", "approved"); err != nil {
			return err
		}
	}
	// Revalidate the entire displayed scope before any business request.
	for _, path := range append([]string{a.command}, a.session.Related...) {
		if err := a.recheck(ctx, path); err != nil {
			return err
		}
	}
	if p := a.metadata.approvals[a.command]; p != nil {
		return a.startApproval(ctx, a.command, p)
	}
	return a.checkDeadline()
}

func (a *API) startApproval(ctx context.Context, command string, p *approval) error {
	if err := a.checkDeadline(); err != nil {
		return err
	}
	if err := a.report(ctx, p, "execution", "executing"); err != nil {
		return err
	}
	if err := a.checkTarget(command); err != nil {
		return err
	}
	if err := a.checkDeadline(); err != nil {
		return err
	}
	p.started = true
	return nil
}

func (a *API) checkDeadline() error {
	for _, p := range a.metadata.approvals {
		if p != nil && !time.Now().Before(p.Deadline) {
			return Expired
		}
	}
	return nil
}

func (a *API) recheck(ctx context.Context, command string) error {
	if err := a.checkTarget(command); err != nil {
		return err
	}
	err := a.session.requireAccess(ctx, &a.metadata, a.profile, a.Username(), a.businessID, command, a.audit)
	if err != nil {
		return err
	}
	return a.checkTarget(command)
}

func accessBase(s Session) string {
	base := strings.TrimRight(s.Config.Access.URL, "/")
	if !strings.HasSuffix(base, "/cli-permission") {
		base += "/cli-permission"
	}
	return base + "/api/v1/access/"
}

func (a *API) report(ctx context.Context, p *approval, event, value string) error {
	if err := a.checkTarget(); err != nil {
		return err
	}
	body := map[string]any{"event": event, "confirmation_id": p.ID, "invocation_id": p.Invocation, "username": p.Username,
		"environment": p.Environment, "command": p.Command, "policy_revision": p.revision, "grant_revision": p.grant, "channel": p.Channel}
	if event == "decision" {
		body["decision"] = value
	} else {
		body["execution_status"] = value
		body["succeeded"], body["failed"], body["skipped"] = p.succeeded, p.failed, 0
		remaining := p.total - p.succeeded - p.failed
		if value == "executing" || value == "unknown" {
			remaining = 0
		}
		body["not_executed"] = remaining
	}
	client, err := accessTransport(a.session.Config.Access)
	if err != nil {
		return reportFailed
	}
	defer client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	headers := a.metadata.headers(a.businessID)
	headers.Set("X-CLI-Protocol-Version", "2")
	for attempt := 0; attempt < 2; attempt++ {
		if (value == "approved" || value == "executing") && !time.Now().Before(p.Deadline) {
			return Expired
		}
		status, data, err := requestJSON(ctx, client, http.MethodPost, accessBase(a.session)+"confirm-report", body, headers, "权限服务")
		if status == 410 {
			return Expired
		}
		if err != nil && ctx.Err() == nil && attempt == 0 {
			if err := a.checkTarget(); err != nil {
				return err
			}
			continue
		}
		var ack struct{ Recorded bool }

		if err == nil && status == 200 && json.Unmarshal(data, &ack) == nil && ack.Recorded {
			return nil
		}
		break
	}
	return reportFailed
}

// Preview is set only by audited branches that cannot submit a write.
func (a *API) Preview()  { a.preview = true }
func (a *API) NoTarget() { a.noTarget = true }
func (a *API) CountItem(success bool) {
	if p := a.metadata.approvals[a.command]; p != nil {
		if success {
			p.succeeded++
		} else {
			p.failed++
		}
	}
}
func (a *API) Finish(ctx context.Context, runErr error) error {
	for key, p := range a.metadata.approvals {
		if p == nil {
			continue
		}
		event, value := "execution", "not_executed"
		switch {
		case p.decision == "":
			event, value = "decision", "preparation_failed"
			if a.preview && runErr == nil {
				value = "dry_run_exempt"
			} else if a.noTarget {
				value = "no_target"
			} else if runErr == nil {
				runErr = scopeChanged
			}
		case p.decision != "approved":
			continue
		case p.started:
			if runErr == nil {
				value = "succeeded"
				p.succeeded = p.total
			} else if errors.Is(runErr, Expired) {
				if p.succeeded > 0 {
					value = "partial"
				} else {
					value = "not_executed"
				}
			} else if p.succeeded > 0 {
				value = "partial"
			} else if p.failed > 0 {
				value = "failed"
			} else if isNotExecuted(runErr) {
				value = "not_executed"
			} else {
				value = "unknown"
			}
		}
		if err := a.report(context.WithoutCancel(ctx), p, event, value); err != nil && a.session.Stderr != nil {
			fmt.Fprintf(a.session.Stderr, "[提示] ml %s 的结果回执未确认，请核对实际状态，勿重复执行。\n", key)
		}
	}
	return runErr
}

func isNotExecuted(err error) bool {
	var confirmation *ConfirmationError
	if errors.As(err, &confirmation) && confirmation.Code == "CONFIRM_RESULT_UNKNOWN" {
		return false
	}
	return errors.Is(err, ErrPermissionDenied) || errors.Is(err, ErrTargetChanged)
}

package command

import (
	"errors"

	"github.com/mossexplore/platform-cli/cli-go/internal/edgelogin"
	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

func businessMissing(err error) bool {
	return errors.Is(err, localstate.ErrBusinessUnbound) || errors.Is(err, localstate.ErrSessionBusinessUnbound) || errors.Is(err, localstate.ErrSessionBusinessInvalid)
}

func writeAgentError(cmd *cobra.Command, err error) {
	w, ok := cmd.OutOrStdout().(*output.AgentWriter)
	if !ok || w.Written {
		return
	}
	var connection *edgelogin.ConnectionError
	var policy *platform.ConfirmationError
	var confirm *confirmationError
	var match *matchError
	var tenant *localstate.TenantMatchError
	var templates ambiguousTemplates
	var deployments ambiguousLMDeployments
	var blocks ambiguousServiceDeployments
	var workloads ambiguousWorkloads
	var target *podLogTargetError
	detail := map[string]any{"message": err.Error(), "environment": w.Environment, "retryable": false}
	switch {
	case errors.As(err, &connection):
		detail["code"] = "ENV_UNREACHABLE"
		if connection.Reason == "EDGE_START_FAILED" {
			detail["code"] = "EDGE_START_FAILED"
		}
		detail["reason"] = connection.Reason
		if connection.Port != "" {
			detail["port"] = connection.Port
		}
	case errors.Is(err, errNuwaView):
		detail["code"] = "NUWA_VIEW_UNSUPPORTED"
	case errors.As(err, &policy):
		detail["code"] = policy.Code
	case errors.As(err, &confirm):
		detail["code"] = confirm.code
	case errors.As(err, &target):
		detail["code"] = target.code
		detail["candidates"] = target.candidates
	case errors.As(err, &workloads):
		detail["code"] = "WORKLOAD_AMBIGUOUS"
		detail["candidates"] = workloads
	case errors.As(err, &blocks):
		detail["code"] = "DEPLOYMENT_AMBIGUOUS"
		detail["candidates"] = blocks
	case errors.As(err, &templates):
		detail["code"], detail["candidates"] = "YAML_TEMPLATE_AMBIGUOUS", templates
	case errors.As(err, &deployments):
		detail["code"] = "DEPLOYMENT_AMBIGUOUS"
		detail["candidates"] = deployments
	case errors.As(err, &tenant):
		detail["code"], detail["query"], detail["candidates"] = tenant.Code, tenant.Query, tenant.Candidates
	case errors.As(err, &match):
		detail["code"] = "ENV_NOT_FOUND"
		if len(match.candidates) > 0 {
			detail["code"] = "ENV_AMBIGUOUS"
			detail["candidates"] = match.candidates
		}
	case errors.Is(err, localstate.ErrSessionEnvUnbound):
		detail["code"] = "ENV_NOT_BOUND"
	case errors.Is(err, localstate.ErrAuthRequired):
		detail["code"] = "AUTH_REQUIRED"
		detail["retryable"] = true
	case errors.Is(err, localstate.ErrAuthExpired), errors.Is(err, platform.ErrSessionExpired):
		detail["code"] = "AUTH_EXPIRED"
		detail["retryable"] = true
		detail["refreshRequired"] = errors.Is(err, platform.ErrSessionExpired)
	case businessMissing(err):
		detail["code"] = "BUSINESS_NOT_BOUND"
	case errors.Is(err, platform.ErrPermissionDenied), errors.Is(err, platform.ErrNoAccess):
		detail["code"] = "PERMISSION_DENIED"
	case errors.Is(err, platform.ErrNetwork):
		detail["code"] = "NETWORK_ERROR"
	default:
		return
	}
	_ = output.JSON(&output.AgentWriter{Writer: w.Writer}, map[string]any{"error": detail})
}

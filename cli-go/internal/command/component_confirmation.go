package command

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"os"
	"strings"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const confirmationProtocol = "dsh-confirm-v1"

type confirmationError struct{ code, message string }

func (e *confirmationError) Error() string { return e.message }

var pluginRequired = &confirmationError{"DSH_CONFIRM_PLUGIN_REQUIRED", "无法连接或核验 DSH 确认插件，请检查 WiseRec 插件和 CLI 是否已更新并重启 DSH"}
var confirmationTimeout = &confirmationError{"USER_CONFIRMATION_TIMEOUT", "等待确认超时，已取消组件包查询，请勿自动重试"}

type componentConfirmation struct {
	Protocol    string   `json:"protocol"`
	ID          string   `json:"confirmationId"`
	Session     string   `json:"sessionId"`
	Environment string   `json:"environment"`
	Platform    string   `json:"platform"`
	Username    string   `json:"username"`
	Tenant      string   `json:"tenant"`
	BusinessID  string   `json:"businessId"`
	All         bool     `json:"allBusiness"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Type        string   `json:"type"`
	Page        int      `json:"page"`
	Size        int      `json:"size"`
	Explicit    []string `json:"explicit,omitempty"`
	Output      string   `json:"output,omitempty"`
}

func confirmComponentList(cmd *cobra.Command, api *platform.API, body map[string]any, ask func(context.Context, componentConfirmation) error) error {
	ctx := cmd.Context()
	scope, environment := api.ConfirmationContext()
	if api.Controlled() {
		return api.Confirm(ctx, platform.Plan{})
	}
	if scope.Mode != localstate.SessionModeDSH {
		// An explicit ML_SESSION_ID takes precedence during configuration loading.
		// It must not silently opt a managed DSH shell out of the prompt.
		if strings.TrimSpace(os.Getenv("DSH_SHELL")) == "1" || hasDSHAncestor() {
			return pluginRequired
		}
		return nil
	}
	if scope.ID == "" {
		return pluginRequired
	}
	name, _ := body["name"].(string)
	version, _ := body["version"].(string)
	request := componentConfirmation{
		Protocol: confirmationProtocol, ID: rand.Text(), Session: scope.ID,
		Environment: environment, Platform: api.PlatformType(), Username: api.Username(), Tenant: api.Tenant(), BusinessID: api.BusinessID(),
		All: allBusinessRequested(cmd), Name: name, Version: version, Type: body["runType"].(string), Page: body["pageIndex"].(int), Size: body["pageSize"].(int),
	}
	// Preserve explicit defaults without forwarding arbitrary argv to the host.
	for _, flag := range []string{"type", "page", "page-size"} {
		if cmd.Flags().Changed(flag) {
			request.Explicit = append(request.Explicit, flag)
		}
	}
	if agentRequested(cmd) {
		request.Output = "agent"
	} else if cmd.Flags().Changed("output") {
		request.Output, _ = cmd.Flags().GetString("output")
	}
	if ask == nil {
		ask = requestConfirmation
	}
	if err := ask(ctx, request); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Permissions or the active business may have changed during the prompt.
	if err := api.RequireRelatedCommand(ctx, "component-pkg list"); err != nil {
		return err
	}
	return api.CheckTarget()
}

func requestConfirmation(ctx context.Context, req componentConfirmation) error {
	conn, err := openConfirmationPipe()
	if err != nil {
		return pluginRequired
	}
	defer conn.Close()
	result := make(chan error, 1)
	go func() { result <- exchangeConfirmation(conn, req) }()
	timer := time.NewTimer(65 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return confirmationTimeout
	case err := <-result:
		return err
	}
}

func exchangeConfirmation(conn io.ReadWriter, req componentConfirmation) error {
	data, err := json.Marshal(req)
	if err != nil || len(data) >= 16384 {
		return &confirmationError{"CONFIRM_REQUEST_INVALID", "确认信息过长，请缩短查询条件"}
	}
	if _, err = conn.Write(append(data, '\n')); err != nil {
		return pluginRequired
	}
	line, err := bufio.NewReaderSize(conn, 16384).ReadSlice('\n')
	if err != nil {
		return pluginRequired
	}
	var reply struct {
		Protocol string `json:"protocol"`
		ID       string `json:"confirmationId"`
		Session  string `json:"sessionId"`
		Decision string `json:"decision"`
	}
	if json.Unmarshal(line, &reply) != nil || reply.Protocol != req.Protocol || reply.Session != req.Session || reply.ID != req.ID {
		return pluginRequired
	}
	switch reply.Decision {
	case "approved":
		return nil
	case "rejected":
		return &confirmationError{"USER_CONFIRMATION_REJECTED", "用户已拒绝组件包查询，请勿自动重试"}
	case "timeout":
		return confirmationTimeout
	case "busy":
		return &confirmationError{"CONFIRM_BUSY", "DSH 会话或宿主有待处理的确认，请勿自动重试"}
	case "cancelled":
		return &confirmationError{"USER_CONFIRMATION_CANCELLED", "DSH 会话已停止，已取消组件包查询"}
	default:
		return pluginRequired
	}
}

package command

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

const confirmationProtocol = "dsh-confirm-v1"

type confirmationError struct{ code, message string }

func (e *confirmationError) Error() string { return e.message }

var pluginRequired = &confirmationError{"DSH_CONFIRM_PLUGIN_REQUIRED", "无法连接或核验 DSH 确认插件，请检查 WiseRec 插件和 CLI 是否已更新并重启 DSH"}

var noConsole = &confirmationError{"CONFIRM_CHANNEL_UNAVAILABLE", "需要可交互的终端，无法通过管道或脚本批准本次操作"}
var rejected = &confirmationError{"USER_CONFIRMATION_REJECTED", "未输入完整小写 yes，已取消本次操作"}
var cancelled = &confirmationError{"USER_CONFIRMATION_CANCELLED", "已取消本次操作"}

func (options Options) executionChannel(scope localstate.SessionScope) string {
	raw, hasID := os.LookupEnv("DSH_SESSION_ID")
	shell, hasShell := os.LookupEnv("DSH_SHELL")
	if scope.Mode == localstate.SessionModeInvalid || scope.Err != nil {
		return "unknown"
	}
	if scope.Mode == localstate.SessionModeDSH {
		if scope.ID == "" || raw != scope.ID || strings.TrimSpace(shell) != "1" {
			return "unknown"
		}
		if _, override := os.LookupEnv("ML_SESSION_ID"); override {
			return "unknown"
		}
		return "dsh"
	}
	check := options.checkShell
	if check == nil {
		check = independentShell
	}
	if hasID || hasShell || !check() {
		return "unknown"
	}
	return "terminal"
}

// Declare only read dependencies of this invocation. Authorization is still
// enforced at each call site, including when a lookup is skipped at runtime.
func relatedQueries(cmd *cobra.Command, command string) []string {
	switch command {
	case "kb search":
		var related []string
		if all, _ := cmd.Flags().GetBool("all-kb"); all {
			related = append(related, "kb list")
		}
		if n, _ := cmd.Flags().GetInt("include-content"); n > 0 {
			related = append(related, "kb page show")
		}
		return related
	case "model-build ct exec list", "model-build ct exec detail latest":
		if cmd.Flags().Changed("name") {
			return []string{"model-build ct list"}
		}
	case "model-build exp trial exec detail latest":
		return []string{string(trialExec) + " list", string(trialExec) + " detail"}
	case "model-build exp trial exec logs show", "model-build ct exec logs show":
		return []string{strings.TrimSuffix(command, " logs show") + " detail", "train history logs show"}
	case "model trace":
		return []string{"model list", "model source", "train detail", "train dependency up", "train dependency down"}
	case "service host pod-event":
		if checkNuwaViews && !cmd.Flags().Changed("cluster-name") {
			return []string{"service list"}
		}
	case "service host log-stdout":
		if checkNuwaViews && !cmd.Flags().Changed("pod") {
			return []string{"service list"}
		}
	case "service metrics":
		return []string{"service list"}
	case "service host list", "service host mock", "service host log-search",
		"service deployment list", "service deployment block", "service deployment yaml", "service deployment env", "service deployment hosts":
		if checkNuwaViews {
			return []string{"service list"}
		}
	}
	return nil
}

func businessSession(options Options, cmd *cobra.Command, paths localstate.Paths, cfg localstate.Config) platform.Session {
	command := strings.TrimPrefix(cmd.CommandPath(), cmd.Root().Name()+" ")
	s := platform.Session{Paths: paths, Config: cfg, CLIVersion: options.Version, Stderr: cmd.ErrOrStderr(), Channel: options.executionChannel(paths.Session)}
	s.Related = relatedQueries(cmd, command)
	// Only these commands perform bounded preparation before calling Confirm.
	switch command {
	case "train delete", "train cancel", "train clone", "algorithm clone", "model deploy", "component-pkg import", "model-build exp clone", "jupyter files write", "jupyter files upload", "jupyter notebook run", "dataset files upload":
		s.Prepare = true
	}
	s.Prompt = func(ctx context.Context, q platform.Challenge) (string, error) {
		if q.Title == "" {
			q.Title = cmd.Short
		}
		if q.Command != "ml "+command {
			q.Title = "执行关联命令 " + q.Command
		}
		if allBusinessRequested(cmd) {
			q.Title = "在全部租户中" + q.Title
		}
		q.Title = "允许" + q.Title + "吗？"
		parts := displayCommandParts(options.Args)
		q.Display = strings.Join(parts, " ")
		if q.Tenant == "" {
			q.Tenant = q.BusinessID
		}
		if q.Items == nil {
			q.Items = []string{}
		}
		for n, item := range q.Items {
			q.Items[n] = safeText(item)
		}
		if q.Command != "ml "+command {
			q.Impact = "关联命令 " + q.Command
		}
		if command == "jupyter files delete" {
			q.Impact = "删除指定远端文件或空目录，类型尚未核实，不递归"
		}
		if command == "jupyter exec" || command == "jupyter notebook run" {
			kernel, _ := cmd.Flags().GetString("kernel")
			if kernel == "" {
				kernel = cfg.Profile().Jupyter.Kernel
			}
			if kernel == "" {
				kernel = "python3"
			}
			cwd, _ := cmd.Flags().GetString("cwd")
			if cwd == "" {
				cwd = "/"
			}
			studio, _ := cmd.Flags().GetString("studio-id")
			if studio == "" {
				studio = "当前工作空间"
			}
			q.Impact += fmt.Sprintf(" 工作空间 %s，目录 %s，Kernel %s。将启动远端进程，脚本内部影响未知", studio, cwd, kernel)
		}
		if options.confirmControlled != nil {
			return options.confirmControlled(ctx, q)
		}
		if q.Channel == "dsh" {
			return dynamicCard(ctx, paths.Session.ID, q)
		}
		if q.Channel != "terminal" {
			return "host_unavailable", noConsole
		}
		stdinData, _ := cmd.Flags().GetBool("stdin")
		return terminalApproval(ctx, q, parts, cfg.EnvironmentColors[q.Environment], command == "jupyter files write" && stdinData)
	}
	return s
}

func safeText(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			fmt.Fprintf(&b, "\\u%04x", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
func displayCommandParts(args []string) []string {
	// Keep inline program text off confirmation cards, independently of access logging.
	args = append([]string(nil), args...)
	for n, v := range args {
		if key, script, ok := strings.Cut(v, "="); ok && strings.EqualFold(key, "--command") {
			args[n] = key + "=[脚本已隐藏 " + digest([]byte(script)) + "]"
		} else if n > 0 && (args[n-1] == "-c" || args[n-1] == "--command" || args[n-1] == "-Command") {
			args[n] = "[脚本已隐藏 " + digest([]byte(v)) + "]"
		}
	}
	parts, _ := redactedCommandParts("", args)
	for i := range parts {
		parts[i] = safeText(parts[i])
	}
	return parts
}

func terminalApproval(ctx context.Context, q platform.Challenge, parts []string, tone string, stdinData bool) (string, error) {
	in, out, err := openConsole(stdinData)
	if err != nil {
		return "host_unavailable", noConsole
	}

	defer out.Close()
	width, height, err := term.GetSize(int(out.Fd()))
	if err != nil || width <= 0 {
		width = 80
	}
	color, restore := output.BeginConsoleColor(out)
	if restore != nil {
		defer restore()
	}
	// Leave the last column unused to avoid an automatic line break at the edge.
	card := approvalCard{columns: min(96, width-1), color: color, inlineInput: color && height >= 3 && width >= 24}
	text := card.render(q, parts, tone)
	if card.inlineInput {
		// Enter moves to the bottom border. Leave the next output on a fresh line.
		defer io.WriteString(out, "\r\n")
	}
	// Flush after displaying the operation, immediately before accepting a response.
	if _, err = io.WriteString(out, text); err != nil || flushConsole(in) != nil {
		in.Close()
		return "host_unavailable", noConsole
	}
	// A synchronous console read may outlive its deadline. Do not block cancellation on Close.
	return readApproval(ctx, in)
}
func readApproval(ctx context.Context, in io.Reader) (string, error) {
	done := make(chan string, 1)
	go func() {
		if file, ok := in.(*os.File); ok {
			defer file.Close()
		}
		line, err := bufio.NewReaderSize(in, 64).ReadSlice('\n')
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
			done <- "rejected"
		case err != nil:
			done <- "cancelled"
		case string(line) == "yes\n" || string(line) == "yes\r\n":
			done <- "approved"
		default:
			done <- "rejected"
		}
	}()
	select {
	case <-ctx.Done():
	case answer := <-done:
		if ctx.Err() == nil {
			switch answer {
			case "approved":
				return answer, nil
			case "rejected":
				return answer, rejected
			}
		}
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "cancelled", platform.Expired
	}
	return "cancelled", cancelled
}

func dynamicCard(ctx context.Context, session string, q platform.Challenge) (string, error) {
	if !hasDSHAncestor() {
		return "host_unavailable", pluginRequired
	}
	conn, err := openConfirmationPipe()
	if err != nil {
		return "host_unavailable", pluginRequired
	}
	defer conn.Close()
	return exchangeDynamic(ctx, conn, session, q)
}

func exchangeDynamic(ctx context.Context, conn io.ReadWriter, session string, q platform.Challenge) (string, error) {
	if err := ctx.Err(); err != nil {
		return "cancelled", err
	}
	limit := min(60*time.Second, time.Until(q.Deadline))
	if limit < time.Millisecond {
		return "cancelled", platform.Expired
	}
	frame := map[string]any{"protocol": confirmationProtocol, "session_id": session, "invocation_id": q.Invocation, "confirmation_id": q.ID,
		"environment": q.Environment, "risk_level": q.Risk, "platform_type": q.Platform, "tenant": q.Tenant, "business_id": q.BusinessID, "username": q.Username,
		"command": q.Command, "summary": safeText(q.Title), "target": safeText(q.Target), "impact": safeText(q.Impact), "items": q.Items, "display_command": q.Display, "timeout_ms": limit.Milliseconds()}
	data, err := json.Marshal(frame)
	if err != nil || len(data) >= 16384 {
		return "preparation_failed", &confirmationError{"CONFIRM_REQUEST_INVALID", "确认内容过长，请缩小操作范围"}
	}
	// The plugin owns the 60 s user deadline. Leave time for its timeout response.
	timer := time.NewTimer(min(limit+5*time.Second, time.Until(q.Deadline)))
	defer timer.Stop()
	response := make(chan string, 1)
	go func() {
		if _, err := conn.Write(append(data, '\n')); err != nil {
			response <- ""
			return
		}
		line, err := bufio.NewReaderSize(conn, 16384).ReadSlice('\n')
		var reply map[string]string
		if err != nil || json.Unmarshal(line, &reply) != nil || reply["protocol"] != confirmationProtocol || reply["confirmation_id"] != q.ID || reply["invocation_id"] != q.Invocation {
			response <- ""
			return
		}
		response <- reply["decision"]
	}()
	select {
	case <-ctx.Done():
		return "cancelled", ctx.Err()
	case <-timer.C:
		return "timeout", &confirmationError{"USER_CONFIRMATION_TIMEOUT", "等待 DSH 确认超时，已停止执行"}
	case decision := <-response:
		switch decision {
		case "approved":
			return decision, nil
		case "rejected":
			return decision, &confirmationError{"USER_CONFIRMATION_REJECTED", "已拒绝本次操作"}
		case "cancelled":
			return decision, cancelled
		case "timeout":
			return decision, &confirmationError{"USER_CONFIRMATION_TIMEOUT", "等待 DSH 确认超时，已停止执行"}
		case "busy":
			return "host_unavailable", &confirmationError{"CONFIRM_BUSY", "当前 DSH 会话已有待确认操作"}
		}
		return "host_unavailable", pluginRequired
	}
}

func approvePlan(cmd *cobra.Command, api *platform.API, prompt string, plan platform.Plan) (bool, error) {
	if !api.Controlled() {
		return approve(cmd, prompt)
	}
	err := api.Confirm(cmd.Context(), plan)
	return err == nil, err
}
func digest(data []byte) string {
	return fmt.Sprintf("%d 字节，SHA256 %x", len(data), sha256.Sum256(data))
}
func isConfirmationError(err error) bool {
	var p *platform.ConfirmationError
	var c *confirmationError
	return errors.As(err, &p) || errors.As(err, &c)
}

package command

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func newDeployModel(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "deploy MODEL_ID",
		Short: "使用部署模板将模型部署为服务",
		Long:  "使用指定部署模板将模型部署为在线服务。可先用 --dry-run 预览完整配置；--yes 仅跳过普通提示。",
		Example: "# 先预览完整部署配置，不实际提交\nml model deploy MODEL_ID --template TEMPLATE_ID --dry-run\n\n" +
			"# 核对配置后跳过普通提示并提交部署\nml model deploy MODEL_ID --template TEMPLATE_ID --yes",
		Args: positional(1),
	}
	template := cmd.Flags().String("template", "", "部署模板 ID")
	_ = cmd.MarkFlagRequired("template")
	serviceTimeout := cmd.Flags().Int("service-timeout", 0, "")
	limit := cmd.Flags().Int("execute-limit", 0, "")
	qps := cmd.Flags().Int("qps", 0, "")
	update := cmd.Flags().String("update-mode", "rolling", "")
	health := cmd.Flags().String("health-check-mode", "default", "")
	port := cmd.Flags().Int("health-port", 18090, "容器健康检查端口")
	description := cmd.Flags().String("description", "", "服务文档说明，省略时留空")
	requestFile := cmd.Flags().String("request-file", "", "本地服务文档请求样例报文文件（UTF-8 编码），省略时留空")
	responseFile := cmd.Flags().String("response-file", "", "本地服务文档响应样例报文文件（UTF-8 编码），省略时留空")
	setOptionRange(cmd, "service-timeout", "[x>=1]")
	setOptionNoDefault(cmd, "service-timeout")
	setOptionHelp(cmd, "service-timeout", "调用方等待上限（毫秒），省略时使用模板值，模板未配置时必填（可用 --dry-run 查看）")
	setOptionRange(cmd, "execute-limit", "[x>=0]")
	setOptionNoDefault(cmd, "execute-limit")
	setOptionHelp(cmd, "execute-limit", "单实例最大并发数，省略时使用模板值，模板未配置时必填（可用 --dry-run 查看）")
	setOptionRange(cmd, "qps", "[x>=1]")
	setOptionNoDefault(cmd, "qps")
	setOptionHelp(cmd, "qps", "单实例最大 QPS（不指定时不限制 QPS）")
	setOptionRange(cmd, "health-port", "[1<=x<=65535]")
	setOptionType(cmd, "request-file", "FILE")
	setOptionType(cmd, "response-file", "FILE")
	setOptionHelp(cmd, "update-mode", "服务发布方式", "rolling 滚动更新", "in-place 原地更新")
	setOptionHelp(cmd, "health-check-mode", "健康检查规则", "default 默认检查", "response-code 匹配响应码", "response-code-and-data 匹配响应码和数据")
	dry := cmd.Flags().Bool("dry-run", false, "仅查询并预览完整部署配置，不提交部署")
	yes := cmd.Flags().Bool("yes", false, "跳过普通确认，不能跳过环境要求的人工确认")
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		id := strings.TrimSpace(*template)
		if id == "" {
			return usageError{errors.New("部署模板 ID 不能为空")}
		}
		if !api.Controlled() && !*dry && !*yes {
			in, ok := cmd.InOrStdin().(*os.File)
			if !ok || !term.IsTerminal(int(in.Fd())) {
				return errors.New("非交互环境提交部署必须指定 --yes，可先使用 --dry-run 预览")
			}
		}
		opts := platform.DeployOptions{UpdateMode: *update, HealthMode: *health, HealthPort: *port, Description: *description}
		for key, binding := range map[string]struct {
			value *int
			field **int
			min   int
		}{
			"service-timeout": {serviceTimeout, &opts.Timeout, 1}, "execute-limit": {limit, &opts.Limit, 0}, "qps": {qps, &opts.QPS, 1},
		} {
			if cmd.Flags().Changed(key) {
				if *binding.value < binding.min {
					return usageError{fmt.Errorf("%s 超出范围", key)}
				}
				*binding.field = binding.value
			}
		}
		for _, doc := range []struct {
			path  string
			value *string
		}{{*requestFile, &opts.RequestContent}, {*responseFile, &opts.ResponseContent}} {
			if doc.path != "" {
				data, err := os.ReadFile(doc.path)
				if err != nil || !utf8.Valid(data) {
					return errors.New("无法读取 UTF-8 服务报文文件")
				}
				*doc.value = string(data)
			}
		}
		body, err := api.PrepareDeploy(cmd.Context(), args[0], id, opts)
		if err != nil {
			return err
		}
		if *dry {
			api.Preview()
		}
		if *dry && format == "json" {
			return output.JSON(cmd.OutOrStdout(), body)
		}
		out := cmd.OutOrStdout()
		if format == "json" {
			out = cmd.ErrOrStderr()
		}
		if *dry || !api.Controlled() {
			if err := renderDeployPreview(out, body); err != nil {
				return err
			}
		}
		if *dry {
			_, err = fmt.Fprintln(cmd.ErrOrStderr(), "预览完成，未提交部署")
			return err
		}
		plan := platform.Plan{Title: "部署模型", Target: args[0]}
		if api.Controlled() {
			data := body["data"].(map[string]any)
			config, err := json.Marshal(map[string]any{"服务": data["serviceInfo"], "部署区域": data["serviceBlocks"], "扩展参数": data["extendConfiguration"]})
			if err != nil {
				return err
			}
			if historyJSON.Match(config) || historyURL.Match(config) {
				return errors.New("部署配置包含敏感信息，无法安全展示，请核对配置")
			}
			plan.Impact = fmt.Sprintf("部署模板 %s，生效配置 %s，请求文档 %s，响应文档 %s", id, safeText(string(config)), digest([]byte(opts.RequestContent)), digest([]byte(opts.ResponseContent)))
		}
		approved, err := approvePlan(cmd, api, "确认提交以上部署配置？", plan)
		if !approved || err != nil {
			if err == nil && agentMode(cmd) {
				return agentResult(cmd, map[string]string{"status": "cancelled"})
			}
			fmt.Fprintln(cmd.ErrOrStderr(), "已取消部署")
			return err
		}
		response, err := api.Mutation(cmd.Context(), http.MethodPost, platform.PublishPath, nil, body)
		if err != nil {
			return err
		}
		var envelope platform.Record
		var code *int
		if json.Unmarshal(response, &envelope) != nil || json.Unmarshal(envelope.Object("result")["code"], &code) != nil || code == nil {
			return errors.New("部署提交结果未确认，请先查询服务状态再决定是否重试")
		}
		result := envelope.Object("result")
		if format == "json" {
			var value any = response
			if agentMode(cmd) {
				value = result
			}
			if err := output.JSON(cmd.OutOrStdout(), value); err != nil {
				return err
			}
		} else if *code == 0 {
			fmt.Fprintln(cmd.ErrOrStderr(), "[成功] 部署成功")
			fmt.Fprintf(cmd.OutOrStdout(), "服务 ID：%s\n结果：%s\n", labelOrID(result.Text("serviceId"), "-"), result.Text("des"))
		}
		if *code != 0 {
			return fmt.Errorf("部署失败：code=%d", *code)
		}
		return nil
	})
	return cmd
}

func renderDeployPreview(out io.Writer, payload map[string]any) error {
	data := payload["data"].(map[string]any)
	sections := []struct {
		title string
		value any
	}{
		{"基本信息", data["serviceInfo"]}, {"部署区域", data["serviceBlocks"]},
		{"扩展参数", data["extendConfiguration"]}, {"服务文档", data["serviceDocument"]},
	}
	for i, section := range sections {
		if err := output.WriteSectionHeading(out, section.title, i+1); err != nil {
			return err
		}
		raw, err := json.Marshal(section.value)
		if err != nil {
			return err
		}
		if err := output.ResultTable(out, raw); err != nil {
			return err
		}
	}
	return nil
}

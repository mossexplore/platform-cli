package command

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

func newLMDeploymentYAML(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{Use: "yaml LMS_ID", Args: positional(1), Short: "查看大模型服务的部署 YAML",
		Long:        "查看大模型服务的部署 YAML。\n\n只有一条匹配记录时直接展示，多条时交互选择。Agent 模式须唯一定位部署。使用 --file 可保存完整配置。",
		Annotations: map[string]string{"text_output": "true"},
		Example: "# 查看部署 YAML\nml lm-service deployment yaml LMS_ID\n\n" +
			"# 按大模型集群名称查看部署 YAML\nml lm-service deployment yaml LMS_ID --lms-cluster-name LMS_CLUSTER_NAME\n\n" +
			"# 保存指定部署的 YAML 到本地\nml lm-service deployment yaml LMS_ID --lms-cluster-id LMS_CLUSTER_ID --file FILE_PATH"}
	id := cmd.Flags().String("lms-cluster-id", "", "大模型集群 ID")
	name := cmd.Flags().String("lms-cluster-name", "", "大模型集群名称，按完整名称匹配")
	cmd.MarkFlagsMutuallyExclusive("lms-cluster-id", "lms-cluster-name")
	file := cmd.Flags().String("file", "", "本地 YAML 保存路径，父目录须已存在，已有文件不覆盖")
	setOptionType(cmd, "file", "PATH")
	noInput := cmd.Flags().Bool("no-input", false, "禁止交互选择，多条记录时须指定唯一部署")
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		for _, flag := range []string{"lms-cluster-id", "lms-cluster-name", "file"} {
			v, _ := cmd.Flags().GetString(flag)
			if cmd.Flags().Changed(flag) && strings.TrimSpace(v) == "" {
				return usageError{fmt.Errorf("--%s 不能为空白", flag)}
			}
		}
		interactive := !*noInput && format == "text" && componentInteractive(cmd)
		r, err := findLMYaml(cmd, api, args[0], strings.TrimSpace(*id), strings.TrimSpace(*name), interactive)
		if err != nil {
			return err
		}
		info := agentRecord(r, "lmsClusterId", "lmsClusterName", "cceClusterName")
		_ = info.Put("lmsId", args[0])
		return renderDeploymentYAML(cmd, info, format, *file, "finalYaml", r.Text("finalYaml"), r.Text("lmsClusterName"))
	})
	return cmd
}

func renderDeploymentYAML(cmd *cobra.Command, info platform.Record, format, file, key, raw, name string) error {
	return renderYAMLContent(cmd, info, format, file, key, raw, name, "部署")
}

func renderYAMLContent(cmd *cobra.Command, info platform.Record, format, file, key, raw, name, kind string) error {
	text, ambiguous := decodeLMYaml(raw)
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("该%s暂无 YAML 配置", kind)
	}
	if ambiguous {
		fmt.Fprintln(cmd.ErrOrStderr(), "[警告] 无法确认 YAML 转义方式，已保留原文")
	}
	if file != "" {
		path, err := saveLMYaml(file, text)
		if err != nil {
			return err
		}
		if format == "json" {
			_ = info.Put("file", path)
			_ = info.Put("sizeBytes", len(text))
			_ = info.Put("saved", true)
			return output.JSON(cmd.OutOrStdout(), info)
		}
		_, err = fmt.Fprintf(cmd.ErrOrStderr(), "[成功] %s YAML 已保存：%s（%s，%d 字节）\n", kind, path, name, len(text))
		return err
	}
	if format == "json" {
		_ = info.Put(key, text)
		return output.JSON(cmd.OutOrStdout(), info)
	}
	_, err := io.WriteString(cmd.OutOrStdout(), text)
	return err
}

func hasLMYaml(r platform.Record) bool { return strings.TrimSpace(r.Text("finalYaml")) != "" }

// JSON decoding already handles ordinary line breaks. Only unwrap an additional
// encoding when it is unambiguous, never replace escapes inside multiline YAML.
func decodeLMYaml(s string) (string, bool) {
	if strings.ContainsAny(s, "\r\n") || !strings.Contains(s, `\n`) {
		return s, false
	}
	var decoded string
	if json.Unmarshal([]byte(s), &decoded) == nil && strings.Contains(decoded, "\n") {
		return decoded, false
	}
	if strings.HasPrefix(strings.TrimSpace(s), "apiVersion:") && strings.Contains(s, `\nkind:`) {
		if json.Unmarshal([]byte(`"`+s+`"`), &decoded) == nil {
			return decoded, false
		}
	}
	return s, true
}

type lmCandidate struct {
	Page    int    `json:"pageIndex"`
	ID      string `json:"lmsClusterId"`
	Name    string `json:"lmsClusterName"`
	Cluster string `json:"cceClusterName"`
	Site    string `json:"domainName"`
	Region  string `json:"region"`
	HasYaml bool   `json:"hasYaml"`
}

type ambiguousLMDeployments []lmCandidate

func (a ambiguousLMDeployments) Error() string {
	names := make([]string, len(a))
	for i, c := range a {
		names[i] = c.Name + " (" + c.ID + ")"
	}
	return "存在多条部署记录，请用 --lms-cluster-id 指定目标：" + strings.Join(names, "、")
}

func findLMYaml(cmd *cobra.Command, api *platform.API, service, id, name string, interactive bool) (platform.Record, error) {
	const size = 10
	var candidates []lmCandidate
	var first platform.Record
	total := -1
	changed := errors.New("部署列表发生变化或分页数据不完整，请重新查询")
	for page := 1; ; page++ {
		p, err := api.LMDeployments(cmd.Context(), service, page, size)
		if err != nil {
			return nil, err
		}
		if total < 0 {
			total = p.Count
		}
		if total != p.Count || len(p.Items) != min(size, total-(page-1)*size) {
			return nil, changed
		}
		for _, r := range p.Items {
			if id != "" {
				if r.Text("lmsClusterId") == id {
					return r, nil
				}
				continue
			}
			if name != "" && r.Text("lmsClusterName") != name {
				continue
			}
			if len(candidates) == 0 {
				first = r
			}
			candidates = append(candidates, lmCandidate{page, r.Text("lmsClusterId"), r.Text("lmsClusterName"), r.Text("cceClusterName"), r.Text("domainName"), r.Text("region"), hasLMYaml(r)})
		}
		if page*size >= total {
			break
		}
	}
	if len(candidates) == 0 {
		return nil, errors.New("未找到匹配的大模型服务部署记录")
	}
	if len(candidates) == 1 {
		return first, nil
	}
	i, err := chooseLMDeployment(cmd, candidates, interactive)
	if err != nil {
		return nil, err
	}
	if i == 0 {
		return first, nil
	}
	// Re-fetch only the selected page instead of retaining every deployment's YAML.
	c := candidates[i]
	p, err := api.LMDeployments(cmd.Context(), service, c.Page, size)
	if err != nil {
		return nil, err
	}
	for _, r := range p.Items {
		if c.ID != "" && r.Text("lmsClusterId") == c.ID && r.Text("lmsClusterName") == c.Name {
			return r, nil
		}
	}
	return nil, changed
}

func saveLMYaml(file, text string) (string, error) {
	path, err := filepath.Abs(file)
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ml-yaml-*.part")
	if err != nil {
		return "", fmt.Errorf("无法在目标目录创建文件：%w", err)
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(text)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", fmt.Errorf("写入 YAML 失败：%w", err)
	}
	if err = os.Link(tmp.Name(), path); err != nil {
		if os.IsExist(err) {
			return "", errors.New("目标文件已存在，请指定其他路径")
		}
		return "", fmt.Errorf("保存 YAML 失败：%w", err)
	}
	return path, nil
}

func chooseLMDeployment(cmd *cobra.Command, candidates []lmCandidate, interactive bool) (int, error) {
	if !interactive {
		return 0, ambiguousLMDeployments(candidates)
	}
	rows := make([][]string, len(candidates))
	for i, c := range candidates {
		state := "暂无"
		if c.HasYaml {
			state = "可查看"
		}
		rows[i] = []string{strconv.Itoa(i + 1), c.Name, c.ID, c.Cluster, c.Site, c.Region, state}
	}
	return chooseServiceLog(cmd, bufio.NewReader(cmd.InOrStdin()), []string{"序号", "大模型集群名称", "大模型集群 ID", "集群名称", "站点", "区域", "YAML"}, rows, "部署序号", "--lms-cluster-id", true)
}

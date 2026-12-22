package command

import (
	"bufio"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const shardNote = "所有分片整体作为一个实例。例如，模型有 3 个分片，实例数为 1。"

func newServiceBlock(options Options, load loadConfig, yaml bool) *cobra.Command {
	cmd := &cobra.Command{Use: "block SERVICE_ID", Short: "分页查询指定部署的 Block 详情", Args: positional(1)}
	var page, size *int
	var file, deploy, name string
	if yaml {
		cmd.Use = "yaml SERVICE_ID"
		cmd.Short = "查看指定部署的部署 YAML"
		cmd.Long = cmd.Short + "。\n\n多条匹配时在交互终端选择，JSON 和 Agent 模式须唯一定位记录。配置可能含敏感信息，请妥善保管。"
		cmd.Annotations = map[string]string{"text_output": "true"}
		cmd.Example = "# 查看指定工作负载的部署 YAML\nml service deployment yaml SERVICE_ID --infra-type container --block-id BLOCK_ID --workload-name WORKLOAD_NAME\n\n# 将部署 YAML 保存到本地\nml service deployment yaml SERVICE_ID --infra-type algo-container --block-id BLOCK_ID --deploy-id DEPLOY_ID --file FILE_PATH"
	} else {
		cmd.Long = cmd.Short + "。\n\n多条部署匹配时在交互终端选择。仅显示本页条数。原始 JSON 可能含敏感配置。\n\n算子云化时，" + shardNote
		cmd.Example = "# 查询指定 Block 的详情\nml service deployment block SERVICE_ID --infra-type container --block-id BLOCK_ID\n\n# 按集群查询算子云化资源\nml service deployment block SERVICE_ID --infra-type algo-container --cluster-name CLUSTER_NAME"
	}
	f := cmd.Flags()
	infra := f.String("infra-type", "", "")
	_ = cmd.MarkFlagRequired("infra-type")
	blockInfraFilters := serviceInfraFilters
	if checkNuwaViews {
		blockInfraFilters = infraFilters("container", "composite-container", "algo-container")
	}
	setOptionHelp(cmd, "infra-type", "服务部署方式（支持中文名称）", blockInfraFilters.labeledInputs()...)
	id := f.String("block-id", "", "部署 Block ID，按完整 ID 匹配")
	cluster := f.String("cluster-name", "", "集群名称，按完整名称匹配")
	cmd.MarkFlagsMutuallyExclusive("block-id", "cluster-name")
	if yaml {
		f.StringVar(&deploy, "deploy-id", "", "部署记录 ID，按完整 ID 匹配")
		f.StringVar(&name, "workload-name", "", "工作负载或 PredictLite 资源的完整名称")
		cmd.MarkFlagsMutuallyExclusive("deploy-id", "workload-name")
		f.StringVar(&file, "file", "", "本地 YAML 保存路径，父目录须已存在，已有文件不覆盖")
		setOptionType(cmd, "file", "PATH")
	} else {
		page, size = pagination(cmd, 10, deploymentPageLimit)
	}
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		if option, ok := serviceInfraFilters.find(strings.TrimSpace(*infra)); checkNuwaViews && ok && option.APICode == "nuwa" {
			return errNuwaView
		}
		filter, ok := blockInfraFilters.find(strings.TrimSpace(*infra))
		if !ok {
			return usageError{fmt.Errorf("--infra-type 不支持 %q，请运行 %s --help 查看可选值", *infra, cmd.CommandPath())}
		}
		for _, flag := range []string{"block-id", "cluster-name", "deploy-id", "workload-name", "file"} {
			if f.Changed(flag) && strings.TrimSpace(f.Lookup(flag).Value.String()) == "" {
				return usageError{fmt.Errorf("--%s 不能为空白", flag)}
			}
		}
		if !yaml {
			if err := validatePagination(*page, *size, deploymentPageLimit); err != nil {
				return err
			}
		}
		interactive := format != "json" && fromTerminal(cmd)
		row, err := findDeployment(cmd, api, args[0], strings.TrimSpace(*id), strings.TrimSpace(*cluster), deploymentConfig{}, interactive)
		if err != nil {
			return err
		}
		block := row.Text("blockId")
		if strings.TrimSpace(block) == "" {
			return errors.New("部署记录缺少 Block ID")
		}
		if yaml {
			r, err := findWorkload(cmd, api, block, strings.TrimSpace(deploy), strings.TrimSpace(name), interactive)
			if err != nil {
				return err
			}
			info := agentRecord(r, "deployId", "workLoadName")
			_ = info.Put("serviceId", args[0])
			_ = info.Put("blockId", block)
			return renderDeploymentYAML(cmd, info, format, file, "deployYaml", r.Text("deployYaml"), r.Text("workLoadName"))
		}
		rows, err := blockPage(cmd, api, block, *page, *size)
		if err != nil {
			return err
		}
		if format == "json" && !agentMode(cmd) {
			return output.JSON(cmd.OutOrStdout(), map[string]any{"items": rows, "pageIndex": *page, "pageSize": *size})
		}
		return renderBlock(cmd, rows, args[0], block, filter.APICode, *page, *size)
	})
	return cmd
}

func blockPage(cmd *cobra.Command, api *platform.API, block string, page, size int) ([]platform.Record, error) {
	result, err := servicePost(cmd, api, containerPrefix+"queryServiceBlockDetail", map[string]any{"businessId": api.BusinessID(), "blockId": block, "pageIndex": page, "pageSize": size})
	if err != nil {
		return nil, err
	}
	rows, err := responseRecords(result, "data")
	if err != nil {
		return nil, err
	}
	if len(rows) > size {
		return nil, fmt.Errorf("Block 详情超过每页 %d 条的限制", size)
	}
	for _, r := range rows {
		if id := r.Text("blockId"); id != "" && id != block {
			return nil, errors.New("部署记录与所选 Block 不匹配")
		}
	}
	return rows, nil
}

func blockValue(r platform.Record, key string) string {
	if key == "hasYaml" {
		return deploymentYAMLAvailability.Label(fieldText(r[key]))
	}
	return serviceValue(r, key)
}

func renderBlock(cmd *cobra.Command, rows []platform.Record, service, block, infra string, page, size int) error {
	algo := infra == "algo-container"
	cols := []recordColumn{{"工作负载名称", "workLoadName"}, {"组件包", "componentPackages"}, {"实例数(k8s)", "k8sReplicas"}}
	if algo {
		cols = []recordColumn{{"PredictLite 资源名称", "workLoadName"}}
	}
	cols = append(cols, recordColumn{"实例数", "replicas"}, recordColumn{"部署 YAML", "hasYaml"}, recordColumn{"创建时间", "createTime"}, recordColumn{"更新时间", "updateTime"})
	anyYaml := false
	for _, r := range rows {
		_ = r.Put("blockId", block)
		_ = r.Put("serviceId", service)
		has := strings.TrimSpace(r.Text("deployYaml")) != ""
		anyYaml = anyYaml || has
		_ = r.Put("hasYaml", has)
		delete(r, "deployYaml")
		if algo {
			continue
		}
		r["k8sReplicas"] = r.Object("deploymentStatus")["replicas"]
		var packages []string
		if hasAgentValue(r["compts"]) {
			components, err := responseRecords(r, "compts")
			if err != nil {
				return err
			}
			for _, c := range components {
				if pkg := combinedFields(c, "@", "comptPkgName", "comptPkgVersion"); pkg != "-" {
					packages = append(packages, pkg)
				}
			}
		}
		_ = r.Put("componentPackages", strings.Join(packages, ","))
	}
	out := cmd.OutOrStdout()
	if agentMode(cmd) {
		fields := agentFields(cols, map[string]string{"blockId": "Block ID", "serviceId": "服务 ID", "deployId": "部署记录 ID", "hasYaml": "是否有部署 YAML"})
		if algo {
			fields["replicas"] += "。" + shardNote
		}
		items := agentRows(rows, cols, "blockId", "serviceId", "deployId")
		return output.JSON(out, agentTableList(cols, rows, items, blockValue, fields, "paged", page, size, nil))
	}
	if err := renderRecordTable(out, cols, rows, blockValue, deploymentYAMLColors); err != nil {
		return err
	}
	if len(rows) == 0 {
		fmt.Fprintln(out, "暂无 Block 详情")
	}
	if _, err := fmt.Fprintf(out, "第 %d 页 · 每页 %d 条 · 本页返回 %d 条\n", page, size, len(rows)); err != nil {
		return err
	}
	if algo {
		if err := output.WriteHint(out, shardNote); err != nil {
			return err
		}
	}
	if anyYaml {
		command := fmt.Sprintf("ml service deployment yaml %s --infra-type %s --block-id %s", quoteCommandArg(safeText(service)), infra, quoteCommandArg(safeText(block)))
		return output.WriteCommandHint(out, "查看部署 YAML", command)
	}
	return nil
}

type ambiguousWorkloads []platform.Record

func (ambiguousWorkloads) Error() string {
	return "存在多条匹配记录，请使用 --deploy-id 指定目标"
}

func findWorkload(cmd *cobra.Command, api *platform.API, block, id, name string, interactive bool) (platform.Record, error) {
	var matches ambiguousWorkloads
	seen := map[string]bool{}
	var first platform.Record
	for page := 1; ; page++ {
		rows, err := blockPage(cmd, api, block, page, deploymentPageLimit)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			key := r.Text("deployId")
			if key == "" && (len(rows) == deploymentPageLimit || page > 1) {
				return nil, errors.New("记录缺少部署记录 ID，无法核对分页")
			}
			if key != "" && seen[key] {
				return nil, errors.New("分页返回重复部署记录 ID，无法唯一定位记录")
			}
			seen[key] = true
			if id != "" {
				if key == id {
					return r, nil
				}
				continue
			}
			if name != "" && r.Text("workLoadName") != name {
				continue
			}
			if len(matches) == 0 {
				first = r
			}
			c := agentRecord(r, "deployId", "workLoadName", "replicas")
			_ = c.Put("blockId", block)
			_ = c.Put("hasYaml", strings.TrimSpace(r.Text("deployYaml")) != "")
			matches = append(matches, c)
		}
		if len(rows) < deploymentPageLimit {
			break
		}
	}
	switch len(matches) {
	case 0:
		return nil, errors.New("当前 Block 未找到匹配的部署记录")
	case 1:
		return first, nil
	}
	if !interactive {
		if !agentMode(cmd) {
			if err := output.JSON(cmd.OutOrStdout(), map[string]any{"error": map[string]any{"code": "WORKLOAD_AMBIGUOUS", "message": matches.Error(), "candidates": matches}}); err != nil {
				return nil, err
			}
		}
		return nil, matches
	}
	var table [][]string
	for i, r := range matches {
		table = append(table, []string{strconv.Itoa(i + 1), fieldText(r["deployId"]), fieldText(r["workLoadName"]), blockValue(r, "hasYaml")})
	}
	index, err := chooseServiceLog(cmd, bufio.NewReader(cmd.InOrStdin()), []string{"序号", "部署记录 ID", "工作负载或资源名称", "部署 YAML"}, table, "部署记录序号", "--deploy-id", true)
	if err != nil {
		return nil, err
	}
	selected := matches[index].Text("deployId")
	if selected == "" {
		return nil, errors.New("所选记录缺少部署记录 ID")
	}
	return findWorkload(cmd, api, block, selected, "", false)
}

package command

import (
	"bufio"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const gatewayDeploymentSize = 10

var gatewayDeploymentColumns = []recordColumn{
	{"blockId", "blockId"}, {"区域", "region"}, {"站点", "domain"}, {"集群名称", "clusterName"},
	{"镜像", "image"}, {"规格", "resourceSpec"}, {"MSG 框架", "framework"}, {"YAML 名称", "yamlId"},
	{"YAML 模板", "hasYaml"}, {"环境变量", "envCount"}, {"主机映射", "hostMappingCount"},
	{"创建时间", "createTime"}, {"更新时间", "updateTime"},
}

func newMSGDeployment(options Options, load loadConfig) *cobra.Command {
	const scope = "仅限超级管理员或超级管理员（只读）。只查询指定网关的第 1 页，最多 10 条。"
	group := &cobra.Command{Use: "deployment", Short: "查询模型网关部署视图", Long: "查询模型网关部署视图、工作负载及部署节点。\n\n仅限超级管理员或超级管理员（只读）。按网关 ID 查询仅覆盖首页 10 条，工作负载和部署节点支持分页。"}
	group.AddCommand(newMSGBlock(options, load), newMSGNode(options, load))
	env := deploymentEnv
	env.array = "envVars"
	for _, cfg := range []deploymentConfig{{command: "list", label: "部署视图"}, {command: "yaml", label: "YAML 模板", count: "hasYaml"}, env, deploymentHosts} {
		isList := cfg.command == "list"
		path := "ml msg deployment " + cfg.command + " GATEWAY_ID"
		label := cfg.label
		if cfg.command == "yaml" {
			label = " YAML 模板"
		}
		cmd := &cobra.Command{Use: cfg.command + " GATEWAY_ID", Short: "查看指定模型网关部署的" + label, Annotations: map[string]string{"admin_required": "true"}}
		group.AddCommand(cmd)
		var id, cluster, file string
		f := cmd.Flags()
		if isList {
			cmd.Short = "查询指定模型网关的部署视图"
			cmd.Long = cmd.Short + "。\n\n" + scope + "使用 yaml、env 或 hosts 查看配置。原始 JSON 可能包含敏感信息。"
			cmd.Example = "# 查看网关部署列表\n" + path + "\n\n# 获取不含配置正文的部署摘要\n" + path + " --agent"
		} else {
			cmd.Long = cmd.Short + "。\n\n" + scope + "多条匹配时在交互终端选择，非交互、JSON 和 Agent 模式须唯一定位部署。配置可能包含敏感信息。"
			cmd.Annotations["text_output"] = "true"
			f.StringVar(&id, "block-id", "", "部署 Block ID，按完整 ID 匹配")
			f.StringVar(&cluster, "cluster-name", "", "集群名称，按完整名称匹配")
			cmd.MarkFlagsMutuallyExclusive("block-id", "cluster-name")
			cmd.Example = "# 按 Block ID 查看" + label + "\n" + path + " --block-id BLOCK_ID\n\n# 按集群名称查看" + label + "\n" + path + " --cluster-name CLUSTER_NAME"
			if cfg.command == "yaml" {
				f.StringVar(&file, "file", "", "本地 YAML 保存路径，父目录须已存在，已有文件不覆盖")
				setOptionType(cmd, "file", "PATH")
				cmd.Example += "\n\n# 将 YAML 模板保存到本地\n" + path + " --block-id BLOCK_ID --file FILE_PATH"
			}
		}
		outputFlag(cmd)
		addAllBusinessFlag(cmd)
		setOptionHelp(cmd, allBusinessFlag, "显式跨租户查询指定网关，与默认范围相同")
		cmd.Args = func(cmd *cobra.Command, args []string) error {
			if err := positional(1)(cmd, args); err != nil {
				return err
			}
			if f.Changed("block-id") && f.Changed("cluster-name") {
				return usageError{fmt.Errorf("--block-id 与 --cluster-name 不能同时使用")}
			}
			for _, name := range []string{"block-id", "cluster-name", "file"} {
				if f.Changed(name) && strings.TrimSpace(f.Lookup(name).Value.String()) == "" {
					return usageError{fmt.Errorf("--%s 不能为空", name)}
				}
			}
			return nil
		}
		cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
			gateway := args[0]
			raw, err := api.JSON(cmd.Context(), http.MethodPost, servicePrefix+"gateway/queryServiceByGatewayId", nil, map[string]any{"gatewayId": gateway, "pageIndex": 1, "pageSize": gatewayDeploymentSize})
			if err != nil {
				return err
			}
			result, err := platform.Result(raw, cmd.Short, false)
			if err != nil {
				return err
			}
			rows, err := responseRecords(result, "data")
			if err != nil {
				return err
			}
			if len(rows) > gatewayDeploymentSize {
				return fmt.Errorf("网关部署记录超过首页 10 条的限制")
			}
			for _, row := range rows {
				if _, ok := row["gatewayId"]; ok && row.Text("gatewayId") != gateway {
					return fmt.Errorf("部署所属网关与指定网关不一致")
				}
			}
			if isList && format == "json" && !agentMode(cmd) {
				return output.JSON(cmd.OutOrStdout(), raw)
			}
			total := validPageTotal(result["count"], 1, gatewayDeploymentSize, len(rows))
			regions := clusterEnum(api.ClusterRegions())
			for _, row := range rows {
				prepareGatewayDeployment(row)
			}
			limited := total != nil && *total > len(rows) || total == nil && len(rows) == gatewayDeploymentSize
			if isList {
				return renderGatewayDeployments(cmd, gateway, rows, regions, total, limited)
			}
			if limited && id == "" {
				fmt.Fprintln(cmd.ErrOrStderr(), "[提示] 仅在网关部署第 1 页匹配，最多 10 条")
			}
			row, err := selectGatewayDeployment(cmd, rows, regions, cfg, strings.TrimSpace(id), strings.TrimSpace(cluster), format == "text" && fromTerminal(cmd))
			if err != nil {
				return err
			}
			if cfg.command == "yaml" {
				info := agentRecord(row, "blockId", "clusterName")
				_ = info.Put("gatewayId", gateway)
				return renderDeploymentYAML(cmd, info, format, file, "deployYaml", row.Text("deployYaml"), safeText(row.Text("blockId")))
			}
			return cfg.render(cmd, "gatewayId", gateway, row, format)
		})
	}
	return group
}

func prepareGatewayDeployment(row platform.Record) {
	_ = row.Put("image", combinedFields(row, " ", "imageName", "imageVersion"))
	_ = row.Put("framework", combinedFields(row, "@", "inferName", "inferVersion"))
	spec := ""
	if cpu := fieldText(row["cpuLimit"]); cpu != "-" {
		spec += cpu + "C"
	}
	if mem := fieldText(row["memoryLimit"]); mem != "-" {
		spec += mem + "G"
	}
	_ = row.Put("resourceSpec", labelOrID(spec, "-"))
	_ = row.Put("hasYaml", strings.TrimSpace(row.Text("deployYaml")) != "")
	_ = row.Put("envCount", deploymentConfigCount(row, "envVars"))
	_ = row.Put("hostMappingCount", deploymentConfigCount(row, "hostIpNames"))
}

func gatewayDeploymentValue(row platform.Record, key string, regions EnumSpec) string {
	switch key {
	case "region":
		return regions.Label(fieldText(row[key]))
	case "hasYaml":
		return deploymentYAMLAvailability.Label(fieldText(row[key]))
	case "envCount", "hostMappingCount":
		return deploymentValue(row, key)
	case "createTime", "updateTime":
		return dateText(row[key])
	}
	return fieldText(row[key])
}

func renderGatewayDeployments(cmd *cobra.Command, gateway string, rows []platform.Record, regions EnumSpec, total *int, limited bool) error {
	out := cmd.OutOrStdout()
	value := func(row platform.Record, key string) string { return gatewayDeploymentValue(row, key, regions) }
	if agentMode(cmd) {
		items := agentRows(rows, gatewayDeploymentColumns)
		fields := agentFields(gatewayDeploymentColumns, nil)
		regions.describeField(fields, items, "region")
		deploymentYAMLAvailability.describeField(fields, items, "hasYaml")
		return output.JSON(out, agentTableList(gatewayDeploymentColumns, rows, items, value, fields, "fixedFirstPage", 1, gatewayDeploymentSize, total))
	}
	headers, cells := recordTableRows(gatewayDeploymentColumns, rows, value)
	if len(rows) == 0 {
		fmt.Fprintln(out, "暂无模型网关部署记录")
	} else if err := output.ColoredTable(out, headers, cells, func(i, j int) string {
		key := gatewayDeploymentColumns[j].key
		if key == "hasYaml" {
			return deploymentYAMLAvailability.Color(fieldText(rows[i][key]))
		}
		return deploymentCountColor(rows[i], key)
	}); err != nil {
		return err
	}
	fmt.Fprintf(out, "第 1 页 · 每页 %d 条 · 本页返回 %d 条\n", gatewayDeploymentSize, len(rows))
	if limited {
		if total != nil {
			fmt.Fprintf(out, "共 %d 条，仅显示第 1 页\n", *total)
		} else {
			fmt.Fprintln(out, "仅显示第 1 页，可能还有更多部署")
		}
	}
	block := "BLOCK_ID"
	if len(rows) == 1 && strings.TrimSpace(rows[0].Text("blockId")) != "" {
		block = quoteCommandArg(safeText(rows[0].Text("blockId")))
	}
	for _, row := range rows {
		if strings.TrimSpace(row.Text("blockId")) != "" {
			if err := output.WriteCommandHint(out, "查看 Block 工作负载", "ml msg deployment block list "+block); err != nil {
				return err
			}
			break
		}
	}
	for _, hint := range []struct{ key, label, command string }{{"hasYaml", " YAML 模板", "yaml"}, {"envCount", "环境变量", "env"}, {"hostMappingCount", "主机映射", "hosts"}} {
		for _, row := range rows {
			v := fieldText(row[hint.key])
			if v == "-" || v == "false" || v == "0" {
				continue
			}
			if err := output.WriteCommandHint(out, "查看"+hint.label, "ml msg deployment "+hint.command+" "+quoteCommandArg(safeText(gateway))+" --block-id "+block); err != nil {
				return err
			}
			break
		}
	}
	return nil
}

func selectGatewayDeployment(cmd *cobra.Command, rows []platform.Record, regions EnumSpec, cfg deploymentConfig, id, cluster string, interactive bool) (platform.Record, error) {
	var matches []platform.Record
	seen := map[string]bool{}
	for _, row := range rows {
		block := strings.TrimSpace(row.Text("blockId"))
		if block == "" || seen[block] {
			return nil, fmt.Errorf("网关部署缺少 Block ID 或 ID 重复，无法确认目标")
		}
		seen[block] = true
		if (id == "" || block == id) && (cluster == "" || row.Text("clusterName") == cluster) {
			matches = append(matches, row)
		}
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("当前网关第 1 页未找到匹配部署，仅查询前 10 条")
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	var candidates ambiguousServiceDeployments
	var table [][]string
	for i, row := range matches {
		candidates = append(candidates, agentRecord(row, "blockId", "clusterName", "region", "domain", cfg.count))
		table = append(table, []string{strconv.Itoa(i + 1), fieldText(row["blockId"]), gatewayDeploymentValue(row, "region", regions), fieldText(row["domain"]), fieldText(row["clusterName"]), gatewayDeploymentValue(row, cfg.count, regions)})
	}
	if !interactive {
		if !agentMode(cmd) {
			detail := map[string]any{"code": "DEPLOYMENT_AMBIGUOUS", "message": candidates.Error(), "candidates": candidates}
			if err := output.JSON(cmd.OutOrStdout(), map[string]any{"error": detail}); err != nil {
				return nil, err
			}
		}
		return nil, candidates
	}
	index, err := chooseServiceLog(cmd, bufio.NewReader(cmd.InOrStdin()), []string{"序号", "Block ID", "区域", "站点", "集群名称", cfg.label}, table, "部署序号", "--block-id", true)
	if err != nil {
		return nil, err
	}
	return matches[index], nil
}

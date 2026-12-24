package command

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

type deploymentConfig struct {
	command, label, array, key, value, count string
}

var (
	deploymentEnv   = deploymentConfig{"env", "环境变量", "envs", "envKey", "envValue", "envCount"}
	deploymentHosts = deploymentConfig{"hosts", "主机映射", "hostIpNames", "hostIp", "hostName", "hostMappingCount"}
)

func newDeploymentConfig(options Options, load loadConfig, cfg deploymentConfig) *cobra.Command {
	example := "ml service deployment " + cfg.command + " SERVICE_ID"
	cmd := &cobra.Command{
		Use: cfg.command + " SERVICE_ID", Short: "查看指定部署的" + cfg.label,
		Long:        "查看指定部署的" + cfg.label + "。\n\n唯一匹配时直接显示，多条时在交互终端选择。JSON 和 Agent 模式须唯一定位部署。配置可能含敏感信息，请妥善保管。",
		Example:     "# 按 Block ID 查看" + cfg.label + "\n" + example + " --block-id BLOCK_ID\n\n# 按集群名称查看" + cfg.label + "\n" + example + " --cluster-name CLUSTER_NAME",
		Annotations: map[string]string{"text_output": "true"},
	}
	id := cmd.Flags().String("block-id", "", "部署 Block ID，按完整 ID 匹配")
	cluster := cmd.Flags().String("cluster-name", "", "集群名称，按完整名称匹配")
	cmd.MarkFlagsMutuallyExclusive("block-id", "cluster-name")
	cmd.Args = func(cmd *cobra.Command, args []string) error {
		if cmd.Flags().Changed("block-id") && cmd.Flags().Changed("cluster-name") {
			return usageError{errors.New("--block-id 与 --cluster-name 不能同时使用")}
		}
		return positional(1)(cmd, args)
	}
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		for _, flag := range []string{"block-id", "cluster-name"} {
			v, _ := cmd.Flags().GetString(flag)
			if cmd.Flags().Changed(flag) && strings.TrimSpace(v) == "" {
				return usageError{fmt.Errorf("--%s 不能为空白", flag)}
			}
		}
		row, err := findDeployment(cmd, api, args[0], strings.TrimSpace(*id), strings.TrimSpace(*cluster), cfg, format == "text" && fromTerminal(cmd))
		if err != nil {
			return err
		}
		return cfg.render(cmd, "serviceId", args[0], row, format)
	})
	return cmd
}

type ambiguousServiceDeployments []platform.Record

func (ambiguousServiceDeployments) Error() string {
	return "存在多个匹配的部署，请使用 --block-id 指定目标"
}

func findDeployment(cmd *cobra.Command, api *platform.API, service, id, cluster string, cfg deploymentConfig, interactive bool) (platform.Record, error) {
	if err := checkServiceView(cmd, api, service); err != nil {
		return nil, err
	}
	var matches []platform.Record
	seen := map[string]bool{}
	for page := 1; ; page++ {
		rows, err := serviceDeploymentPage(cmd, api, service, page, deploymentPageLimit)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			block := row.Text("blockId")
			if block == "" && (page > 1 || len(rows) == deploymentPageLimit) {
				return nil, errors.New("部署记录缺少 Block ID，无法核对分页")
			}
			if block != "" && seen[block] {
				return nil, errors.New("部署分页返回重复 Block ID，无法唯一定位部署")
			}
			seen[block] = true
			if id != "" {
				if block == id {
					return row, nil
				}
				continue
			}
			if cluster == "" || row.Text("clusterName") == cluster {
				// Keep only the selected configuration and identifying fields while scanning pages.
				match := platform.Record{}
				for _, key := range []string{"blockId", "clusterName", "region", "blockName", cfg.array} {
					if raw, ok := row[key]; ok {
						match[key] = raw
					}
				}
				matches = append(matches, match)
			}
		}
		if len(rows) < deploymentPageLimit {
			break
		}
	}
	switch len(matches) {
	case 0:
		return nil, errors.New("当前服务未找到匹配的部署")
	case 1:
		return matches[0], nil
	}
	var candidates ambiguousServiceDeployments
	var table [][]string
	for i, row := range matches {
		c := agentRecord(row, "blockId", "clusterName", "region", "blockName")
		if cfg.array != "" {
			_ = c.Put(cfg.count, deploymentConfigCount(row, cfg.array))
		}
		candidates = append(candidates, c)
		table = append(table, []string{strconv.Itoa(i + 1), fieldText(c["blockId"]), fieldText(c["clusterName"]), fieldText(c["region"]), fieldText(c["blockName"])})
		if cfg.array != "" {
			table[i] = append(table[i], deploymentValue(c, cfg.count))
		}
	}
	headers := []string{"序号", "Block ID", "集群名称", "区域", "Block 名称"}
	if cfg.array != "" {
		headers = append(headers, cfg.label)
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
	index, err := chooseServiceLog(cmd, bufio.NewReader(cmd.InOrStdin()), headers, table, "部署序号", "--block-id", true)
	if err != nil {
		return nil, err
	}
	return matches[index], nil
}

func (cfg deploymentConfig) render(cmd *cobra.Command, ownerKey, ownerID string, row platform.Record, format string) error {
	items, err := responseRecords(row, cfg.array)
	if err != nil {
		return fmt.Errorf("无法读取%s：%w", cfg.label, err)
	}
	out := cmd.OutOrStdout()
	if format == "json" {
		if ownerKey == "gatewayId" {
			for _, item := range items {
				if _, _, err := cfg.pair(item); err != nil {
					return err
				}
			}
		}
		result := agentRecord(row, "blockId", "clusterName")
		_ = result.Put(ownerKey, ownerID)
		_ = result.Put("returnedCount", len(items))
		if agentMode(cmd) {
			projected := make([]platform.Record, 0, len(items))
			for _, item := range items {
				pair := platform.Record{}
				for _, key := range []string{cfg.key, cfg.value} {
					if v, ok := item[key]; ok {
						pair[key] = v
					}
				}
				projected = append(projected, pair)
			}
			items = projected
		}
		_ = result.Put("items", items)
		return output.JSON(out, result)
	}
	if len(items) == 0 {
		_, err := fmt.Fprintln(out, "该部署未配置"+cfg.label)
		return err
	}
	var text strings.Builder
	for _, item := range items {
		key, value, err := cfg.pair(item)
		if err != nil {
			return err
		}
		fmt.Fprintf(&text, "%s=%s\n", safeText(key), safeText(value))
	}
	_, err = fmt.Fprint(out, text.String())
	return err
}

func (cfg deploymentConfig) pair(item platform.Record) (string, string, error) {
	var key, value *string
	if json.Unmarshal(item[cfg.key], &key) != nil || key == nil || *key == "" || json.Unmarshal(item[cfg.value], &value) != nil || value == nil {
		return "", "", fmt.Errorf("%s条目缺少有效的键或值", cfg.label)
	}
	return *key, *value, nil
}

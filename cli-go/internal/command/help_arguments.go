package command

import (
	"slices"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
)

var argumentDescriptions = map[string]map[string]string{
	"data-task dependency down": {"task_id": "要查询下游依赖的数据任务 ID"},
	"data-task dependency up":   {"task_id": "要查询上游依赖的数据任务 ID"},
	"data-task detail":          {"task_id": "要查询详情的数据任务 ID"},
	"env use":                   {"name": "要切换到的环境标识，可从 ml env list 获取"},
	"help":                      {"command": "要查看帮助的命令，可指定多级子命令"},
	"jupyter files copy": {
		"source":     "要复制的远端文件路径",
		"target_dir": "已存在的远端目标目录",
	},
	"jupyter files delete": {"path": "要删除的远端文件或空目录路径"},
	"jupyter files download": {
		"remote": "要下载的远端文件路径",
		"local":  "本地保存路径，包含文件名，父目录须已存在",
	},
	"jupyter files list":  {"path": "要列出的远端目录路径，省略时列出 Jupyter 根目录"},
	"jupyter files mkdir": {"path": "要创建的远端目录路径，父目录须已存在"},
	"jupyter files move": {
		"source": "要移动或重命名的远端路径",
		"target": "远端目标路径，目标须不存在",
	},
	"jupyter files read": {"path": "要读取的远端 UTF-8 文件路径"},
	"jupyter files stat": {"path": "要查看元数据的远端文件或目录路径"},
	"jupyter files upload": {
		"local":  "要上传的本地文件路径",
		"remote": "远端保存路径，须包含目标文件名",
	},
	"jupyter files write":     {"path": "要写入 UTF-8 文本的远端文件路径"},
	"jupyter notebook run":    {"source": "要执行的本地 .ipynb 文件路径"},
	"jupyter terminal attach": {"name": "要连接的远端终端名称"},
	"jupyter terminal close":  {"name": "要关闭的远端终端名称"},
	"kb file download":        {"knowledge_id": "原始文件对应的知识条目 ID，可从 kb file list 获取"},
	"kb page show":            {"slug": "已发布 Wiki 页面的 slug，可从页面列表或搜索结果获取"},
	"kb search":               {"query": "用于检索已发布 Wiki 页面的关键词"},
	"model trace": {
		"model_name":    "要溯源的模型名称",
		"model_version": "要溯源的模型版本，省略时使用 " + defaultTraceVersion,
	},
	"model-build continuous job latest": {"experiment_id": "持续训练 ID，与 --name 二选一"},
	"model-build experiment clone":      {"project_id": "要克隆的源离线实验 ID"},
	"service host log-stdout": {"service_id": "服务 ID，省略时须通过 --pod 指定目标 Pod"},
	"service host pod-event":  {"service_id": "服务 ID，省略时须同时指定 --pod 和 --cluster-name"},
	"service metrics": {
		"model_name":    "要查询服务监控的模型名称",
		"model_version": "要查询服务监控的模型版本，省略时使用 " + serviceMonitorDefaultVersion,
	},
	"train dependency down": {"task_id": "要查询下游依赖的训练任务 ID"},
	"train dependency up":   {"task_id": "要查询上游依赖的训练任务 ID"},
	"train logs download": {
		"task_id": "下载日志所属的训练任务 ID",
		"job_id":  "指定作业 ID，省略时优先选最近的执行实例，其次查最近的历史记录",
	},
	"webstudio login": {"env_id": "要建立 Jupyter 连接的 Web Studio 实例 ID"},
	"webstudio start": {"env_id": "要启动的 Web Studio 实例 ID"},
	"webstudio stop":  {"env_id": "要停止的 Web Studio 实例 ID"},
}

func helpArguments(path string, rows []output.HelpRow) []output.HelpRow {
	descriptions := argumentDescriptions[path]
	if len(descriptions) == 0 {
		return rows
	}
	rows = slices.Clone(rows)
	for index := range rows {
		row := &rows[index]
		if description := descriptions[row.Label]; description != "" {
			if !hasHelpDescription(row.Description) {
				row.Description = append([]string{description}, row.Description...)
			} else if len(row.Description) == 1 && row.Description[0] == "服务 ID" {
				row.Description = []string{description}
			}
		}
	}
	return rows
}

package command

import (
	"slices"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
)

type argumentSpec struct {
	description string
	value       string
}

var argumentSpecs = map[string]map[string]argumentSpec{
	"welink search person": {"keyword": {description: "联系人姓名或搜索关键词"}},
	"welink search group":  {"keyword": {description: "群名或搜索关键词"}},
	"welink pick":          {"keyword": {description: "初始搜索关键词，省略时打开空白选择器"}},
	"welink send user":     {"account": {description: "接收人的 WeLink 账号"}},
	"welink send group":    {"group_id": {description: "接收消息的群号"}},

	"yaml detail": {"yaml_name": {description: "YAML 模板完整名称"}},
	"yaml risk":   {"yaml_name": {description: "YAML 模板完整名称"}},

	"algorithm clone":             {"source_id": {description: "源算法仓 ID"}},
	"algorithm download":          {"algorithm_id": {description: "算法仓 ID"}},
	"business":                    {"tenant_id": {description: "目标租户 ID，传入时切换当前业务，省略时显示帮助信息"}},
	"business use":                {"tenant": {description: "租户 ID 或名称（与 --tenant 互斥），省略且未指定 --tenant 时进入交互选择"}},
	"data-task dependency down":   {"task_id": {description: "数据任务 ID"}},
	"data-task dependency up":     {"task_id": {description: "数据任务 ID"}},
	"data-task detail":            {"task_id": {description: "数据任务 ID"}},
	"dataset detail":              {"dataset_id": {description: "数据集 ID"}},
	"dataset related task":        {"dataset_id": {description: "数据集 ID"}},
	"dataset related data-task":   {"dataset_id": {description: "数据集 ID"}},
	"dataset files list":          {"dataset_id": {description: "数据集 ID"}},
	"dataset files upload": {
		"dataset_id": {description: "数据集 ID"},
		"local_file": {description: "要上传的本地单个文件路径", value: "FILE"},
	},
	"deployment template detail":          {"template_id": {description: "部署模板 ID"}},
	"env connect":                         {"name": {description: "登录环境标识、环境名或简称，省略时仅连接当前已绑定环境", value: "TEXT"}},
	"env use":                             {"name": {description: "目标环境标识，可从 ml env list 获取"}},
	"feature-task detail":                 {"task_id": {description: "特征任务 ID"}},
	"feature-task execution list":         {"task_id": {description: "特征任务 ID"}},
	"feature-task execution logs search":  {"job_id": {description: "执行记录作业 ID（jobId）"}},
	"featureset model config":             {"set_id": {description: "模型特征集 ID"}},
	"featureset model export":             {"set_id": {description: "模型特征集 ID"}},
	"featureset wide config":              {"set_id": {description: "宽表特征集 ID"}},
	"featureset wide export":              {"set_id": {description: "宽表特征集 ID"}},
	"help":                                {"command": {description: "要查看帮助的命令路径，可指定多级子命令，省略时显示根命令帮助", value: "[COMMAND]..."}},
	"tree":                                {"command": {description: "要局部展开的命令路径（如 train 或 service host），省略时从根命令开始", value: "[COMMAND]..."}},
	"jupyter exec":                        {"command": {description: "要执行的远端程序及参数，建议放在 -- 之后以直接执行（不经 Shell 解析）", value: "COMMAND..."}},
	"jupyter files copy": {
		"source":     {description: "要复制的远端源文件路径"},
		"target_dir": {description: "已存在的远端目标目录路径"},
	},
	"jupyter files delete": {"path": {description: "要删除的远端文件或空目录路径"}},
	"jupyter files download": {
		"remote": {description: "要下载的远端源文件路径"},
		"local":  {description: "本地目标文件路径（须包含文件名，且父目录已存在）", value: "PATH"},
	},
	"jupyter files list":  {"path": {description: "要列出的远端目录路径，省略时列出 Jupyter 根目录"}},
	"jupyter files mkdir": {"path": {description: "要创建的远端目录路径（父目录须已存在）"}},
	"jupyter files move": {
		"source": {description: "要移动或重命名的远端源路径"},
		"target": {description: "远端目标路径（目标路径须不存在）"},
	},
	"jupyter files read": {"path": {description: "要读取的远端 UTF-8 文本文件路径"}},
	"jupyter files stat": {"path": {description: "要查询元信息的远端文件或目录路径"}},
	"jupyter files upload": {
		"local":  {description: "要上传的本地源文件路径", value: "FILE"},
		"remote": {description: "远端目标文件路径（须包含文件名）"},
	},
	"jupyter files write":                   {"path": {description: "要写入 UTF-8 文本的远端目标文件路径"}},
	"jupyter notebook run":                  {"source": {description: "要执行的本地 .ipynb 文件路径", value: "FILE"}},
	"jupyter terminal attach":               {"name": {description: "要连接的远端终端名称"}},
	"jupyter terminal close":                {"name": {description: "要关闭的远端终端名称"}},
	"kb file download":                      {"knowledge_id": {description: "原始文件对应的知识条目 ID，可从 ml kb file list 获取"}},
	"kb page show":                          {"slug": {description: "已发布 Wiki 页面的 slug，可从 ml kb page list 或 ml kb search 获取"}},
	"wiki get":                              {"url": {description: "内网 Wiki 文档的 HTTPS 地址"}},
	"kb search":                             {"query": {description: "检索已发布 Wiki 页面的关键词，提供 1～3 个，每个最多 512 个字符，匹配任意一个即可", value: "QUERY..."}},
	"model deploy":                          {"model_id": {description: "要部署的模型 ID"}},
	"model-publish version list":            {"output_id": {description: "输出 ID，可通过 ml model-publish list 获取"}},
	"model detail":                          {"model_id": {description: "模型 ID"}},
	"model source":                          {"model_id": {description: "模型 ID"}},
	"model trace": {
		"model_name":    {description: "要溯源的模型名称"},
		"model_version": {description: "要溯源的模型版本，省略时使用 " + defaultTraceVersion},
	},
	"model-build ct exec logs show": {
		"job_id":      {description: "持续训练执行记录 ID，取自执行记录列表的 JobId 列"},
		"node_job_id": {description: "节点作业 ID，取自执行详情中目标节点的作业 ID"},
	},
	"model-build ct exec list":                 {"experiment_id": {value: "TEXT", description: "持续训练 ID，与 --name 二选一"}},
	"model-build ct exec detail":               {"job_id": {description: "执行记录 ID，取自执行记录列表的 JobId 列"}},
	"model-build ct exec detail latest":        {"experiment_id": {value: "TEXT", description: "持续训练 ID，与 --name 二选一"}},
	"model-build exp clone":                      {"project_id": {description: "源离线实验 ID"}},
	"model-build exp trial exec list":          {"trial_id": {description: "Trial ID，取自 Trial 列表"}},
	"model-build exp trial exec detail":        {"job_id": {description: "执行记录 ID，取自执行记录列表的 JobId 列"}},
	"model-build exp trial exec detail latest": {"trial_id": {description: "Trial ID，取自 Trial 列表"}},
	"model-build exp trial exec logs show": {
		"job_id":      {description: "Trial 执行记录 ID，取自执行记录列表的 JobId 列"},
		"node_job_id": {description: "节点作业 ID，取自执行详情中目标节点的作业 ID"},
	},
	"model-build exp trial list":                 {"project_id": {description: "离线实验 ID"}},
	"mtp swanboard experiment config list":       {"experiment_id": {description: "训练看板实验 ID"}},
	"mtp swanboard experiment environment get":   {"experiment_id": {description: "训练看板实验 ID"}},
	"mtp swanboard experiment feature list":      {"experiment_id": {description: "训练看板实验 ID"}},
	"mtp swanboard experiment inspect":           {"experiment_id": {description: "训练看板实验 ID"}},
	"mtp swanboard experiment metrics":           {"experiment_id": {description: "训练看板实验 ID"}},
	"mtp swanboard project experiment list": {
		"project_id":   {description: "训练看板项目 ID"},
		"namespace_id": {description: "项目空间 ID"},
	},
	"mtp swanboard project namespace list": {"project_id": {description: "训练看板项目 ID"}},
	"resource template detail":             {"template_id": {description: "资源模板 ID"}},
	"sample-task execution list":           {"task_id": {description: "样本任务 ID"}},
	"sample-task period list":              {"task_id": {description: "样本任务 ID"}},
	"service deployment block":             {"service_id": {description: "服务 ID"}},
	"service deployment yaml":              {"service_id": {description: "服务 ID"}},
	"service deployment env":               {"service_id": {description: "服务 ID"}},
	"service deployment hosts":             {"service_id": {description: "服务 ID"}},
	"service deployment list":              {"service_id": {description: "服务 ID"}},
	"lm-service detail":                    {"lms_id": {description: "大模型服务 ID"}},
	"mep-cluster node list": {"cluster_name": {description: "集群名称，从 ml mep-cluster list 获取"}},
	"mep-cluster assign team list": {"cluster_name": {description: "集群名称，从 ml mep-cluster list 获取"}, "business_id": {description: "分配租户编码，从 ml mep-cluster assign list 获取"}},
	"mep-cluster assign service list": {"cluster_name": {description: "集群名称，从 ml mep-cluster list 获取"}, "business_id": {description: "分配租户编码，从 ml mep-cluster assign list 获取"}},
	"mep-cluster assign lm-service list": {"cluster_name": {description: "集群名称，从 ml mep-cluster list 获取"}, "business_id": {description: "分配租户编码，从 ml mep-cluster assign list 获取"}},
	"mep-cluster assign list": {"cluster_name": {description: "集群名称，从 ml mep-cluster list 获取"}},
	"mep-cluster pv list": {"cluster_name": {description: "集群名称，从 ml mep-cluster list 获取"}},
	"lm-service group list":                {"lms_id": {description: "大模型服务 ID"}},
	"lm-service pod log-search":            {"lms_id": {description: "大模型服务 ID"}},
	"lm-service pod log-stdout":            {"lms_id": {description: "大模型服务 ID"}},
	"lm-service pod list":                  {"lms_id": {description: "大模型服务 ID"}},
	"lm-service deployment list":           {"lms_id": {description: "大模型服务 ID"}},
	"lm-service deployment yaml":           {"lms_id": {description: "大模型服务 ID"}},
	"msg deployment block list":             {"block_id": {description: "Block ID，可通过 ml msg deployment list 查询"}},
	"msg deployment block yaml":             {"block_id": {description: "工作负载所属的 Block ID"}},
	"msg deployment node log-search":        {"deploy_id": {description: "部署 ID，可通过 ml msg deployment block list 查询"}},
	"msg deployment node list":              {"deploy_id": {description: "部署 ID，可通过 ml msg deployment block list 查询"}},
	"msg deployment env":                    {"gateway_id": {description: "模型网关 ID，可通过 ml msg list 查询"}},
	"msg deployment hosts":                  {"gateway_id": {description: "模型网关 ID，可通过 ml msg list 查询"}},
	"msg deployment list":                   {"gateway_id": {description: "模型网关 ID，可通过 ml msg list 查询"}},
	"msg deployment yaml":                   {"gateway_id": {description: "模型网关 ID，可通过 ml msg list 查询"}},
	"msg host log-search":                  {"gateway_id": {description: "模型网关 ID，可通过 ml msg list 查询"}},
	"msg host list":                        {"gateway_id": {description: "模型网关 ID，可通过 ml msg list 查询"}},
	"service host list":                    {"service_id": {description: "服务 ID"}},
	"service host log-search":              {"service_id": {description: "服务 ID"}},
	"service host log-stdout":              {"service_id": {description: "服务 ID，省略时须通过 --pod 指定目标 Pod"}},
	"service host mock":                    {"service_id": {description: "服务 ID"}},
	"service host pod-event":               {"service_id": {description: "服务 ID，省略时须同时指定 --pod 和 --cluster-name"}},
	"lm-service metrics": {
		"lms_name":    {description: "大模型服务名称"},
		"lms_version": {description: "大模型服务版本，省略时使用 " + serviceMonitorDefaultVersion},
	},
	"service metrics": {
		"model_name":    {description: "要查询监控的模型名称"},
		"model_version": {description: "要查询监控的模型版本，省略时使用 " + serviceMonitorDefaultVersion},
	},
	"service mock":          {"service_id": {description: "服务 ID"}},
	"train cancel":          {"task_id": {description: "训练任务 ID"}},
	"train clone":           {"task_id": {description: "源训练任务 ID"}},
	"train config export":   {"task_id": {description: "训练任务 ID"}},
	"train config update":   {"task_id": {description: "训练任务 ID"}},
	"train delete":          {"task_id": {description: "训练任务 ID"}},
	"train dependency down": {"task_id": {description: "训练任务 ID"}},
	"train dependency up":   {"task_id": {description: "训练任务 ID"}},
	"train detail":          {"task_id": {description: "训练任务 ID"}},
	"train history detail": {
		"task_id": {description: "训练任务 ID"},
		"job_id":  {description: "执行记录作业 ID（jobId）"},
	},
	"train history list": {"task_id": {description: "训练任务 ID"}},
	"train history logs download": {
		"task_id": {description: "训练任务 ID"},
		"job_id":  {description: "执行记录作业 ID（jobId）"},
	},
	"train history logs show": {"job_id": {description: "训练任务执行记录的作业 ID"}},
	"train instance list":     {"task_id": {description: "训练任务 ID"}},
	"train instance logs download": {
		"task_id": {description: "训练任务 ID"},
		"job_id":  {description: "执行实例作业 ID（jobId）"},
	},
	"train logs download": {
		"task_id": {description: "训练任务 ID"},
		"job_id":  {description: "作业 ID（jobId），省略时优先选择最新运行中实例，否则选择最新历史记录"},
	},
	"train start":     {"task_id": {description: "要启动的训练任务 ID"}},
	"webstudio login": {"env_id": {description: "Web Studio 实例 ID"}},
	"webstudio start": {"env_id": {description: "Web Studio 实例 ID"}},
	"webstudio stop":  {"env_id": {description: "Web Studio 实例 ID"}},
}

func helpArguments(path string, rows []output.HelpRow) []output.HelpRow {
	specs := argumentSpecs[path]
	if len(specs) == 0 {
		return rows
	}
	rows = slices.Clone(rows)
	for index := range rows {
		row := &rows[index]
		spec, ok := specs[row.Label]
		if !ok {
			continue
		}
		if spec.value != "" {
			row.Value = spec.value
		}
		if spec.description != "" {
			if row.Required {
				row.Description = []string{spec.description, "[required]"}
			} else {
				row.Description = []string{spec.description}
			}
		}
	}
	return rows
}

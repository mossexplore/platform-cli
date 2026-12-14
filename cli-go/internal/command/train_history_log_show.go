package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const (
	trainLogMaxLines      = 5000
	trainLogPrefix        = "/ai/backend/mtp/traintask/"
	advancedLogSearchPath = trainLogPrefix + "advancedLogSearch"
)

type trainLogPage struct {
	JobID      string `json:"jobId"`
	PageIndex  int64  `json:"pageIndex"`
	PageSize   int64  `json:"pageSize"`
	TotalPages int64  `json:"totalPages"`
	Start      int64  `json:"searchStartLine"`
	End        int64  `json:"searchEndLine"`
}

// page == 0 selects the last fixed-size block, including a partial final block.
func historyLogPage(jobID string, total, page, size int64) (trainLogPage, error) {
	p := trainLogPage{JobID: jobID, PageSize: size}
	if total == 0 {
		return p, nil
	}
	p.TotalPages = 1 + (total-1)/size
	if page == 0 {
		page = p.TotalPages
	}
	if page > p.TotalPages {
		return p, usageError{fmt.Errorf("查询页码超出日志范围，当前日志共 %d 行，最多 %d 页", total, p.TotalPages)}
	}
	p.PageIndex = page
	offset := (page - 1) * size
	p.Start = offset + 1
	p.End = offset + min(size, total-offset)
	return p, nil
}

func newTrainHistoryLogShow(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use: "show JOB_ID", Short: "查看训练任务执行记录日志",
		Long:        "查看训练任务执行记录日志。\n\n默认查看最后一页，每次最多查询 5000 行。多个 Pod 时使用第一个 Pod 的日志统计。查询不会触发归档或下载文件。",
		Annotations: map[string]string{"text_output": "true"},
		Example: `# 查看执行记录的最后一页日志
ml train history logs show JOB_ID

# 查看第一页日志
ml train history logs show JOB_ID --page 1

# 每页 1000 行，查看第 2 页日志
ml train history logs show JOB_ID --page 2 --page-size 1000`,
	}
	page, size := addHistoryLogFlags(cmd)
	cmd.Args = func(cmd *cobra.Command, args []string) error {
		if err := positional(1)(cmd, args); err != nil {
			return err
		}
		return validatePagination(*page, *size, trainLogMaxLines)
	}
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		requested := historyLogRequestedPage(cmd, *page)
		return showHistoryLog(cmd, api, args[0], requested, int64(*size), format)
	})
	return cmd
}

func addHistoryLogFlags(cmd *cobra.Command) (*int, *int) {
	page, size := pagination(cmd, trainLogMaxLines, trainLogMaxLines)
	setOptionHelp(cmd, "page", "查询页码，省略时查看最后一页")
	setOptionNoDefault(cmd, "page")
	setOptionHelp(cmd, "page-size", "每页日志行数")
	outputFlag(cmd)
	return page, size
}

func historyLogRequestedPage(cmd *cobra.Command, page int) int64 {
	if !cmd.Flags().Changed("page") {
		return 0
	}
	return int64(page)
}

func checkHistoryLogJob(ctx context.Context, api *platform.API, jobID string) error {
	raw, err := api.JSON(ctx, http.MethodPost, trainLogPrefix+"queryModelTaskDetail", nil, map[string]string{"jobId": jobID})
	if err != nil {
		return err
	}
	var reply struct {
		Result struct {
			Code *int   `json:"code"`
			Des  string `json:"des"`
		} `json:"result"`
	}
	if json.Unmarshal(raw, &reply) != nil || reply.Result.Code == nil {
		return errors.New("查询训练任务详情失败，响应缺少有效的 result.code")
	}
	if *reply.Result.Code != 0 {
		return fmt.Errorf("查询训练任务详情失败\ncode：%d\ndes：%s", *reply.Result.Code, reply.Result.Des)
	}
	return nil
}

func showHistoryLog(cmd *cobra.Command, api *platform.API, jobID string, requested, size int64, format string) error {
	ctx := cmd.Context()
	if err := checkHistoryLogJob(ctx, api, jobID); err != nil {
		return err
	}
	data := map[string]any{"jobId": jobID, "businessId": api.BusinessID(), "isTrace": "false"}
	post := func(path string) (json.RawMessage, error) {
		return api.JSON(ctx, http.MethodPost, path, nil, map[string]any{"version": "1.0", "meta": map[string]string{"uuid": localstate.NewID()}, "data": data})
	}
	summary, err := post(trainLogPrefix + "job/logs/totalLineNum")
	if err != nil {
		return err
	}
	result, err := platform.Result(summary, "查询训练日志总行数", false)
	if err != nil {
		return err
	}
	var pods []json.RawMessage
	if json.Unmarshal(result["data"], &pods) != nil || pods == nil {
		return errors.New("日志统计响应缺少有效的 data 数组")
	}
	var total, fileSize int64
	if len(pods) > 0 {
		var first struct {
			Total *int64 `json:"totalLineNum"`
			Size  *int64 `json:"fileSize"`
		}
		if json.Unmarshal(pods[0], &first) != nil || first.Total == nil || first.Size == nil || *first.Total < 0 || *first.Size < 0 {
			return errors.New("第一个 Pod 的日志总行数或文件大小无效")
		}
		total, fileSize = *first.Total, *first.Size
	}
	page, err := historyLogPage(jobID, total, requested, size)
	if err != nil {
		return err
	}
	var search json.RawMessage
	logs := platform.Record{"logs": json.RawMessage("[]")}
	if total > 0 {
		data["searchStartLine"], data["searchEndLine"] = page.Start, page.End
		data["regex"], data["caseSensitive"] = false, false
		search, err = post(advancedLogSearchPath)
		if err != nil {
			return err
		}
		logs, err = platform.Result(search, "查询训练任务日志", false)
		if err != nil {
			return err
		}
	}
	if agentMode(cmd) {
		entries, err := responseRecords(logs, "logs")
		if err != nil {
			return err
		}
		return agentResult(cmd, struct {
			trainLogPage
			Total    int64             `json:"totalLineNum"`
			FileSize int64             `json:"fileSize"`
			Logs     []platform.Record `json:"logs"`
			Fields   map[string]string `json:"fields"`
		}{page, total, fileSize, entries, map[string]string{
			"totalLineNum": "日志总行数", "fileSize": "日志文件大小（字节）",
			"pageIndex": "当前查询页码", "pageSize": "每页最大日志行数", "totalPages": "总页数",
			"searchStartLine": "查询起始行（含）", "searchEndLine": "查询结束行（含）",
		}})
	}
	out := cmd.OutOrStdout()
	if format == "json" {
		return output.JSON(out, struct {
			trainLogPage
			Summary json.RawMessage `json:"summary"`
			Search  json.RawMessage `json:"search"`
		}{page, summary, search})
	}
	text, err := firstLogText(logs)
	if err != nil {
		return err
	}
	if text == "" {
		text = "暂无日志\n"
	}
	return renderHistoryLogText(out, page, total, fileSize, text)
}

func renderHistoryLogText(out io.Writer, page trainLogPage, total, fileSize int64, text string) error {
	start, end := "-", "-"
	if total > 0 {
		start, end = fmt.Sprint(page.Start), fmt.Sprint(page.End)
	}
	fields := output.Fields{
		{Key: "日志总行数", Value: fmt.Sprint(total)},
		{Key: "当前日志文件大小", Value: trainFileSize(float64(fileSize))},
		{Key: "页码", Value: fmt.Sprintf("%d（共 %d 页）", page.PageIndex, page.TotalPages)},
		{Key: "查询起始行", Value: start},
		{Key: "查询结束行", Value: end},
	}
	if err := output.WriteSectionHeading(out, "日志元数据信息", 1); err != nil {
		return err
	}
	if err := fields.Table(out); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(out); err != nil {
		return err
	}
	if err := output.WriteSectionHeading(out, "日志内容：", 2); err != nil {
		return err
	}
	_, err := io.WriteString(out, text)
	return err
}

package command

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

const historyPageSize = 20

var historyColumns = []recordColumn{{"执行时间", "time"}, {"环境", "env"}, {"结果", "status"}, {"耗时", "duration_ms"}, {"命令", "command"}}
var historyStatuses = EnumSpec{{Code: "success", Label: "成功"}, {Code: "failed", Label: "失败"}, {Code: "interrupted", Label: "中断"}}

func historyDuration(ms int64) string { return fmt.Sprintf("%.2fs", float64(ms)/1000) }

func newHistory(options Options) *cobra.Command {
	group := &cobra.Command{
		Use:   "history",
		Short: "查看和管理本地命令历史",
		Long:  "查看和管理本地命令执行历史。不带子命令运行时等同于 ml history list（不接受其选项）。",
		Args:  positional(0),
	}
	list := &cobra.Command{Use: "list", Short: "查询本地命令执行历史", Args: positional(0)}
	limit := list.Flags().Int("limit", historyPageSize, "")
	setOptionRange(list, "limit", "[1<=x<=1000]")
	setOptionNoDefault(list, "limit")
	setOptionHelp(list, "limit", fmt.Sprintf("最多显示的记录条数，省略时交互表格显示全部、非交互/JSON 模式默认 %d 条", historyPageSize))
	query := list.Flags().String("search", "", "命令内容关键字（子串匹配，不区分大小写）")
	env := list.Flags().String("env", "", "命令执行前所在的环境标识（精确匹配）")
	status := list.Flags().String("status", "", "")
	statusFilters := historyStatuses.allFilters()
	setOptionHelp(list, "status", "命令执行结果", statusFilters.labeledInputs()...)
	format := list.Flags().StringP("output", "o", "table", "输出格式为 table 或 json")
	list.RunE = func(cmd *cobra.Command, _ []string) error {
		_, known := statusFilters.find(*status)
		if *limit < 1 || *limit > 1000 || (*format != "json" && *format != "table") ||
			(*status != "" && !known) {
			return usageError{errors.New("limit、status 或 output 超出有效范围")}
		}
		paths, err := options.Paths()
		if err != nil {
			return err
		}
		rows, damaged, err := paths.ReadHistory()
		if err != nil {
			return err
		}
		if damaged != 0 {
			_ = output.WriteWarningLine(cmd.ErrOrStderr(), fmt.Sprintf("历史文件有 %d 条损坏记录，已跳过", damaged))
		}
		in, inOK := cmd.InOrStdin().(*os.File)
		out, outOK := cmd.OutOrStdout().(*os.File)
		browse := *format == "table" && inOK && outOK && term.IsTerminal(int(in.Fd())) && term.IsTerminal(int(out.Fd()))
		maxRows := *limit
		if browse && !cmd.Flags().Changed("limit") {
			maxRows = len(rows)
		}
		filtered := []localstate.HistoryEntry{}
		slices.Reverse(rows)
		slices.SortStableFunc(rows, func(a, b localstate.HistoryEntry) int {
			if a.Started < b.Started {
				return 1
			}
			if a.Started > b.Started {
				return -1
			}
			return 0
		})
		for _, row := range rows {
			if *query != "" && !strings.Contains(strings.ToLower(row.Command), strings.ToLower(*query)) ||
				*env != "" && (row.Before == nil || *row.Before != *env) || *status != "" && row.Status != *status {
				continue
			}
			row.Key = ""
			filtered = append(filtered, row)
			if len(filtered) == maxRows {
				break
			}
		}
		if agentMode(cmd) {
			type historyItem struct {
				localstate.HistoryEntry
				Display map[string]string `json:"display"`
			}
			items := make([]historyItem, 0, len(filtered))
			for _, row := range filtered {
				display := map[string]string{"duration_ms": historyDuration(row.Duration)}
				if label := historyStatuses.Label(row.Status); label != row.Status {
					display["status"] = label
				}
				items = append(items, historyItem{row, display})
			}
			v := output.AgentList(items, map[string]string{
				"display":    "结果与耗时的展示值",
				"time":       "执行时间",
				"started_at": "开始时间（Unix 秒）", "finished_at": "结束时间（Unix 秒）",
				"duration_ms": "耗时（毫秒）", "command": "命令",
				"env": "执行前环境", "env_after": "执行后环境",
				"config": "配置路径", "cwd": "工作目录",
				"business_id": "业务 ID", "version": "CLI 版本",
				"exit_code": "退出码", "status": historyStatuses.FieldDesc("结果状态"),
				"redacted": "是否脱敏", "truncated": "是否截断",
			}, "limited", 0, 0, nil)
			v["columns"] = agentColumns(historyColumns)
			return agentResult(cmd, v)
		}
		if *format == "json" {
			return output.JSON(cmd.OutOrStdout(), filtered)
		}
		if browse && len(filtered) > 0 {
			return browseHistory(cmd.Context(), in, out, cmd.ErrOrStderr(), filtered)
		}
		return renderHistory(cmd.OutOrStdout(), filtered)
	}
	group.RunE = list.RunE
	clear := &cobra.Command{
		Use:   "clear",
		Short: "清理本地命令历史记录",
		Long:  "清理本地命令历史记录。不带 --env、--before 时将清空全部历史；删除前需确认，非交互运行必须指定 --yes。",
		Args:  positional(0),
	}
	targetEnv := clear.Flags().String("env", "", "命令执行前所在的环境标识（精确匹配），省略时覆盖全部环境")
	before := clear.Flags().String("before", "", "截止北京时间（格式 YYYY-MM-DD HH:mm:ss），仅清理早于该时间的记录，省略时覆盖全部时间")
	yes := clear.Flags().Bool("yes", false, "跳过删除确认（非交互清理时必填）")
	clear.RunE = func(cmd *cobra.Command, _ []string) error {
		var cutoff time.Time
		var err error
		if cmd.Flags().Changed("before") {
			cutoff, err = time.ParseInLocation("2006-01-02 15:04:05", *before, beijing)
			if err != nil {
				return usageError{errors.New("时间须为 YYYY-MM-DD HH:mm:ss 北京时间")}
			}
		}
		paths, err := options.Paths()
		if err != nil {
			return err
		}
		rows, _, err := paths.ReadHistory()
		if err != nil {
			return err
		}
		selected := map[string]bool{}
		for _, row := range rows {
			if *targetEnv != "" && (row.Before == nil || *row.Before != *targetEnv) ||
				!cutoff.IsZero() && row.Started >= float64(cutoff.Unix()) {
				continue
			}
			selected[row.Key] = true
		}
		if len(selected) == 0 {
			if agentMode(cmd) {
				return agentResult(cmd, map[string]int{"deleted": 0})
			}
			fmt.Fprintln(cmd.ErrOrStderr(), "[成功] 已清理 0 条历史记录")
			return nil
		}
		in, interactive := cmd.InOrStdin().(*os.File)
		if !*yes && (!interactive || !term.IsTerminal(int(in.Fd()))) {
			return errors.New("非交互清理必须传入 --yes")
		}
		approved, err := approve(cmd, fmt.Sprintf("将删除 %d 条历史记录，是否继续？", len(selected)))
		if err != nil {
			return err
		}
		count := 0
		if approved {
			count, err = paths.ClearHistory(selected)
			if err != nil {
				return err
			}
		}
		if agentMode(cmd) {
			return agentResult(cmd, map[string]any{"deleted": count, "confirmed": approved})
		}
		_, err = fmt.Fprintf(cmd.ErrOrStderr(), "[成功] 已清理 %d 条历史记录\n", count)
		return err
	}
	group.AddCommand(list, clear)
	return group
}

func renderHistory(out io.Writer, rows []localstate.HistoryEntry) error {
	table := make([][]string, 0, len(rows))
	for _, row := range rows {
		env := "-"
		if row.Before != nil {
			env = *row.Before
		}
		state := historyStatuses.Label(row.Status)
		table = append(table, []string{row.Time, env, state, historyDuration(row.Duration), row.Command})
	}
	if err := output.Table(out, columnTitles(historyColumns), table); err != nil {
		return err
	}
	if len(rows) == 0 {
		_, err := fmt.Fprintln(out, "暂无匹配的历史记录")
		return err
	}
	return nil
}

func browseHistory(ctx context.Context, in io.Reader, out, prompts io.Writer, rows []localstate.HistoryEntry) error {
	page, pages := 0, (len(rows)+historyPageSize-1)/historyPageSize
	reader := bufio.NewReader(in)
render:
	for {
		start := page * historyPageSize
		if err := renderHistory(out, rows[start:min(start+historyPageSize, len(rows))]); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(out, "第 %d / %d 页 · 共 %d 条记录\n", page+1, pages, len(rows)); err != nil {
			return err
		}
		for {
			fmt.Fprint(prompts, "[n] 下一页  [p] 上一页  [q] 退出，请输入：")
			type input struct {
				line string
				err  error
			}
			result := make(chan input, 1)
			// A console read can block after Ctrl+C until the process exits.
			go func() {
				line, err := reader.ReadString('\n')
				result <- input{line, err}
			}()
			select {
			case <-ctx.Done():
				return nil
			case answer := <-result:
				if answer.err != nil {
					if errors.Is(answer.err, io.EOF) {
						return nil
					}
					return answer.err
				}
				switch strings.ToLower(strings.TrimSpace(answer.line)) {
				case "q":
					return nil
				case "n":
					if page+1 < pages {
						page++
						continue render
					}
					fmt.Fprintln(prompts, "已经是最后一页")
				case "p":
					if page > 0 {
						page--
						continue render
					}
					fmt.Fprintln(prompts, "已经是第一页")
				default:
					fmt.Fprintln(prompts, "请输入 n、p 或 q 后按回车")
				}
			}
		}
	}
}

type historyInvocation struct {
	paths localstate.Paths
	start time.Time
	entry localstate.HistoryEntry
}

func startHistory(cmd *cobra.Command, options Options) *historyInvocation {
	path := cmd.CommandPath()
	if strings.HasPrefix(path, "ml message ") || path == "ml" || path == "ml auth ping tick" || strings.HasPrefix(path, "ml tree") || strings.HasPrefix(path, "ml history") ||
		path == "ml help" || (path == "ml business" && cmd.Flags().NArg() == 0) || os.Getenv("ML_HISTORY") == "0" {
		return nil
	}
	paths, err := options.Paths()
	if err != nil {
		return nil
	}
	now := time.Now()
	command, redacted, truncated := formatHistoryCommand(path, options.Args)
	cwd, _ := os.Getwd()
	return &historyInvocation{paths: paths, start: now, entry: localstate.HistoryEntry{
		Time: now.In(beijing).Format("2006-01-02 15:04:05"), Started: float64(now.UnixNano()) / 1e9, Command: command,
		Config: paths.Config(), CWD: cwd, Before: paths.CurrentEnvironment(), Version: options.Version, Redacted: redacted,
		Truncated: truncated,
	}}
}

func (record *historyInvocation) finish(code int, options Options) {
	if record == nil {
		return
	}
	now := time.Now()
	entry := record.entry
	entry.Finished, entry.Duration = float64(now.UnixNano())/1e9, now.Sub(record.start).Milliseconds()
	entry.After, entry.ExitCode = record.paths.CurrentEnvironment(), code
	entry.Status = "failed"
	if code == 0 {
		entry.Status = "success"
	} else if code == 130 {
		entry.Status = "interrupted"
	}
	if err := record.paths.AppendHistory(entry); err != nil {
		_ = output.WriteWarningLine(options.Stderr, "无法保存本次命令历史")
	}
}

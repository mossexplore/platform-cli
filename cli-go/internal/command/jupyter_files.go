package command

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/jupyter"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/spf13/cobra"
)

type runFileOperation func(*cobra.Command, []string, *jupyter.Client, string) (any, error)

const jupyterWriteNotice = "[合规提示] 本命令仅用于写入获准的源码文本。\n" +
	"禁止通过 Base64 等编码方式传输二进制文件或其他未经批准的内容。相关写入操作将纳入审计。"

func newJupyterFiles(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "files", Short: "管理远端 Jupyter 文件与目录"}
	add := func(use, short string, argsCount int, operation runFileOperation) *cobra.Command {
		cmd := &cobra.Command{Use: use, Short: short, Args: positional(argsCount), Annotations: map[string]string{"text_output": "true"}}
		format := cmd.Flags().StringP("output", "o", "text", "输出格式为 text 或 json")
		cmd.Flags().String("studio-id", "", jupyterStudioIDHelp)
		run := withJupyter(options, load, func(cmd *cobra.Command, args []string, client *jupyter.Client, format string) error {
			data, err := operation(cmd, args, client, format)
			if err != nil || data == nil {
				return err
			}
			raw, err := json.Marshal(data)
			if err != nil {
				return err
			}
			var decoded any
			decoder := json.NewDecoder(bytes.NewReader(raw))
			decoder.UseNumber()
			if err := decoder.Decode(&decoded); err != nil {
				return err
			}
			convertJupyterDates(decoded)
			if agentMode(cmd) {
				if cmd.Name() == "list" {
					model, ok := decoded.(map[string]any)
					if !ok {
						return errors.New("无效目录响应")
					}
					items, ok := model["content"].([]any)
					if !ok {
						return errors.New("缺少目录内容")
					}
					fields := map[string]string{
						"name": "名称", "path": "远端路径",
						"type": "条目类型", "writable": "是否可写",
						"created": "创建时间", "last_modified": "更新时间",
						"size": "文件大小（字节）", "mimetype": "MIME 类型",
						"format": "内容格式", "hash": "内容哈希",
						"hash_algorithm": "哈希算法",
					}
					rows := make([]map[string]any, 0, len(items))
					for _, item := range items {
						entry, ok := item.(map[string]any)
						if !ok {
							return errors.New("目录内容包含无效条目")
						}
						row := make(map[string]any)
						for key := range fields {
							if value, ok := entry[key]; ok {
								row[key] = value
							}
						}
						rows = append(rows, row)
					}
					v := output.AgentList(rows, fields, "unpaged", 0, 0, nil)
					v["columns"] = agentColumns([]recordColumn{{"名称", "name"}, {"类型", "type"}, {"大小（字节）", "size"}, {"更新时间", "last_modified"}, {"远端路径", "path"}})
					v["path"] = model["path"]
					return agentResult(cmd, v)
				}
				return agentResult(cmd, decoded)
			}
			if format == "json" {
				return output.JSON(cmd.OutOrStdout(), client.Result(decoded))
			}
			return output.JSON(cmd.OutOrStdout(), decoded)
		})
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			err := run(cmd, args)
			var usage usageError
			if err == nil || isConfirmationError(err) || !strings.EqualFold(*format, "json") || errors.As(err, &usage) || cmd.Context().Err() != nil {
				return err
			}
			if writeErr := output.JSON(cmd.OutOrStdout(), map[string]string{"status": "FAILED", "error": terminalControl.ReplaceAllString(err.Error(), "")}); writeErr != nil {
				return writeErr
			}
			return silentExit(1)
		}
		group.AddCommand(cmd)
		return cmd
	}
	list := add("list [PATH]", "列出远端目录的一层内容", 0, func(cmd *cobra.Command, args []string, client *jupyter.Client, _ string) (any, error) {
		path := ""
		if len(args) == 1 {
			path = args[0]
		}
		model, err := client.Get(cmd.Context(), path, true, "")
		if err == nil && model.Text("type") != "directory" {
			err = errors.New("list 目标必须是目录")
		}
		return model, err
	})
	list.Args = maximumArgs(1)
	stat := add("stat PATH", "查询远端文件或目录元信息", 1, func(cmd *cobra.Command, args []string, client *jupyter.Client, _ string) (any, error) {
		return client.Get(cmd.Context(), args[0], false, "")
	})
	stat.Long = "查询远端文件或目录的类型、大小、修改时间和可写性，不下载文件内容。"
	read := add("read PATH", "读取远端 UTF-8 文本文件内容", 1, readJupyterFile)
	read.Long = "读取远端 UTF-8 文本文件，可按起止行号（含首尾行）截取；读取时需先拉取完整文件。"
	read.Flags().Int("start-line", 1, "起始行号（从 1 开始，含该行）")
	read.Flags().Int("end-line", 0, "结束行号（含该行），省略时读到文件末尾")
	setOptionRange(read, "start-line", "[x>=1]")
	setOptionRange(read, "end-line", "[x>=1]")
	setOptionNoDefault(read, "end-line")
	write := add("write PATH", "写入内容到远端 UTF-8 文件", 1,
		func(cmd *cobra.Command, args []string, client *jupyter.Client, _ string) (any, error) {
			overwrite, _ := cmd.Flags().GetBool("overwrite")
			data, err := jupyterInput(cmd, args)
			if err != nil {
				return nil, err
			}
			if _, err := fmt.Fprintln(cmd.ErrOrStderr(), jupyterWriteNotice); err != nil {
				return nil, fmt.Errorf("显示写入合规提示失败：%w", err)
			}
			return client.Save(cmd.Context(), args[0], data, overwrite, true)
		})
	write.Long = "从本地 UTF-8 文件或标准输入读取内容并写入远端文件。"
	write.Flags().String("from-file", "", "本地 UTF-8 来源文件路径（与 --stdin 互斥且二选一）")
	setOptionType(write, "from-file", "FILE")
	write.Flags().Bool("stdin", false, "从标准输入读取 UTF-8 文本（与 --from-file 互斥且二选一）")
	write.Flags().Bool("overwrite", false, "允许覆盖已存在的远端目标文件")
	mkdir := add("mkdir PATH", "创建远端目录", 1, func(cmd *cobra.Command, args []string, client *jupyter.Client, _ string) (any, error) {
		return client.Mkdir(cmd.Context(), args[0])
	})
	mkdir.Long = "在远端创建单个目录，其父目录必须已存在。"
	upload := add("upload LOCAL REMOTE", "上传本地单文件到远端", 2, func(cmd *cobra.Command, args []string, client *jupyter.Client, _ string) (any, error) {
		overwrite, _ := cmd.Flags().GetBool("overwrite")
		data, err := jupyterInput(cmd, args)
		if err != nil {
			return nil, err
		}
		return client.Save(cmd.Context(), args[1], data, overwrite, false)
	})
	upload.Long = "上传本地单文件（支持二进制）到远端。REMOTE 须包含目标文件名。"
	upload.Example = "# 上传本地文件到远端指定路径（须包含目标文件名）\nml jupyter files upload ./train.py work/train.py\n\n" +
		"# 覆盖已存在的远端文件\nml jupyter files upload ./train.py work/train.py --overwrite"
	upload.Flags().Bool("overwrite", false, "允许覆盖已存在的远端目标文件")
	download := add("download REMOTE LOCAL", "下载远端单文件到本地", 2, func(cmd *cobra.Command, args []string, client *jupyter.Client, _ string) (any, error) {
		overwrite, _ := cmd.Flags().GetBool("overwrite")
		return client.Download(cmd.Context(), args[0], args[1], overwrite)
	})
	download.Long = "下载远端单文件到本地。LOCAL 须包含目标文件名，且本地父目录必须已存在。"
	download.Flags().Bool("overwrite", false, "允许覆盖已存在的本地目标文件")
	move := add("move SOURCE TARGET", "移动或重命名远端文件或目录", 2, func(cmd *cobra.Command, args []string, client *jupyter.Client, _ string) (any, error) {
		return client.Move(cmd.Context(), args[0], args[1])
	})
	move.Long = "移动或重命名远端文件或目录，目标路径必须不存在（不覆盖已有目标）。"
	copyCmd := add("copy SOURCE TARGET_DIR", "复制远端单文件到已有目录", 2, func(cmd *cobra.Command, args []string, client *jupyter.Client, _ string) (any, error) {
		return client.Copy(cmd.Context(), args[0], args[1])
	})
	copyCmd.Long = "复制远端单文件到已有目录，新文件名由 Jupyter 自动决定。"
	del := add("delete PATH", "删除远端文件或空目录", 1, func(cmd *cobra.Command, args []string, client *jupyter.Client, _ string) (any, error) {
		return client.Delete(cmd.Context(), args[0])
	})
	del.Long = "删除指定的远端文件或空目录。不递归。命中环境人工确认规则时，须在获准的渠道确认后执行。"
	return group
}

var terminalControl = regexp.MustCompile("\\x1b\\][^\\x07\\x1b]*(?:\\x07|\\x1b\\\\)|\\x1b\\[[0-?]*[ -/]*[@-~]|[\\x00-\\x08\\x0b-\\x1f\\x7f]")
var pythonLineBreak = regexp.MustCompile("\\r\\n|[\\r\\n\\x0b\\x0c\\x1c-\\x1e\\x{85}\\x{2028}\\x{2029}]")

func readJupyterFile(cmd *cobra.Command, args []string, client *jupyter.Client, format string) (any, error) {
	first, _ := cmd.Flags().GetInt("start-line")
	last, _ := cmd.Flags().GetInt("end-line")
	lastSet := cmd.Flags().Changed("end-line")
	if first < 1 || lastSet && last < first {
		return nil, errors.New("行范围无效，结束行不能小于起始行")
	}
	model, err := client.Get(cmd.Context(), args[0], true, "text")
	if err != nil {
		return nil, err
	}
	content, err := jupyter.TextContent(model["content"])
	if err != nil {
		return nil, err
	}
	positions := []int{0}
	for _, boundary := range pythonLineBreak.FindAllStringIndex(content, -1) {
		positions = append(positions, boundary[1])
	}
	if positions[len(positions)-1] != len(content) {
		positions = append(positions, len(content))
	}
	startPosition := positions[min(first-1, len(positions)-1)]
	endPosition, endValue := len(content), any(nil)
	if lastSet {
		endPosition, endValue = positions[min(last, len(positions)-1)], last
	}
	text := content[startPosition:endPosition]
	if format == "json" {
		return map[string]any{"path": args[0], "content": text, "start_line": first, "end_line": endValue}, nil
	}
	_, err = io.WriteString(cmd.OutOrStdout(), terminalControl.ReplaceAllString(text, ""))
	return nil, err
}

func convertJupyterDates(value any) {
	switch current := value.(type) {
	case map[string]any:
		for key, item := range current {
			if key == "created" || key == "last_modified" {
				raw, _ := json.Marshal(item)
				current[key] = dateText(raw)
			} else {
				convertJupyterDates(item)
			}
		}
	case []any:
		for _, item := range current {
			convertJupyterDates(item)
		}
	}
}

type silentExit int

func (s silentExit) Error() string { return fmt.Sprintf("exit %d", s) }

type jupyterInputKey struct{}

func jupyterInput(cmd *cobra.Command, args []string) ([]byte, error) {
	if data, ok := cmd.Context().Value(jupyterInputKey{}).([]byte); ok {
		return data, nil
	}
	if cmd.Name() == "upload" || cmd.Name() == "run" {
		return os.ReadFile(args[0])
	}
	path, _ := cmd.Flags().GetString("from-file")
	stdin, _ := cmd.Flags().GetBool("stdin")
	if (path != "") == stdin {
		return nil, usageError{errors.New("--from-file 与 --stdin 必须且只能指定一个")}
	}
	if stdin {
		return io.ReadAll(cmd.InOrStdin())
	}
	return os.ReadFile(path)
}

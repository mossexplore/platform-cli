package command

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func TestRegisteredCommandHelp(t *testing.T) {
	t.Setenv("TERMINAL_WIDTH", "160")
	paths := kbPaths(t)
	root := newRoot(Options{Version: "test", KBSettings: paths.KBSettings})
	root.InitDefaultHelpCmd()
	var check func(*cobra.Command)
	check = func(cmd *cobra.Command) {
		t.Run(cmd.CommandPath(), func(t *testing.T) {
			args := strings.Fields(cmd.CommandPath())[1:]
			render := func(width, flag string) string {
				t.Setenv("TERMINAL_WIDTH", width)
				var stdout, stderr bytes.Buffer
				code := Run(context.Background(), Options{
					Args: append(args, flag), Version: "test", Stdout: &stdout, Stderr: &stderr,
					Paths: func() (localstate.Paths, error) {
						if cmd == root {
							return fixtureConfig(t, t.TempDir(), "https://preview.example.test", "", false, "mlops", ""), nil
						}
						if strings.HasPrefix(cmd.CommandPath(), "ml yaml ") || cmd.CommandPath() == "ml mep-cluster list" {
							return paths, nil
						}
						t.Fatal("help tried to read local state")
						return localstate.Paths{}, nil
					},
					KBSettings: paths.KBSettings,
				})
				if code != 0 || stderr.Len() != 0 {
					t.Fatalf("help %s: exit %d, stderr %q", flag, code, &stderr)
				}
				return stdout.String()
			}
			help := render("160", "--help")
			if shortHelp := render("160", "-h"); shortHelp != help {
				t.Fatal("-h differs from --help")
			}
			if !strings.Contains(help, " Usage: "+cmd.CommandPath()) ||
				!strings.Contains(help, "╭─ Options ") || strings.Contains(help, "ML_AGENT=1") ||
				strings.Contains(help, "├") || strings.Contains(help, "╭─ 示例") {
				t.Fatalf("unexpected help output:\n%s", help)
			}
			if strings.Contains(help, "可选枚举值") {
				t.Fatalf("legacy enum label in help:\n%s", help)
			}
			for _, line := range strings.Split(help, "\n") {
				content := strings.TrimRight(strings.Trim(line, "│"), " ")
				if strings.Contains(content, "、 ") || strings.Contains(content, "： ") {
					t.Fatalf("inconsistent spacing in help line %q:\n%s", line, help)
				}
			}
			// Check Short has no trailing punctuation for visible commands.
			if !cmd.Hidden && cmd.Short != "" {
				last, _ := utf8.DecodeLastRuneInString(cmd.Short)
				if unicode.IsPunct(last) {
					t.Errorf("Short ends with punctuation: %q", cmd.Short)
				}
			}

			wantAgent := "输出适合 Agent 的紧凑 JSON"
			if cmd.Flags().Lookup("output") != nil {
				wantAgent = "输出适合 Agent 的紧凑 JSON（与 -o 互斥）"
			}
			var helpLine, agentLine bool
			for _, line := range strings.Split(help, "\n") {
				fields := strings.Fields(line)
				if len(fields) < 3 || fields[0] != "│" {
					continue
				}
				if fields[1] == "--help" {
					helpLine = fields[2] == "-h" && strings.Contains(line, helpDescription)
				}
				if fields[1] == "--agent" {
					agentLine = strings.Contains(line, wantAgent) && !strings.Contains(line, "--json")
				}
			}
			if !helpLine {
				t.Fatalf("missing or incorrect --help option:\n%s", help)
			}
			if ignoresAgentHelp(cmd) {
				if agentLine {
					t.Fatalf("command ignoring --agent should hide --agent in help:\n%s", help)
				}
			} else if !agentLine {
				t.Fatalf("missing or incorrect --agent option:\n%s", help)
			}

			cmd.InitDefaultHelpFlag()
			cmd.InitDefaultVersionFlag()
			cmd.InheritedFlags()
			cmd.Flags().VisitAll(func(flag *pflag.Flag) {
				if flag.Hidden || (flag.Name == "agent" && ignoresAgentHelp(cmd)) {
					return
				}
				if !strings.Contains(help, "--"+flag.Name) {
					t.Errorf("flag --%s missing from help", flag.Name)
				}
				row := liveHelpOption(flag)
				if !hasHelpDescription(row.Description) {
					t.Errorf("flag --%s has empty help description", flag.Name)
				}
				if flag.Name == "output" {
					joined := strings.Join(row.Description, "\n")
					if !strings.HasPrefix(joined, "结果输出格式，可选值：") || !strings.Contains(joined, "[default: ") || strings.Contains(joined, "output_format") {
						t.Errorf("inconsistent --output help description: %q", joined)
					}
				}
			})
			groups := helpCommandGroups(cmd)
			for _, arg := range helpArguments(helpPath(cmd), liveHelpPage(cmd, len(groups) > 0).Arguments) {
				if !hasHelpDescription(arg.Description) {
					t.Errorf("argument %q has empty help description", arg.Label)
				}
			}
			if helpPath(cmd) == "" {
				for _, group := range groups {
					if group.Title == "Commands" {
						t.Errorf("root command has ungrouped commands: %+v", group.Rows)
					}
				}
			}
			wantFooter := `运行 "` + cmd.CommandPath() + ` <command> --help" 查看子命令的详细用法`
			if len(groups) > 0 {
				if !strings.Contains(help, wantFooter) {
					t.Errorf("parent help missing footer %q:\n%s", wantFooter, help)
				}
			} else if strings.Contains(help, "查看子命令的详细用法") {
				t.Errorf("leaf help should not include subcommand footer:\n%s", help)
			}
			if cmd.Example != "" {
				if !strings.Contains(help, "\n Examples:\n") || strings.Contains(help, "\n示例\n") {
					t.Errorf("expected Examples: section for %s:\n%s", cmd.CommandPath(), help)
				}
			}
			for _, child := range cmd.Commands() {
				if child.IsAvailableCommand() {
					if !strings.Contains(help, "│ "+child.Name()+" ") {
						t.Errorf("child %q missing from Commands", child.Name())
					}
					if !strings.Contains(help, child.Short) {
						t.Errorf("child %q Short %q not matched in parent help:\n%s", child.Name(), child.Short, help)
					}
				}
			}

			// Verify 80-column rendering quality: no truncation, no trailing spaces on non-panel lines.
			narrow := render("80", "--help")
			if strings.Contains(narrow, "…") {
				t.Errorf("80-column help contains truncation ellipsis:\n%s", narrow)
			}
			for _, line := range strings.Split(narrow, "\n") {
				isPanel := strings.HasPrefix(line, "╭") || strings.HasPrefix(line, "│") || strings.HasPrefix(line, "╰")
				if !isPanel && strings.HasSuffix(line, " ") {
					t.Errorf("non-panel line has trailing spaces: %q", line)
				}
				if !isPanel {
					trimmed := strings.TrimSpace(line)
					if trimmed != "" {
						first, _ := utf8.DecodeRuneInString(trimmed)
						if strings.ContainsRune("，。、；：？！）】》”’", first) {
							t.Errorf("closing punctuation at line start: %q", line)
						}
					}
				}
			}
		})
		for _, child := range cmd.Commands() {
			if child.IsAvailableCommand() || child.Name() == "help" {
				check(child)
			}
		}
	}
	check(root)
}

func TestHelpLayout(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	t.Setenv("COLUMNS", "80")
	for _, tc := range []struct {
		path, width, fixture string
	}{
		{"train", "80", "train-help.txt"},
		{"algorithm clone", "80", "algorithm-clone-help.txt"},
		{"jupyter exec", "48", "jupyter-exec-help.txt"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			t.Setenv("TERMINAL_WIDTH", tc.width)
			want, err := os.ReadFile("testdata/" + tc.fixture)
			if err != nil {
				t.Fatal(err)
			}
			fixture := strings.ReplaceAll(string(want), "\r\n", "\n")
			code, out, stderr := run(t, localstate.Paths{}, append(strings.Fields(tc.path), "--help")...)
			if code != 0 || stderr != "" || out != fixture+"\n" {
				t.Fatalf("help differs from fixture: exit %d, stderr %q\n%s", code, stderr, out)
			}
		})
	}
}

func TestPaginationHelpUsesCurrentFlags(t *testing.T) {
	t.Setenv("TERMINAL_WIDTH", "160")
	paths := kbPaths(t)
	for _, tc := range []struct{ path, pageHelp, sizeHelp string }{
		{"train history logs show", "[x>=1] 查询页码，省略时查看最后一页", "[1<=x<=5000] 每页日志行数 [default: 5000]"},
		{"train list", "[x>=1] 查询页码 [default: 1]", "[1<=x<=200] 每页条数 [default: 10]"},
		{"quality feature list", "[x>=1] 查询页码 [default: 1]", "[1<=x<=100] 每页条数 [default: 10]"},
		{"webstudio list", "[x>=1] 查询页码 [default: 1]", "[1<=x<=100] 每页条数 [default: 10]"},
		{"kb file list", "[x>=1] 查询页码（与 --all 互斥） [default: 1]", "[1<=x<=50] 每页扫描的知识条目数 [default: 20]"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			code, out, stderr := run(t, paths, append(strings.Fields(tc.path), "--help")...)
			if code != 0 || stderr != "" {
				t.Fatalf("help failed: %d %s", code, stderr)
			}
			var options []string
			for _, line := range strings.Split(out, "\n") {
				line = strings.Join(strings.Fields(strings.Trim(line, "│ ")), " ")
				if strings.HasPrefix(line, "--page ") || strings.HasPrefix(line, "--page-size ") {
					options = append(options, line)
				}
			}
			want := "--page INTEGER RANGE " + tc.pageHelp + "\n--page-size INTEGER RANGE " + tc.sizeHelp
			if strings.Join(options, "\n") != want {
				t.Fatalf("unexpected pagination options: got %q, want %q", strings.Join(options, "\n"), want)
			}
		})
	}
}

func TestBusinessHelpAdvertisesDirectTenantSelection(t *testing.T) {
	t.Setenv("TERMINAL_WIDTH", "100")
	for _, args := range [][]string{{"business"}, {"business", "--help"}} {
		var stdout, stderr bytes.Buffer
		code := Run(context.Background(), Options{
			Args: args, Stdout: &stdout, Stderr: &stderr,
			Paths: func() (localstate.Paths, error) {
				t.Fatal("business help tried to read local state")
				return localstate.Paths{}, nil
			},
		})
		if code != 0 || stderr.Len() != 0 || !strings.Contains(stdout.String(), "[TENANT_ID | COMMAND [ARGS]...]") ||
			!strings.Contains(stdout.String(), "│ use ") {
			t.Fatalf("business help: exit %d, stderr %q\n%s", code, &stderr, &stdout)
		}
	}
}

func TestExactNameLookupHelp(t *testing.T) {
	t.Setenv("TERMINAL_WIDTH", "160")
	for _, tc := range []struct{ path, subject string }{
		{"train list", "训练任务"},
		{"model list", "模型"},
		{"algorithm list", "算法仓"},
		{"dataset list", "数据集"},
		{"service list", "服务"},
		{"feature-task list", "特征任务"},
		{"data-task list", "数据任务"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(context.Background(), Options{
				Args: append(strings.Fields(tc.path), "--help"), Version: "test", Stdout: &stdout, Stderr: &stderr,
				Paths: func() (localstate.Paths, error) {
					t.Fatal("help tried to read local state")
					return localstate.Paths{}, nil
				},
			})
			help := stdout.String()
			if code != 0 || stderr.Len() != 0 || strings.Contains(help, "名称,名称") {
				t.Fatalf("unexpected help: exit %d, stderr %q\n%s", code, &stderr, help)
			}
			var options []string
			for _, line := range strings.Split(help, "\n") {
				line = strings.Trim(line, "│ ")
				if strings.HasPrefix(line, "--") {
					options = append(options, line)
				}
			}
			for i, line := range options {
				if !strings.HasPrefix(line, "--name ") {
					continue
				}
				if !strings.Contains(line, tc.subject+"名称（默认模糊匹配，加 --exact 精确查询）") ||
					i+1 >= len(options) || !strings.HasPrefix(options[i+1], "--exact ") ||
					!strings.Contains(options[i+1], "按完整"+tc.subject+"名称精确查询，须与 --name 一起使用") {
					t.Fatalf("expected adjacent name and exact options with accurate descriptions:\n%s", help)
				}
				return
			}
			t.Fatalf("missing --name option:\n%s", help)
		})
	}
}

func TestFormatEnumValues(t *testing.T) {
	if got, want := formatEnumValues("可选值", []string{"table 表格", "json JSON"}), "可选值：table（表格）、json（JSON）"; got != want {
		t.Fatalf("inline 2 values: got %q, want %q", got, want)
	}
	if got, want := formatEnumValues("可选值", []string{"java", "python", "mix"}), "可选值：java、python、mix"; got != want {
		t.Fatalf("inline 3 bare values: got %q, want %q", got, want)
	}
	wantList := "可选值：\n- a：甲\n- b：乙\n- c：丙\n- d：丁"
	if got := formatEnumValues("可选值", []string{"a 甲", "b 乙", "c 丙", "d 丁"}); got != wantList {
		t.Fatalf("multiline 4 values: got %q, want %q", got, wantList)
	}
}

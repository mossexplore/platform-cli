package command

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func TestRegisteredCommandHelp(t *testing.T) {
	t.Setenv("TERMINAL_WIDTH", "160")
	root := newRoot(Options{Version: "test"})
	root.InitDefaultHelpCmd()
	var check func(*cobra.Command)
	check = func(cmd *cobra.Command) {
		t.Run(cmd.CommandPath(), func(t *testing.T) {
			args := strings.Fields(cmd.CommandPath())[1:]
			render := func(flag string) string {
				var stdout, stderr bytes.Buffer
				code := Run(context.Background(), Options{
					Args: append(args, flag), Version: "test", Stdout: &stdout, Stderr: &stderr,
					Paths: func() (localstate.Paths, error) {
						t.Fatal("help tried to read local state")
						return localstate.Paths{}, nil
					},
				})
				if code != 0 || stderr.Len() != 0 {
					t.Fatalf("help %s: exit %d, stderr %q", flag, code, &stderr)
				}
				return stdout.String()
			}
			help := render("--help")
			if shortHelp := render("-h"); shortHelp != help {
				t.Fatal("-h differs from --help")
			}
			if !strings.Contains(help, " Usage: "+cmd.CommandPath()) ||
				!strings.Contains(help, "╭─ Options ") || strings.Contains(help, "ML_AGENT=1") ||
				strings.Contains(help, "├") || strings.Contains(help, "╭─ 示例") {
				t.Fatalf("unexpected help output:\n%s", help)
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
					agentLine = strings.Contains(line, "输出适合 Agent 的紧凑 JSON")
				}
			}
			if !helpLine || !agentLine {
				t.Fatalf("missing or incorrect --help or --agent option:\n%s", help)
			}

			cmd.InitDefaultHelpFlag()
			cmd.InitDefaultVersionFlag()
			cmd.InheritedFlags()
			cmd.Flags().VisitAll(func(flag *pflag.Flag) {
				if !flag.Hidden && !strings.Contains(help, "--"+flag.Name) {
					t.Errorf("flag --%s missing from help", flag.Name)
				}
			})
			for _, child := range cmd.Commands() {
				if child.IsAvailableCommand() && !strings.Contains(help, "│ "+child.Name()+" ") {
					t.Errorf("child %q missing from Commands", child.Name())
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
			if code != 0 || stderr != "" || trimHelpPadding(out) != fixture+"\n" {
				t.Fatalf("help differs from fixture: exit %d, stderr %q\n%s", code, stderr, out)
			}
		})
	}
}

func TestPaginationHelpUsesCurrentFlags(t *testing.T) {
	t.Setenv("TERMINAL_WIDTH", "160")
	paths := kbPaths(t)
	for _, tc := range []struct{ path, sizeHelp string }{
		{"train list", "[1<=x<=200] 每页条数 [default: 10]"},
		{"quality feature list", "[1<=x<=100] 每页条数 [default: 10]"},
		{"webstudio list", "[1<=x<=100] 每页条数 [default: 10]"},
		{"kb file list", "[1<=x<=50] 每页扫描的知识条目数 [default: 20]"},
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
			if strings.Join(options, "\n") != "--page INTEGER RANGE [x>=1] 查询页码 [default: 1]\n--page-size INTEGER RANGE "+tc.sizeHelp {
				t.Fatalf("unexpected pagination options: %q", options)
			}
		})
	}
}

func trimHelpPadding(help string) string {
	lines := strings.Split(help, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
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
	for _, tc := range []struct{ path, subject, alias string }{
		{"train list", "任务", ""},
		{"model list", "模型", ""},
		{"algorithm list", "算法仓", "--algorithm-name"},
		{"dataset list", "数据集", "--dataset-name"},
		{"service list", "服务", "--service-name"},
		{"feature-task list", "特征任务", ""},
		{"data-task list", "数据任务", ""},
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
			nameFlag, nameArgs := "--name", "--name"
			if tc.alias != "" {
				nameFlag += ", " + tc.alias
				nameArgs += " 或 " + tc.alias
			}
			var options []string
			for _, line := range strings.Split(help, "\n") {
				line = strings.Trim(line, "│ ")
				if strings.HasPrefix(line, "--") {
					options = append(options, line)
				}
			}
			for i, line := range options {
				if !strings.HasPrefix(line, nameFlag+" ") {
					continue
				}
				if !strings.Contains(line, "按"+tc.subject+"名称筛选（默认模糊匹配，精确查询加 --exact）") ||
					i+1 >= len(options) || !strings.HasPrefix(options[i+1], "--exact ") ||
					!strings.Contains(options[i+1], "按完整"+tc.subject+"名称精确查询，须与 "+nameArgs+" 一起使用") {
					t.Fatalf("expected adjacent name and exact options with accurate descriptions:\n%s", help)
				}
				return
			}
			t.Fatalf("missing name option %s:\n%s", nameFlag, help)
		})
	}
}

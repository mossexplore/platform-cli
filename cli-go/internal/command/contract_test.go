package command

import (
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func TestPythonCommandContract(t *testing.T) {
	raw, err := os.ReadFile("testdata/python-cli.tsv")
	if err != nil {
		t.Fatal(err)
	}
	// Commands available only in Go or with a distinct Go contract.
	expected := map[string]bool{
		"msg deployment block list": true, "msg deployment block yaml": true, "msg deployment node list": true, "msg deployment node log-search": true,
		"msg deployment list": true, "msg deployment yaml": true, "msg deployment env": true, "msg deployment hosts": true,
		"msg list": true, "msg host list": true, "msg host log-search": true, "yaml list": true, "yaml detail": true, "yaml risk": true,
		"message status": true, "message install": true, "message login": true, "message search person": true, "message search group": true, "message pick": true, "message send user": true, "message send group": true,
		"wiki logout": true, "wiki login": true, "wiki install": true, "wiki get": true, "wiki status": true,
		"upgrade":                         true,
		"env connect":                     true,
		"model-build exp trial exec list": true, "model-build exp trial exec detail": true,
		"model-build exp trial exec detail latest": true, "model-build exp trial exec logs show": true,
		"model-publish list": true, "model-publish version list": true,
		"model-build exp trial list":    true,
		"train history logs show":       true,
		"model-build ct exec logs show": true,
		"auth ping tick":                true, "train dependency up": true, "train dependency down": true,
		"service deployment block": true, "service deployment yaml": true,
		"service deployment env": true, "service deployment hosts": true,
		"mep-cluster assign team list":       true,
		"mep-cluster assign service list":    true,
		"mep-cluster assign lm-service list": true,
		"mep-cluster node list":              true, "mep-cluster assign list": true, "mep-cluster pv list": true,
		"mep-cluster list": true, "lm-service detail": true, "lm-service group list": true,
		"lm-service pod log-search": true, "lm-service pod log-stdout": true, "lm-service pod list": true, "lm-service deployment list": true, "lm-service deployment yaml": true,
		"lm-service list": true, "lm-service metrics": true, "model trace": true, "service metrics": true, "data-task list": true, "data-task detail": true,
		"data-task dependency up": true, "data-task dependency down": true,
		"dataset related task": true, "dataset related data-task": true,
		"model-build ct list": true, "model-build ct exec list": true, "model-build ct exec detail": true, "model-build ct exec detail latest": true,
	}
	root := newRoot(Options{Version: "test"})
	for _, line := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
		path, metadata, ok := strings.Cut(strings.TrimSuffix(line, "\r"), "\t")
		if !ok {
			t.Fatalf("invalid Python command fixture row %q", line)
		}
		manager, options, _ := strings.Cut(metadata, "\t")
		if path == "offline experiment trial list" {
			continue
		}
		if path == "offline experiment list" {
			path = "model-build exp list"
		}
		if path == "offline experiment clone" {
			path = "model-build exp clone"
		}
		expected[path] = true
		pieces := strings.Fields(path)
		cmd, rest, err := root.Find(pieces)
		if err != nil || len(rest) != 0 || !cmd.Runnable() {
			t.Errorf("missing command %q", path)
			continue
		}
		if wiseRecOnly(cmd) != (manager == "wiserec") {
			t.Errorf("incorrect MLOps support for %q", path)
		}
		flags := map[string]bool{}
		cmd.LocalNonPersistentFlags().VisitAll(func(flag *pflag.Flag) {
			flags["--"+flag.Name] = true
			if flag.Shorthand != "" {
				flags["-"+flag.Shorthand] = true
			}
		})
		for _, flag := range strings.Fields(options) {
			if !flags[flag] {
				t.Errorf("%q is missing flag %q", path, flag)
			}
		}
	}
	var check func(*cobra.Command)
	check = func(cmd *cobra.Command) {
		path := strings.TrimPrefix(cmd.CommandPath(), root.Name()+" ")
		if cmd != root && len(cmd.Commands()) == 0 && cmd.Runnable() && !cmd.Hidden && !expected[path] {
			t.Errorf("extra public command %q", path)
		}
		for _, child := range cmd.Commands() {
			check(child)
		}
	}
	check(root)
}

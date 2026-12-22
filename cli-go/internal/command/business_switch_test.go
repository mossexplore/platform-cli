package command

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/spf13/cobra"
)

func switchFixture(t *testing.T) localstate.Paths {
	t.Helper()
	const origin = "https://dev.example.test"
	p := multiEnvFixture(t, origin, origin)
	expiry, _ := json.Marshal(time.Now().Add(time.Hour))
	creds := localstate.Credentials{Origin: origin, Profile: "dev", Username: "alice", Cookie: "fixture=local", CSRFToken: "test-csrf", ExpiresAt: expiry}
	catalog := []localstate.Department{
		{ID: "a", Name: "甲", Tenants: []localstate.Tenant{
			{ID: "old", Name: "原租户"},
			{ID: "rec", Name: "推荐算法", Teams: []localstate.Team{{ID: "team", Key: "key", Name: "团队", BusinessID: "biz", Status: "available"}, {ID: "disabled", Status: "disabled"}}},
			{ID: "same", Name: "同名"}, {ID: "clash", Name: "甲租户"},
		}},
		{ID: "b", Name: "乙", Tenants: []localstate.Tenant{
			{ID: "other", Name: "同名"}, {ID: "new", Name: "clash"}, {ID: "rec-2", Name: "推荐平台"},
		}},
	}
	if _, err := p.SaveLogin(creds, catalog, "old", ""); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBusinessTenantMatch(t *testing.T) {
	p := switchFixture(t)
	for _, tc := range []struct {
		query, code string
		n           int
	}{
		{"同名", "TENANT_AMBIGUOUS", 2}, {"clash", "TENANT_AMBIGUOUS", 2},
		{"算法", "TENANT_CONFIRM_REQUIRED", 1}, {"推荐", "TENANT_CONFIRM_REQUIRED", 2},
		{"REC", "TENANT_CONFIRM_REQUIRED", 2}, {"无匹配", "TENANT_NOT_FOUND", 0},
	} {
		e := expectAgentError(t, p, tc.code, "business", "use", tc.query)
		candidates := e["candidates"].([]any)
		if len(candidates) != tc.n || e["query"] != tc.query || e["environment"] != "dev" {
			t.Fatal(e)
		}
		for _, c := range candidates {
			row := c.(map[string]any)
			if len(row) != 4 || row["tenant_name"] == nil || row["tenant_id"] == nil || row["department_name"] == nil || row["department_id"] == nil {
				t.Fatal(row)
			}
		}
	}
	for _, args := range [][]string{{"use", "--tenant", "推荐算法"}, {"推荐算法"}, {"use", "推荐算法", "--team", "disabled"}, {"use", "推荐算法", "--team", " "}, {"use", "同名", "--department", ""}, {"use", "--agent"}, {"use", " "}} {
		if code, _, _ := run(t, p, append([]string{"business"}, args...)...); code == 0 {
			t.Fatal(args)
		}
	}
	if a := compactResult(t, p, "business", "show", "--agent"); a["businessId"] != "old" {
		t.Fatal(a)
	}
	a := compactResult(t, p, "business", "use", "同名", "--department", "b", "--agent")
	if a["tenant_id"] != "other" || a["department"] != "乙" || a["status"] != "switched" {
		t.Fatal(a)
	}
	a = compactResult(t, p, "business", "use", "--tenant", "clash", "--agent")
	if a["tenant_id"] != "clash" {
		t.Fatal(a)
	}
}

func TestBusinessTenantSwitch(t *testing.T) {
	for _, isolated := range []bool{false, true} {
		base := switchFixture(t)
		p := base
		path := p.Business()
		if isolated {
			p = base.WithSession(localstate.SessionScope{Mode: localstate.SessionModeDSH, ID: "switch"})
			if _, err := p.UseEnvironment("dev"); err != nil {
				t.Fatal(err)
			}
			path = p.SessionFile()
		}
		a := compactResult(t, p, "business", "use", " 推荐算法 ", "--team", "key", "--agent")
		if a["team_id"] != "team" || a["businessId"] != "biz" || a["team"] != "团队" {
			t.Fatal(a)
		}
		a = compactResult(t, p, "business", "use", "推荐算法", "--agent")
		if a["status"] != "switched" || a["tenant"] != "推荐算法" || a["businessId"] != "rec" || a["team_id"] != "" {
			t.Fatal(a)
		}
		stamp := time.Unix(1600000000, 0)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		a = compactResult(t, p, "business", "use", "rec", "--agent")
		info, err := os.Stat(path)
		if err != nil || a["status"] != "already_selected" || !info.ModTime().Equal(stamp) {
			t.Fatal(a, info, err)
		}
		if isolated && compactResult(t, base, "business", "show", "--agent")["businessId"] != "old" {
			t.Fatal("global selection changed")
		}
	}
}

func TestTenantPrompt(t *testing.T) {
	match := &localstate.TenantMatchError{Code: "TENANT_CONFIRM_REQUIRED", Candidates: []localstate.TenantCandidate{{TenantID: "id", TenantName: "候选"}}}
	for _, input := range []string{"q\n", "", "9\n1\n"} {
		cmd := &cobra.Command{}
		var out bytes.Buffer
		cmd.SetErr(&out)
		cmd.SetIn(strings.NewReader(input))
		target, err := chooseTenant(cmd, match, true)
		if err != nil || !strings.Contains(out.String(), "候选") || (target != nil) != (input == "9\n1\n") {
			t.Fatal(input, target, err, out.String())
		}
	}
}

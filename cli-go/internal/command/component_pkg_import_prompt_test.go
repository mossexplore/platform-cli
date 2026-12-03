package command

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func TestInteractiveComponentPackageImport(t *testing.T) {
	for _, tc := range []struct {
		name, input, wantMessage      string
		dryRun, selectPackage, submit bool
	}{
		{"submit", "123\nTaken\n1.0\nFresh\n\n1\nmaybe\n\n\n2\n\n99\nn\n1\nmaybe\ny\n", "组件包：Fresh", false, true, true},
		{"preview", "Taken\n1.0\nFresh\n\n1\n\n\n2\n\nn\n1\n", "组件包：Fresh", true, true, false},
		{"decline", "Taken\n1.0\nFresh\n\n1\n\n\n2\n\nn\n1\nn\n", "已取消导入", false, true, false},
		{"cancel duplicate", "Taken\n1.0\n:q\n", "已取消导入", false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := make(chan string, 20)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					assertAccess(t, w, r, "ml component-pkg import")
					return
				}
				assertBusinessHeader(t, r)
				switch r.URL.Path {
				case componentPackagePrefix + "queryCheckRepeat":
					body := readRequest(t, r)
					calls <- "check " + fmt.Sprint(body["name"])
					if body["version"] != "1.0" {
						t.Errorf("查重请求：%v", body)
					}
					fmt.Fprintf(w, "{\"result\":{\"code\":0,\"data\":{\"isRepeat\":%q}}}", fmt.Sprint(body["name"] == "Taken"))
				case cloudEyePrefix + "queryCloudEyePackages":
					body := readRequest(t, r)
					calls <- fmt.Sprintf("page %v", body["pageIndex"])
					if body["envType"] != "aiexplore" || body["pageSize"] != float64(10) || body["versionNum"] != "" ||
						body["serviceId"] != "com.abc.cloud" || body["moduleName"] != "demo.module" || body["scopeName"] != "rcm" {
						t.Errorf("选包查询：%v", body)
					}
					items := make([]map[string]string, 0, 10)
					if body["pageIndex"] == float64(1) {
						for n := 1; n <= 10; n++ {
							items = append(items, map[string]string{
								"fileName": fmt.Sprintf("page-one-%d.zip", n), "moduleName": "demo.module", "orgName": "rcm",
								"sha256": fixtureCloudSHA, "versionNum": "4",
							})
						}
					} else {
						items = append(items, map[string]string{
							"fileName": "selected.zip", "moduleName": "demo.module", "orgName": "rcm",
							"sha256": fixtureCloudSHA, "versionNum": "5",
						})
					}
					if err := json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"code": 0, "wiseEyeSoftwarePackageInfoList": items}}); err != nil {
						t.Error(err)
					}
				case componentPackagePrefix + "uploadFromCloudEye":
					calls <- "upload"
					body := readRequest(t, r)["data"].(map[string]any)
					if body["name"] != "Fresh" || body["version"] != "1.0" || body["runType"] != "java" || body["inUse"] != float64(0) ||
						body["wiseEyeVersionNum"] != "5" || body["sha256"] != fixtureCloudSHA || body["wiseEyeEnvType"] != "aiexplore" {
						t.Errorf("导入请求：%v", body)
					}
					fmt.Fprint(w, "{\"result\":{\"code\":0,\"comptPkgId\":\"new-id\"}}")
				default:
					calls <- r.URL.Path
					serveCloudEyeFixture(t, w, r, "aiexplore")
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			cfg, err := localstate.LoadConfig(paths)
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			var stdout, stderr bytes.Buffer
			api, err := (platform.Session{Config: cfg, Paths: paths, CLIVersion: "1.2.3", Stderr: &stderr}).
				Authorize(ctx, "component-pkg import", "ml component-pkg import")
			if err != nil {
				t.Fatal(err)
			}
			defer api.Close()
			cmd, _, err := newRoot(Options{}).Find([]string{"component-pkg", "import"})
			if err != nil {
				t.Fatal(err)
			}
			cmd.SetContext(ctx)
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)
			input := bufio.NewReader(strings.NewReader(tc.input))
			settings := componentImport{dryRun: tc.dryRun}
			if err := settings.run(cmd, api, "table", input, true); err != nil {
				t.Fatal(err, stderr.String())
			}
			messages := stderr.String()
			if !strings.Contains(messages, "[错误] 存在同名同版本组件包！请重新输入") || !strings.Contains(messages, tc.wantMessage) ||
				!strings.Contains(messages, "组件包名称（回车保留 Taken）") {
				t.Fatal(messages)
			}
			want := []string{"check Taken"}
			if tc.selectPackage {
				want = append(want, "check Fresh", "/ai/user/queryTenantDetail", cloudEyePrefix+"queryModuleNameList",
					cloudEyePrefix+"queryScopeList", "page 1", "page 2")
				if !strings.Contains(messages, "云眼软件包：selected.zip") || !strings.Contains(messages, "是否启用：否（默认）") {
					t.Fatal(messages)
				}
			}
			if tc.submit {
				want = append(want, "upload")
				if !strings.Contains(stdout.String(), "new-id") {
					t.Fatal(stdout.String())
				}
				if !strings.Contains(messages, "[错误] "+componentNameHint) ||
					strings.Count(messages, "[错误] 请输入 y 或 n") != 2 ||
					!strings.Contains(messages, "[错误] 请选择有效的序号或翻页选项") {
					t.Fatal(messages)
				}
			}
			var got []string
			for len(calls) > 0 {
				got = append(got, <-calls)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("请求顺序 %v，预期 %v", got, want)
			}
		})
	}
}

func TestCloudEyeListDefaultsSourceWithPresetFilters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cli-permission/api/v1/access/check":
			assertAccess(t, w, r, "ml component-pkg clodeye-pkg list")
		case cloudEyePrefix + "queryScopeList":
			assertBusinessHeader(t, r)
			fmt.Fprint(w, `{"result":{"code":0,"orgNameInfos":[{"orgName":"rcm"},{"orgName":"mep"}]}}`)
		default:
			assertBusinessHeader(t, r)
			serveCloudEyeFixture(t, w, r, "")
		}
	}))
	defer server.Close()
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)
	cfg, err := localstate.LoadConfig(paths)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	api, err := (platform.Session{Config: cfg, Paths: paths, CLIVersion: "1.2.3"}).
		Authorize(ctx, "component-pkg clodeye-pkg list", "ml component-pkg clodeye-pkg list")
	if err != nil {
		t.Fatal(err)
	}
	defer api.Close()
	cmd := newCloudEyePackageList(Options{}, nil)
	cmd.SetContext(ctx)
	var prompt bytes.Buffer
	cmd.SetErr(&prompt)
	for flag, value := range map[string]string{"wise-eye-service-id": "com.abc.cloud", "module-name": "demo.module"} {
		if err := cmd.Flags().Set(flag, value); err != nil {
			t.Fatal(err)
		}
	}
	query := cloudEyeQuery{service: "com.abc.cloud", module: "demo.module"}
	input := bufio.NewReader(strings.NewReader("2\n3\n"))
	selectSource := cmd.Flags().NFlag() == 0
	missing, err := resolveCloudEyeQuery(cmd, api, &query, input, "wise-eye-service-id", selectSource)
	if err != nil || len(missing) != 0 || query.domain != "mep" || query.source != "" {
		t.Fatalf("查询条件：%+v，候选：%v，错误：%v", query, missing, err)
	}
	if next, err := input.ReadString('\n'); err != nil || next != "3\n" || strings.Contains(prompt.String(), "请选择来源") {
		t.Fatalf("来源选择不应读取输入：%q，%v，提示：%s", next, err, prompt.String())
	}
}

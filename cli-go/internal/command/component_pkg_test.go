package command

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

const fixtureCloudSHA = "8eabd966f1304775a50c8eb711646289c0345e8c754ba94dc5b4850764ab18bb"

func TestComponentPackageQueries(t *testing.T) {
	t.Setenv("COLUMNS", "160")
	var requests []map[string]any
	var mu sync.Mutex
	var cloudRequests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/access/check") {
			fmt.Fprint(w, "{\"allowed\":true,\"username\":\"preview-user\",\"environment\":\"preview\"}")
			return
		}
		assertBusinessHeader(t, r)
		switch r.URL.Path {
		case componentPackagePrefix + "queryList":
			body := readRequest(t, r)
			mu.Lock()
			requests = append(requests, body)
			mu.Unlock()
			fmt.Fprintf(w, "{\"result\":{\"code\":0,\"count\":150,\"componentPkgs\":[{\"comptPkgId\":\"component-123\",\"name\":\"Demo\",\"businessId\":\"tenant-b\",\"status\":2,\"runType\":%q,\"createTime\":1796300327000,\"updateTime\":1796300327000,\"pkgSizeStr\":\"8.80M\",\"shared\":true},{\"comptPkgId\":\"component-456\",\"name\":\"Imported\",\"status\":3}]}}", body["runType"])
		case cloudEyePrefix + "queryCloudEyePackages":
			mu.Lock()
			cloudRequests++
			index := cloudRequests
			mu.Unlock()
			expected := ""
			if index == 1 {
				expected = "aiexplore"
			}
			serveCloudEyeFixture(t, w, r, expected)
		default:
			serveCloudEyeFixture(t, w, r, "")
		}
	}))
	defer server.Close()
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)
	setTestAdminRole(t, paths, false, true)
	cloud := []string{"component-pkg", "clodeye-pkg", "list"}
	discovery := compactResult(t, paths, append(slices.Clone(cloud), "--agent")...)
	if len(discovery["serviceIds"].([]any)) != 1 {
		t.Fatal(discovery)
	}
	scope := append(slices.Clone(cloud), "--wise-eye-service-id", "com.abc.cloud")
	discovery = compactResult(t, paths, append(slices.Clone(scope), "--agent")...)
	if len(discovery["moduleNames"].([]any)) != 1 || len(discovery["domains"].([]any)) != 1 {
		t.Fatal(discovery)
	}
	filters := append(slices.Clone(scope), "--module-name", "demo.module", "--domain", "rcm", "--agent")
	packages := compactResult(t, paths, append(slices.Clone(filters), "--source", "aiexplore")...)
	pkg := packages["items"].([]any)[0].(map[string]any)
	if packages["total"] != float64(31) || packages["returnedCount"] != float64(1) || pkg["sha256"] != fixtureCloudSHA || pkg["createTime"] != "2026-12-02 18:05:38" ||
		packages["query"].(map[string]any)["source"] != "aiexplore" {
		t.Fatal(packages)
	}
	for _, args := range [][]string{filters, append(slices.Clone(filters), "--source", "")} {
		packages = compactResult(t, paths, args...)
		if packages["query"].(map[string]any)["source"] != "" {
			t.Fatal(packages)
		}
	}

	list := compactResult(t, paths, "component-pkg", "list", "--agent")
	items := list["items"].([]any)
	record, imported := items[0].(map[string]any), items[1].(map[string]any)
	statusFields := list["fields"].(map[string]any)["status"].(string)
	if record["comptPkgId"] != "component-123" || record["status"] != float64(2) || imported["status"] != float64(3) ||
		list["total"] != float64(150) || !strings.Contains(statusFields, "2=未启用") || !strings.Contains(statusFields, "3=已导入") {
		t.Fatal(list)
	}
	code, out, stderr := run(t, paths, "component-pkg", "list", "-A", "--type", "mix", "--version", "1", "--name", "Demo", "--page-size", "200", "-o", "json")
	if code != 0 || !strings.Contains(out, "\"shared\": true") {
		t.Fatal(code, out, stderr)
	}
	code, out, stderr = run(t, paths, "component-pkg", "list", "--type", "python")
	if code != 0 || !strings.Contains(out, "已导入") || componentStatuses.Color("3") != "green" ||
		!strings.Contains(out, " python ") || strings.Contains(out, "Python") {
		t.Fatal(code, out, stderr)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 3 {
		t.Fatal(requests)
	}
	if cloudRequests != 3 {
		t.Fatalf("云眼软件包请求次数：%d", cloudRequests)
	}
	first, second, third := requests[0], requests[1], requests[2]
	if first["runType"] != "java" || first["businessId"] != "business-real" || first["name"] != nil ||
		first["version"] != nil || first["pageSize"] != float64(10) || second["businessId"] != nil ||
		second["pageSize"] != float64(200) || second["runType"] != "mix" || second["name"] != "Demo" || second["version"] != "1" || third["runType"] != "python" {
		t.Fatal(requests)
	}
}

func TestComponentPackageImport(t *testing.T) {
	for _, tc := range []struct {
		name, repeat, kind, enabled, source string
		inUse, wantCode                     int
		output, wantError                   string
	}{
		{name: "java defaults disabled", repeat: "\"false\"", kind: "java", output: "--dry-run"},
		{name: "java enabled", repeat: "\"false\"", kind: "java", enabled: "--enabled=true", source: "aiexploreForPipeline", inUse: 1, output: "--yes"},
		{name: "python fixed value", repeat: "\"false\"", kind: "python", inUse: 2, output: "--yes"},
		{name: "mix fixed value", repeat: "\"false\"", kind: "mix", output: "--yes"},
		{name: "duplicate", repeat: "\"true\"", kind: "java", wantCode: 1, output: "--yes", wantError: "[错误] 存在同名同版本组件包！"},
		{name: "unexpected response type", repeat: "true", kind: "java", wantCode: 1, output: "--yes", wantError: "isRepeat"},
		{name: "noninteractive confirmation", kind: "mix", wantCode: 2, wantError: "--yes"},
		{name: "non-java option", kind: "python", enabled: "--enabled=false", wantCode: 2, output: "--yes", wantError: "仅适用于 Java"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var routes []string
			var mu sync.Mutex
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					assertAccess(t, w, r, "ml component-pkg import")
					return
				}
				mu.Lock()
				routes = append(routes, r.URL.Path)
				mu.Unlock()
				assertBusinessHeader(t, r)
				switch r.URL.Path {
				case componentPackagePrefix + "queryCheckRepeat":
					body := readRequest(t, r)
					if len(body) != 2 || body["name"] != "Demo" || body["version"] != "1.0.0" {
						t.Errorf("查重请求：%v", body)
					}
					fmt.Fprintf(w, "{\"result\":{\"code\":0,\"data\":{\"isRepeat\":%s}}}", tc.repeat)
				case componentPackagePrefix + "uploadFromCloudEye":
					body := readRequest(t, r)
					data := body["data"].(map[string]any)
					if body["version"] != "1.0.0" || data["inUse"] != float64(tc.inUse) || data["runType"] != tc.kind ||
						data["wiseEyeEnvType"] != tc.source || data["wiseEyeServiceId"] != "com.abc.cloud" ||
						data["wiseEyeModuleName"] != "demo.module" || data["wiseEyeScopeName"] != "rcm" ||
						data["wiseEyeVersionNum"] != "5" || data["sha256"] != fixtureCloudSHA || data["businessId"] != "business-real" ||
						data["description"] != nil || data["url"] != nil || data["teamId"] != "" {
						t.Errorf("导入请求：%v", body)
					}
					fmt.Fprint(w, "{\"result\":{\"code\":0,\"comptPkgId\":\"new-id\"}}")
				default:
					serveCloudEyeFixture(t, w, r, tc.source)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			args := []string{"component-pkg", "import", "--name", "Demo", "--version", "1.0.0", "--type", tc.kind,
				"--service-id", "com.abc.cloud", "--module-name", "demo.module", "--domain", "rcm",
				"--file-version", "5", "--sha256", fixtureCloudSHA, "--agent"}
			if tc.source != "" {
				args = append(args, "--source", tc.source)
			}
			for _, flag := range []string{tc.output, tc.enabled} {
				if flag != "" {
					args = append(args, flag)
				}
			}
			code, out, stderr := run(t, paths, args...)
			if code != tc.wantCode || !strings.Contains(stderr, tc.wantError) {
				t.Fatal(code, out, stderr)
			}
			mu.Lock()
			defer mu.Unlock()
			wantRoutes := []string{}
			if tc.repeat != "" {
				wantRoutes = append(wantRoutes, componentPackagePrefix+"queryCheckRepeat")
			}
			if tc.wantCode == 0 {
				wantRoutes = append(wantRoutes, "/ai/user/queryTenantDetail", cloudEyePrefix+"queryModuleNameList",
					cloudEyePrefix+"queryScopeList", cloudEyePrefix+"queryCloudEyePackages")
				result := map[string]any{}
				if err := json.Unmarshal([]byte(out), &result); err != nil {
					t.Fatal(out, err)
				}
				if tc.output == "--yes" {
					wantRoutes = append(wantRoutes, componentPackagePrefix+"uploadFromCloudEye")
					if result["comptPkgId"] != "new-id" {
						t.Fatal(result)
					}
				} else if result["dryRun"] != true || result["request"].(map[string]any)["data"].(map[string]any)["inUse"] != float64(0) {
					t.Fatal(result)
				}
			}
			if !slices.Equal(routes, wantRoutes) {
				t.Fatalf("实际请求 %v，预期 %v", routes, wantRoutes)
			}
		})
	}
}

func TestCloudEyeSourcePicker(t *testing.T) {
	for input, want := range map[string]string{"\n": "", "1\n": "", "2\n": "aiexplore", "3\n": "aiexploreForPipeline"} {
		cmd := newCloudEyePackageList(Options{}, nil)
		var prompt bytes.Buffer
		cmd.SetErr(&prompt)
		source := "aiexplore"
		field := cloudEyeField{"source", "来源", "", &source, cloudEyeSources.inputs()}
		if action, err := field.resolve(cmd, bufio.NewReader(strings.NewReader(input)), true); err != nil || action != "" || source != want {
			t.Fatalf("输入 %q 得到 %q，预期 %q: %s %v", input, source, want, action, err)
		}
		if !strings.Contains(prompt.String(), "探索-云龙流水线") {
			t.Fatal(prompt.String())
		}
	}
}

func TestCloudEyeSourceValuesMatchAPI(t *testing.T) {
	for _, value := range []string{"", "aiexplore", "aiexploreForPipeline"} {
		got, err := componentFilter(cloudEyeSources, "source", value)
		if err != nil || got != value {
			t.Fatalf("来源 %q 映射为 %q：%v", value, got, err)
		}
	}
	for _, alias := range []string{"production", "portal", "pipeline"} {
		if _, err := componentFilter(cloudEyeSources, "source", alias); err == nil {
			t.Errorf("错误接受了旧来源值 %q", alias)
		}
	}
}

func TestComponentPackageReportsCommandErrors(t *testing.T) {
	for _, args := range [][]string{
		{"component-pkg", "--no-such-flag"},
		{"component-pkg", "clodeye-pkg", "--no-such-flag"},
		{"component-pkg", "list", "--no-such-flag"},
		{"component-pkg", "clodeye-pkg", "list", "--no-such-flag"},
		{"component-pkg", "import", "--no-such-flag"},
		{"--agent", "component-pkg", "list", "-o", "json"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var out, stderr strings.Builder
			code := Run(t.Context(), Options{Args: args, Version: "1.2.3", Stdout: &out, Stderr: &stderr})
			if code != 2 || out.Len() != 0 || !strings.HasPrefix(stderr.String(), "[错误] ") {
				t.Fatal(code, out.String(), stderr.String())
			}
		})
	}
}

func TestComponentPackageHelpIncludesExamples(t *testing.T) {
	for _, path := range []string{"component-pkg list", "component-pkg clodeye-pkg list", "component-pkg import"} {
		cmd, _, err := newRoot(Options{}).Find(strings.Fields(path))
		if err != nil {
			t.Fatal(err)
		}
		out := bytes.Buffer{}
		cmd.SetOut(&out)
		showHelp(cmd, nil)
		if !strings.Contains(out.String(), "\n Examples:\n") || !strings.Contains(out.String(), "\n   ml "+path) {
			t.Fatal(path, out.String())
		}
	}
}

func serveCloudEyeFixture(t *testing.T, w http.ResponseWriter, r *http.Request, source string) {
	t.Helper()
	switch r.URL.Path {
	case "/ai/user/queryTenantDetail":
		if r.Method != http.MethodGet || r.URL.Query().Get("businessId") != "business-real" {
			t.Errorf("租户请求：%s %s", r.Method, r.URL)
		}
		fmt.Fprint(w, "{\"result\":{\"code\":0,\"data\":{\"tenantServiceEntityList\":[{\"serviceGroup\":\"com.abc.cloud\"},{\"serviceGroup\":\"com.abc.cloud\"}]}}}")
	case cloudEyePrefix + "queryModuleNameList", cloudEyePrefix + "queryScopeList":
		if body := readRequest(t, r); body["serviceId"] != "com.abc.cloud" || r.Method != http.MethodPost {
			t.Errorf("候选请求：%s %v", r.Method, body)
		}
		if strings.HasSuffix(r.URL.Path, "queryModuleNameList") {
			fmt.Fprint(w, "{\"result\":{\"code\":0,\"moduleNameInfos\":[{\"moduleName\":\"demo.module\"},{\"moduleName\":\"demo.module\"}]}}")
		} else {
			fmt.Fprint(w, "{\"result\":{\"code\":0,\"orgNameInfos\":[{\"orgName\":\"rcm\"},{\"orgName\":\"rcm\"}]}}")
		}
	case cloudEyePrefix + "queryCloudEyePackages":
		body := readRequest(t, r)
		if body["envType"] != source || body["moduleName"] != "demo.module" || body["scopeName"] != "rcm" ||
			body["businessId"] != "business-real" || body["serviceId"] != "com.abc.cloud" || body["pageIndex"] != float64(1) {
			t.Errorf("云眼软件包查询：%v", body)
		}
		fmt.Fprintf(w, "{\"result\":{\"code\":0,\"count\":31,\"total\":1,\"wiseEyeSoftwarePackageInfoList\":[{\"moduleName\":\"demo.module\",\"orgName\":\"rcm\",\"versionNum\":\"5\",\"fileName\":\"demo.zip\",\"sha256\":\"%s\",\"createTime\":1796205938583}]}}", fixtureCloudSHA)
	default:
		t.Errorf("意外的请求：%s", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}
}

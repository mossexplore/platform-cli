package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestLatestContinuousJob(t *testing.T) {
	const experimentID = "129defc9-4d32-42f6-9cf4-79fe96ceb767"
	const jobID = "1796745671b2976fee-78dc-402f-aa48-0ac155b97b32"
	for _, tc := range []struct {
		name, records string
		agent         bool
		wantDetail    int32
	}{
		{"agent graph", `[{"experimentJobId":"` + jobID + `","experimentName":"demo"}]`, true, 1},
		{"agent no job", "[]", true, 0},
		{"plain no job", "[]", false, 0},
		{"invalid job", `[{"experimentJobId":""}]`, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ML_AGENT", "")
			var traceCalls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				switch r.URL.Path {
				case "/cli-permission/api/v1/access/check":
					assertAccess(t, w, r, "ml model-build continuous job latest")
				case "/ai/backend/pipeline/job/list":
					body := readRequest(t, r)
					meta, _ := body["meta"].(map[string]any)
					uuid, _ := meta["uuid"].(string)
					want := map[string]any{
						"businessId": "business-real", "experimentId": experimentID, "pageIndex": float64(1), "pageSize": float64(1),
						"sortField": "startPeriod", "sortOrder": "desc",
						"statusList": []any{"RUNNING", "COMPLETED", "FAILED", "CANCELED"},
					}
					if r.Method != http.MethodPost || r.URL.RawQuery != "" || body["version"] != "1.0" || len(uuid) != 36 ||
						!reflect.DeepEqual(body["data"], want) {
						t.Errorf("unexpected latest-job request: %s %s %v", r.Method, r.URL, body)
					}
					fmt.Fprintf(w, `{"result":{"code":0,"data":%s}}`, tc.records)
				case continuousTrainingListPath + "/job/" + jobID:
					traceCalls.Add(1)
					if r.Method != http.MethodGet || r.URL.RawQuery != "businessId=business-real" {
						t.Errorf("unexpected workflow request: %s %s", r.Method, r.URL)
					}
					fmt.Fprint(w, `{"result":{"code":0,"data":{"nodes":[{"id":"node","unknown":"kept","period":"20261210","taskStatus":"COMPLETED"}],"edges":[{"source":"node","target":"warm","sourcePort":"bottom2","targetPort":"warm-left","edgeType":"warm","dependCycleType":"T_MINUS_N"},{"source":"node","target":"output","sourcePort":"bottom1","targetPort":"model-left","edgeType":"model","dependCycleType":"FULL_CYCLE"}],"stages":[{"id":"stage-model-training","childIds":["node"]}]}}}`)
				default:
					t.Errorf("unexpected endpoint: %s", r.URL)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			args := []string{"model-build", "continuous", "job", "latest", experimentID}
			if tc.agent {
				args = append(args, "--agent")
			}
			code, out, stderr := run(t, paths, args...)
			if traceCalls.Load() != tc.wantDetail {
				t.Fatalf("unexpected workflow calls: %d (%s)", traceCalls.Load(), stderr)
			}
			if tc.name == "invalid job" {
				if code == 0 || !strings.Contains(stderr, "experimentJobId") {
					t.Fatalf("bad execution ID was accepted: %d %q %q", code, out, stderr)
				}
				return
			}
			if code != 0 || stderr != "" {
				t.Fatalf("command failed: %d %q %q", code, out, stderr)
			}
			if !tc.agent {
				if strings.TrimSpace(out) != "暂无执行记录" {
					t.Fatal(out)
				}
				return
			}
			var view latestContinuousJob
			if err := json.Unmarshal([]byte(out), &view); err != nil || view.ExperimentID != experimentID ||
				view.Nodes == nil || view.Edges == nil || view.Stages == nil || !strings.Contains(view.Fields["dependCycleType"], "T_MINUS_N=T-N") ||
				!strings.Contains(view.Fields["edgeType"], "primary=主") || !strings.Contains(view.Fields["edgeType"], "standby=备") ||
				!strings.Contains(view.Fields["taskStatus"], "COMPLETED=执行完成") {
				t.Fatal(out, err)
			}
			if tc.wantDetail == 1 && (view.ExperimentJobID != jobID || view.ExperimentName != "demo" ||
				len(view.Nodes) != 1 || view.Nodes[0].Text("unknown") != "kept" || view.Nodes[0].Text("taskStatus") != "COMPLETED" ||
				view.Nodes[0].Text("period") != "20261210" || len(view.Edges) != 2 ||
				view.Edges[0].Text("targetPort") != "warm-left" || view.Edges[1].Text("targetPort") != "model-left" ||
				view.Edges[1].Text("edgeType") != "model" || len(view.Stages) != 1) {
				t.Fatal(out)
			}
		})
	}
}

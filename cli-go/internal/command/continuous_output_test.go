package command

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func TestContinuousModelOutputs(t *testing.T) {
	var rows []platform.Record
	raw := `[
		{
			"modelName":"model-a","modelVersion":"v1","outputNodeId":"node-a",
			"publishStatus":{"deployInfo":[{"targetModelName":"mep-a","result":"success"},{"targetModelName":"mep-b","result":"failed","outputNodeId":"node-b"}]},
			"serviceStatus":[null,{"code":0,"data":[{"serviceName":"service-b","msgType":"FinishUpdateModel","updateStatus":4},{"serviceName":"later","msgType":"UpdateModel","updateStatus":0}]}]
		},
		{"modelName":"model-b","modelVersion":"v2","publishStatus":{"deployInfo":[{"targetModelName":"mep-c","result":"NoReleased"}]}},
		{"modelName":"model-c","modelVersion":"v3","publishStatus":{"deployInfo":[]}}
	]`
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatal(err)
	}
	cards := continuousModelOutputs(rows)
	if len(cards) != 4 {
		t.Fatal(cards)
	}
	first, second, third, fourth := cards[0], cards[1], cards[2], cards[3]
	if first.ModelName != "model-a" || first.ModelVersion != "v1" || first.TargetModelName != "mep-a" ||
		first.OutputNodeID != "node-a" || first.PublishStatus.Label != "成功" || first.PublishStatus.Color != "green" || first.ServiceName != "" {
		t.Fatal(first)
	}
	if second.OutputNodeID != "node-b" || second.PublishStatus.Label != "失败" || second.ServiceName != "service-b" ||
		second.ServiceStatus.Label != "全部失败" || second.ServiceStatus.Color != "red" {
		t.Fatal(second)
	}
	if third.PublishStatus.Label != "未发布" || fourth.ModelName != "model-c" || fourth.ModelVersion != "v3" ||
		fourth.TargetModelName != "" || fourth.PublishStatus.Label != "" {
		t.Fatal(third, fourth)
	}
}

func TestContinuousServiceStatus(t *testing.T) {
	for _, tc := range []struct{ msg, code, label, color string }{
		{"UpdateModel", "0", "开始更新", "blue"},
		{"UpdateModel", "2", "更新异常", "red"},
		{"FinishUpdateModel", "0", "更新成功", "green"},
		{"FinishUpdateModel", "3", "部分失败", "yellow"},
		{"FinishUpdateModel", "4", "全部失败", "red"},
		{"FinishUpdateModel", "5", "忽略", "gray"},
		{"FinishUpdateModel", "7", "FinishUpdateModel (7)", ""},
		{"DeployModel", "0", "部署成功", "green"},
		{"DeployModel", "1", "部署失败", "red"},
		{"DeployModel", "null", "", ""},
		{"Future", "1", "Future (1)", ""},
	} {
		var event platform.Record
		if err := json.Unmarshal([]byte(fmt.Sprintf(`{"msgType":%q,"updateStatus":%s}`, tc.msg, tc.code)), &event); err != nil {
			t.Fatal(err)
		}
		if got := continuousServiceStatus(event); got.Label != tc.label || got.Color != tc.color {
			t.Errorf("%s %s: got %+v", tc.msg, tc.code, got)
		}
	}
}

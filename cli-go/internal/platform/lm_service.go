package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

func (a *API) LMDeployments(ctx context.Context, id string, page, size int) (Page, error) {
	data, err := a.JSON(ctx, http.MethodPost, "/ai/backend/mep/services/lmsmgr/queryLMSClusterList", nil, map[string]any{
		"lmsId": id, "businessId": a.BusinessID(), "pageIndex": page, "pageSize": size,
	})
	if err != nil {
		return Page{}, err
	}
	r, err := Result(data, "查询大模型服务部署视图", false)
	if err != nil {
		return Page{}, err
	}
	return trainPage(r, "lmsClusterList", page, size, false)
}

func (a *API) LMGroups(ctx context.Context, id string, page, size int) (Page, error) {
	data, err := a.JSON(ctx, http.MethodPost, "/ai/backend/mep/services/lmsmgr/queryLMSGroupList", nil, map[string]any{
		"lmsId": id, "businessId": a.BusinessID(), "pageIndex": page, "pageSize": size,
	})
	if err != nil {
		return Page{}, err
	}
	r, err := Result(data, "查询大模型服务 Group 视图", false)
	if err != nil {
		var envelope struct {
			Result Record `json:"result"`
		}
		if json.Unmarshal(data, &envelope) == nil {
			des := envelope.Result.Text("des")
			if strings.Contains(des, "融合部署") && strings.Contains(des, "不支持") {
				return Page{}, errors.New("融合部署不支持 Group 视图，请查询 Pod 视图或部署视图")
			}
		}
		return Page{}, err
	}
	return trainPage(r, "lmsGroupList", page, size, false)
}

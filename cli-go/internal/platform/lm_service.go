package platform

import (
	"context"
	"net/http"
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

package command

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func queryFramework(ctx context.Context, api *platform.API, id string) (string, json.RawMessage, error) {
	const missing = "框架信息不可用"
	data, err := api.JSON(ctx, http.MethodPost, "/ai/backend/mep/scm/frameworkPkg/queryFrameworkPkgDetail", nil, map[string]string{"frameworkPkgId": id})
	if err != nil {
		return missing, nil, err
	}
	r, err := platform.Result(data, "查询推理框架", false)
	if err != nil {
		return missing, nil, err
	}
	pkg := r.Object("data")
	name, version := strings.TrimSpace(pkg.Text("name")), strings.TrimSpace(pkg.Text("version"))
	if name == "" || version == "" {
		return missing, nil, errors.New("框架响应缺少名称或版本")
	}
	return name + "@" + version, data, nil
}

func loadDeploymentFrameworks(ctx context.Context, api *platform.API, rows []platform.Record) (int, error) {
	type lookup struct {
		name string
		err  error
	}
	byID := map[string]*lookup{}
	for _, row := range rows {
		if id := strings.TrimSpace(row.Text("inferFrameworkId")); id != "" {
			byID[id] = &lookup{}
		}
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for id, result := range byID {
		slots <- struct{}{}
		if ctx.Err() != nil {
			break
		}
		wg.Go(func() {
			defer func() { <-slots }()
			result.name, _, result.err = queryFramework(ctx, api, id)
			var denial *platform.VersionDenial
			if errors.Is(result.err, platform.ErrPermissionDenied) || errors.Is(result.err, platform.ErrSessionExpired) || errors.Is(result.err, platform.ErrNoAccess) || errors.As(result.err, &denial) {
				cancel(result.err)
			}
		})
	}
	wg.Wait()
	if err := context.Cause(ctx); err != nil {
		return 0, err
	}
	failed := 0
	for _, r := range byID {
		if r.err != nil {
			failed++
		}
	}
	for _, row := range rows {
		if r := byID[strings.TrimSpace(row.Text("inferFrameworkId"))]; r != nil {
			_ = row.Put("framework", r.name)
		}
	}
	return failed, nil
}

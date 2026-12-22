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

func queryYAMLTemplate(ctx context.Context, api *platform.API, id string) (string, error) {
	const missing = "模板信息不可用"
	raw, err := api.JSON(ctx, http.MethodPost, "/ai/backend/mep/deployyaml/queryDeployYamlDetail", nil, map[string]string{"yamlId": id})
	if err != nil {
		return missing, err
	}
	result, err := platform.Result(raw, "查询 YAML 模板", false)
	if err != nil {
		return missing, err
	}
	tpl := result.Object("template")
	name, version := strings.TrimSpace(tpl.Text("name")), strings.TrimSpace(tpl.Text("version"))
	if name == "" || version == "" {
		return missing, errors.New("模板响应缺少名称或版本")
	}
	return name + "@" + version, nil
}

func loadDeploymentFrameworks(ctx context.Context, api *platform.API, rows []platform.Record) (int, error) {
	failed, _, err := loadDeploymentDetails(ctx, api, rows, "inferFrameworkId", false)
	return failed, err
}

// Both detail types share one concurrency limit and a per-invocation cache.
func loadDeploymentDetails(ctx context.Context, api *platform.API, rows []platform.Record, frameworkKey string, templates bool) (int, int, error) {
	type key struct{ field, id string }
	type lookup struct {
		name string
		err  error
	}
	fields := map[string]string{frameworkKey: "framework"}
	if templates {
		fields["yamlId"] = "yamlTemplate"
	}
	jobs := map[key]*lookup{}
	for _, row := range rows {
		for field, dest := range fields {
			delete(row, dest)
			if id := strings.TrimSpace(row.Text(field)); id != "" {
				jobs[key{field, id}] = &lookup{}
			}
		}
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for k, r := range jobs {
		slots <- struct{}{}
		if ctx.Err() != nil {
			break
		}
		wg.Go(func() {
			defer func() { <-slots }()
			if k.field == "yamlId" {
				r.name, r.err = queryYAMLTemplate(ctx, api, k.id)
			} else {
				r.name, _, r.err = queryFramework(ctx, api, k.id)
			}
			var denial *platform.VersionDenial
			if errors.Is(r.err, platform.ErrPermissionDenied) || errors.Is(r.err, platform.ErrSessionExpired) || errors.Is(r.err, platform.ErrNoAccess) || errors.As(r.err, &denial) {
				cancel(r.err)
			}
		})
	}
	wg.Wait()
	if err := context.Cause(ctx); err != nil {
		return 0, 0, err
	}
	failed := map[string]int{}
	for k, r := range jobs {
		if r.err != nil {
			failed[k.field]++
		}
	}
	for _, row := range rows {
		for field, dest := range fields {
			if r := jobs[key{field, strings.TrimSpace(row.Text(field))}]; r != nil {
				_ = row.Put(dest, r.name)
			}
		}
	}
	return failed[frameworkKey], failed["yamlId"], nil
}

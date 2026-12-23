package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

// UpgradeInfo exposes only safe metadata to output renderers.
type UpgradeInfo struct {
	Current     string `json:"current_version"`
	Minimum     string `json:"minimum_version"`
	Recommended string `json:"recommended_version"`
	Available   bool   `json:"upgrade_available"`
	Required    bool   `json:"upgrade_required"`
	Revision    int64  `json:"policy_revision"`
	address     string
	verified    bool
}

func (u UpgradeInfo) DownloadURL() (string, error) {
	if u.address == "" {
		return "", errors.New("请管理员为推荐版本配置有效的 HTTPS 升级说明地址")
	}
	return msiUpgradeURL(u.address, u.verified)
}

// Compare policy versions as four numeric components (1.2.3 == 1.2.3.0).
func CompareVersions(a, b string) int {
	parts := func(v string) [4]int {
		var n [4]int
		for i, s := range strings.SplitN(v, ".", 4) {
			n[i], _ = strconv.Atoi(s)
		}
		return n
	}
	x, y := parts(a), parts(b)
	return slices.Compare(x[:], y[:])
}

func (s Session) LatestVersion(ctx context.Context) (UpgradeInfo, error) {
	var info UpgradeInfo
	profile, err := s.Config.RequireProfile()
	if err != nil {
		return info, err
	}
	if !s.Config.Access.Active() || s.Config.Access.URL == "" {
		return info, errors.New("检查更新需要配置在线权限服务")
	}
	creds, err := s.Paths.LoadCredentials(profile, time.Now())
	if err != nil {
		return info, err
	}
	business, err := s.Paths.SelectedBusiness(creds)
	if err != nil {
		return info, err
	}
	client, err := accessTransport(s.Config.Access)
	if err != nil {
		return info, err
	}
	defer client.CloseIdleConnections()
	base := strings.TrimSuffix(accessBase(s), "/api/v1/access/")
	query := url.Values{"username": {creds.Username}, "environment": {profile.Name}, "platform_origin": {profile.Origin()}}
	meta := invocation{version: s.CLIVersion, id: localstate.NewID()}
	status, payload, err := requestJSON(ctx, client, http.MethodGet, base+"/api/cli/version/latest?"+query.Encode(), nil, meta.headers(business), "权限服务")
	if err != nil {
		return info, err
	}
	switch status {
	case http.StatusForbidden, http.StatusUnauthorized:
		return info, fmt.Errorf("当前账号或环境未获升级查询授权：%w", ErrPermissionDenied)
	case http.StatusNotFound:
		return info, errors.New("权限服务尚未提供升级查询接口，请联系管理员")
	case http.StatusConflict:
		var detail struct{ Detail string }
		_ = json.Unmarshal(payload, &detail)
		switch detail.Detail {
		case "未配置推荐版本", "推荐版本低于最低准入版本", "推荐版本已禁用", "推荐版本对应多个升级说明地址":
			return info, fmt.Errorf("%s，请联系管理员", detail.Detail)
		}
		return info, errors.New("升级策略冲突，请联系管理员")
	case http.StatusOK:
	default:
		return info, fmt.Errorf("检查更新失败，HTTP %d", status)
	}
	response := struct {
		*UpgradeInfo
		URL string `json:"upgrade_url"`
	}{UpgradeInfo: &info}
	if json.Unmarshal(payload, &response) != nil || info.Current != s.CLIVersion || !policyVersion.MatchString(info.Current) ||
		!policyVersion.MatchString(info.Recommended) || info.Minimum != "" && (!policyVersion.MatchString(info.Minimum) || CompareVersions(info.Recommended, info.Minimum) < 0) {
		return UpgradeInfo{}, errors.New("权限服务返回的升级版本无效")
	}
	info.Available = CompareVersions(info.Recommended, info.Current) > 0
	info.address = validatedUpgradeURL(response.URL)
	endpoint, err := url.Parse(base)
	info.verified = err == nil && validSignedURL(endpoint)
	return info, nil
}

package localstate

import "strings"

type TenantCandidate struct {
	DepartmentID   string `json:"department_id"`
	DepartmentName string `json:"department_name"`
	TenantID       string `json:"tenant_id"`
	TenantName     string `json:"tenant_name"`
}

type TenantMatchError struct {
	Code       string
	Query      string
	Candidates []TenantCandidate
}

func (e *TenantMatchError) Error() string {
	switch e.Code {
	case "TENANT_AMBIGUOUS":
		return "存在多个精确匹配的租户，请选择目标租户"
	case "TENANT_CONFIRM_REQUIRED":
		return "仅找到部分匹配的租户，请确认目标租户"
	default:
		return "未找到匹配的租户，请核对租户名称或 ID"
	}
}

func matchTenant(catalog []Department, department, query string) (TenantCandidate, error) {
	var exact, partial []TenantCandidate
	needle := strings.ToLower(query)
	for _, d := range catalog {
		if department != "" && department != d.ID {
			continue
		}
		for _, t := range d.Tenants {
			if !validHeader(t.ID) || needle == "" {
				continue
			}
			candidate := TenantCandidate{d.ID, d.Name, t.ID, t.Name}
			if t.ID == query || t.Name == query {
				exact = append(exact, candidate)
			} else if strings.Contains(strings.ToLower(t.ID), needle) || strings.Contains(strings.ToLower(t.Name), needle) {
				partial = append(partial, candidate)
			}
		}
	}
	switch {
	case len(exact) == 1:
		return exact[0], nil
	case len(exact) > 1:
		return TenantCandidate{}, &TenantMatchError{"TENANT_AMBIGUOUS", query, exact}
	case len(partial) > 0:
		return TenantCandidate{}, &TenantMatchError{"TENANT_CONFIRM_REQUIRED", query, partial}
	default:
		return TenantCandidate{}, &TenantMatchError{"TENANT_NOT_FOUND", query, []TenantCandidate{}}
	}
}

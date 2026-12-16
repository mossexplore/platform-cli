package localstate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

var (
	ErrAuthRequired    = errors.New("当前环境未登录，请运行 ml env connect")
	ErrAuthExpired     = errors.New("当前环境的登录缓存已过期")
	ErrBusinessUnbound = errors.New("当前环境 selected.businessId 无效或业务选择已失效")
)

type Credentials struct {
	Origin        string          `json:"platform_origin"`
	StateID       string          `json:"state_id"`
	Profile       string          `json:"profile"`
	Username      string          `json:"username"`
	Cookie        string          `json:"cookie"`
	CSRFToken     string          `json:"csrftoken"`
	AcquiredAt    json.RawMessage `json:"acquired_at,omitempty"`
	ChineseName   string          `json:"cn_name,omitempty"`
	Department    string          `json:"department,omitempty"`
	IsSuperAdmin  *bool           `json:"is_super_admin,omitempty"`
	IsAISupporter *bool           `json:"is_ai_supporter,omitempty"`
	ExpiresAt     json.RawMessage `json:"expires_at"`
}

type credentialFile struct {
	Profiles map[string]Credentials `json:"profiles"`
}

func (p Paths) CredentialsFor(profile Profile) (Credentials, error) {
	var file credentialFile
	if err := readJSON(p.Credentials(), &file); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Credentials{}, ErrAuthRequired
		}
		return Credentials{}, err
	}
	return file.forProfile(profile)
}

func (p Paths) EnvironmentCredentials(profiles []Profile) map[string]Credentials {
	var file credentialFile
	if err := readJSON(p.Credentials(), &file); err != nil {
		return nil
	}
	credentials := make(map[string]Credentials)
	for _, profile := range profiles {
		if creds, err := file.forProfile(profile); err == nil {
			credentials[profile.Name] = creds
		}
	}
	return credentials
}

func (file credentialFile) forProfile(profile Profile) (Credentials, error) {
	creds, exists := file.Profiles[profile.Name]
	if !exists {
		return Credentials{}, ErrAuthRequired
	}
	if creds.Profile != profile.Name || creds.Origin != profile.Origin() ||
		!identifier.MatchString(creds.StateID) || !validHeader(creds.Username) || !validHeader(creds.Cookie) ||
		!validHeader(creds.CSRFToken) {
		return Credentials{}, errors.New("当前环境的登录缓存无效")
	}
	return creds, nil
}

func (p Paths) LoadCredentials(profile Profile, now time.Time) (Credentials, error) {
	creds, err := p.CredentialsFor(profile)
	if err != nil {
		return Credentials{}, err
	}
	expiry, err := creds.Expiry()
	if err != nil {
		return Credentials{}, err
	}
	if !now.Before(expiry) {
		return Credentials{}, ErrAuthExpired
	}
	return creds, nil
}

func (c Credentials) Expiry() (time.Time, error)   { return parseCacheTime(c.ExpiresAt) }
func (c Credentials) Acquired() (time.Time, error) { return parseCacheTime(c.AcquiredAt) }

func parseCacheTime(value json.RawMessage) (time.Time, error) {
	var text string
	if json.Unmarshal(value, &text) == nil && text != "" {
		instant, err := time.Parse(time.RFC3339Nano, strings.Replace(text, " ", "T", 1))
		if err == nil {
			return instant, nil
		}
	}
	var seconds float64
	if json.Unmarshal(value, &seconds) == nil && seconds > 0 && seconds < 253402300800 {
		return time.Unix(int64(seconds), int64((seconds-float64(int64(seconds)))*1e9)), nil
	}
	return time.Time{}, errors.New("登录缓存有效期格式无效")
}

type Department struct {
	Name    string   `json:"name,omitempty"`
	ID      string   `json:"id"`
	Tenants []Tenant `json:"tenants"`
}

type Tenant struct {
	Name  string `json:"name,omitempty"`
	ID    string `json:"id"`
	Teams []Team `json:"teams"`
}

type Team struct {
	Name       string `json:"name,omitempty"`
	ID         string `json:"id"`
	Key        string `json:"key"`
	Status     string `json:"status"`
	BusinessID string `json:"businessId"`
}

type Selection struct {
	DepartmentID string `json:"department_id"`
	TenantID     string `json:"tenant_id"`
	TeamID       string `json:"team_id"`
	BusinessID   string `json:"businessId"`
}

type businessFile struct {
	Version  int                      `json:"version"`
	Profiles map[string]BusinessEntry `json:"profiles"`
}

type BusinessEntry struct {
	Username string       `json:"username"`
	Origin   string       `json:"origin,omitempty"`
	StateID  string       `json:"state_id"`
	Catalog  []Department `json:"catalog"`
	Selected Selection    `json:"selected"`
}

func (p Paths) BusinessEntry(creds Credentials) (BusinessEntry, error) {
	if err := p.ValidateSession(); err != nil {
		return BusinessEntry{}, err
	}
	var file businessFile
	if err := readJSON(p.Business(), &file); err != nil {
		return BusinessEntry{}, err
	}
	entry, err := file.entry(creds, p.BusinessOverride != "")
	if err != nil {
		return BusinessEntry{}, err
	}
	if !p.IsSessionIsolated() || p.BusinessOverride != "" {
		return entry, nil
	}
	state, _, err := p.LoadSessionState()
	if err != nil {
		return BusinessEntry{}, err
	}
	entry.Selected = Selection{}
	if sel, ok := state.Selections[creds.Profile]; ok && sel.matchesAccount(creds) {
		candidate := sel.toSelection()
		if validHeader(candidate.BusinessID) && matchesSelection(entry.Catalog, candidate) {
			entry.Selected = candidate
		}
	}
	return entry, nil
}

func (file businessFile) entry(creds Credentials, allowLegacy bool) (BusinessEntry, error) {
	if file.Version != 2 {
		return BusinessEntry{}, errors.New("business.json 版本不兼容")
	}
	entry := file.Profiles[creds.Profile]
	if entry.Username != creds.Username || entry.Origin != "" && entry.Origin != creds.Origin ||
		entry.StateID != creds.StateID && !(allowLegacy && entry.StateID == "") {
		return BusinessEntry{}, errors.New("当前环境的业务目录与登录账号不匹配")
	}
	return entry, nil
}

func (p Paths) SelectedBusiness(creds Credentials) (string, error) {
	entry, err := p.SelectedBusinessEntry(creds)
	return entry.Selected.BusinessID, err
}

// SelectedBusinessEntry returns the same validated selection and catalog used for the request.
func (p Paths) SelectedBusinessEntry(creds Credentials) (BusinessEntry, error) {
	return p.selectedBusiness(creds, nil)
}

func (entry BusinessEntry) TenantName() string {
	for _, dept := range entry.Catalog {
		if dept.ID != entry.Selected.DepartmentID {
			continue
		}
		for _, t := range dept.Tenants {
			if t.ID == entry.Selected.TenantID {
				return t.Name
			}
		}
	}
	return ""
}

type KeepaliveTarget struct {
	BusinessID       string
	SessionUpdatedAt time.Time
}

func (p Paths) KeepaliveTarget(creds Credentials) (KeepaliveTarget, error) {
	if !p.IsSessionIsolated() {
		id, err := p.SelectedBusiness(creds)
		return KeepaliveTarget{BusinessID: id}, err
	}
	state, _, err := p.LoadSessionState()
	if err != nil {
		return KeepaliveTarget{}, err
	}
	if state.Current != creds.Profile {
		return KeepaliveTarget{}, ErrSessionEnvUnbound
	}
	entry, err := p.selectedBusiness(creds, &state)
	return KeepaliveTarget{BusinessID: entry.Selected.BusinessID, SessionUpdatedAt: state.UpdatedAt}, err
}

func (p Paths) selectedBusiness(creds Credentials, state *SessionState) (BusinessEntry, error) {
	if err := p.ValidateSession(); err != nil {
		return BusinessEntry{}, err
	}
	if !p.IsSessionIsolated() || p.BusinessOverride != "" {
		entry, err := p.BusinessEntry(creds)
		if err != nil {
			return BusinessEntry{}, err
		}
		saved := entry.Selected
		if !validHeader(saved.BusinessID) || !matchesSelection(entry.Catalog, saved) {
			return BusinessEntry{}, ErrBusinessUnbound
		}
		return entry, nil
	}
	var file businessFile
	if err := readJSON(p.Business(), &file); err != nil {
		return BusinessEntry{}, err
	}
	entry, err := file.entry(creds, false)
	if err != nil {
		return BusinessEntry{}, err
	}
	if state == nil {
		loaded, _, err := p.LoadSessionState()
		if err != nil {
			return BusinessEntry{}, err
		}
		state = &loaded
	}
	sel, ok := state.Selections[creds.Profile]
	if !ok || sel.BusinessID == "" {
		return BusinessEntry{}, sessionBusinessUnboundError(creds.Profile)
	}
	candidate := sel.toSelection()
	if !sel.matchesAccount(creds) || !validHeader(candidate.BusinessID) || !matchesSelection(entry.Catalog, candidate) {
		return BusinessEntry{}, sessionBusinessInvalidError(creds.Profile)
	}
	entry.Selected = candidate
	return entry, nil
}

func matchesSelection(departments []Department, selected Selection) bool {
	for _, department := range departments {
		if department.ID != selected.DepartmentID {
			continue
		}
		for _, tenant := range department.Tenants {
			if tenant.ID != selected.TenantID {
				continue
			}
			if selected.TeamID == "" {
				return tenant.ID == selected.BusinessID
			}
			for _, team := range tenant.Teams {
				if (team.ID == selected.TeamID || team.Key == selected.TeamID) &&
					team.Status == "available" && team.BusinessID == selected.BusinessID {
					return true
				}
			}
		}
	}
	return false
}

func validHeader(value string) bool {
	return strings.TrimSpace(value) == value && value != "" && strings.IndexFunc(value, func(r rune) bool { return r < 32 || r == 127 }) == -1
}

func readJSON(path string, target any) error {
	contents, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("无法读取状态文件: %w", err)
	}
	if err := json.Unmarshal(contents, target); err != nil {
		return errors.New("状态文件 JSON 无效: " + path)
	}
	return nil
}

func (p Paths) ExtendCredentials(profile Profile, current Credentials, businessID, cookie, token string, ttl time.Duration) error {
	unlock, err := p.LockState()
	if err != nil {
		return err
	}
	defer unlock()
	return p.extendCredentialsLocked(profile, current, KeepaliveTarget{BusinessID: businessID}, cookie, token, ttl, false)
}

// TryExtendKeepaliveCredentials acquires the locks in state, session, registry
// order. The worker supplies commit to validate its ownership before writing.
func (p Paths) TryExtendKeepaliveCredentials(profile Profile, current Credentials, target KeepaliveTarget, cookie, token string, ttl time.Duration, commit func(write func() error) error) error {
	unlock, err := p.lockStateWithin(0)
	if err != nil {
		return err
	}
	defer unlock()
	if p.IsSessionIsolated() {
		unlockSession, err := p.lockSessionWithin(0)
		if err != nil {
			return err
		}
		defer unlockSession()
	}
	return commit(func() error {
		return p.extendCredentialsLocked(profile, current, target, cookie, token, ttl, true)
	})
}

func (p Paths) extendCredentialsLocked(profile Profile, current Credentials, target KeepaliveTarget, cookie, token string, ttl time.Duration, keepalive bool) error {
	latest, err := p.CredentialsFor(profile)
	if err != nil {
		return err
	}
	if latest.StateID != current.StateID || latest.Username != current.Username || latest.Cookie != current.Cookie || latest.CSRFToken != current.CSRFToken {
		return errors.New("登录会话已由其他命令更新")
	}
	if keepalive {
		active, err := p.KeepaliveTarget(latest)
		if err != nil || active != target {
			return errors.New("保活期间业务上下文已变化")
		}
	} else if id, err := p.SelectedBusiness(latest); err != nil || id != target.BusinessID {
		return errors.New("保活期间业务上下文已变化")
	}
	if cookie != "" && validHeader(cookie) {
		latest.Cookie = cookie
	}
	if token != "" && validHeader(token) {
		latest.CSRFToken = token
	}
	if expires, err := latest.Expiry(); err != nil || time.Until(expires) <= ttl {
		stamp, err := json.Marshal(time.Now().Add(ttl))
		if err != nil {
			return err
		}
		latest.ExpiresAt = stamp
	}
	var file credentialFile
	if err := readJSON(p.Credentials(), &file); err != nil {
		return err
	}
	file.Profiles[profile.Name] = latest
	return writeState(p.Credentials(), file)
}

package localstate

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func (p Paths) UseEnvironment(name string) (Profile, error) {
	if err := p.ValidateSession(); err != nil {
		return Profile{}, err
	}
	if p.IsSessionIsolated() {
		if p.packaged == nil {
			return Profile{}, errors.New("Go CLI 未加载内置配置")
		}
		for _, profile := range p.packaged.Profiles {
			if profile.Name != name {
				continue
			}
			return profile, p.setSessionEnvironment(name)
		}
		return Profile{}, fmt.Errorf("环境 %q 不存在", name)
	}
	unlock, err := p.LockState()
	if err != nil {
		return Profile{}, err
	}
	defer unlock()
	cfg, err := LoadConfig(p)
	if err != nil {
		return Profile{}, err
	}
	for _, profile := range cfg.Profiles {
		if profile.Name != name {
			continue
		}
		return profile, p.writeCurrent(name)
	}
	return Profile{}, fmt.Errorf("环境 %q 不存在", name)
}

func (p Paths) BrowserProfile(profile Profile) string {
	key := sha256.Sum256([]byte(profile.Name + "\x00" + profile.Origin()))
	return filepath.Join(p.Dir, "edge", fmt.Sprintf("%x", key))
}

func (p Paths) Logout(profile Profile, all, forget bool) error {
	unlockLogin, err := p.LockLogin()
	if err != nil {
		return err
	}
	defer unlockLogin()
	unlock, err := p.LockState()
	if err != nil {
		return err
	}
	defer unlock()
	file := credentialFile{}
	if err := readExisting(p.Credentials(), &file); err != nil {
		return err
	}
	if all {
		if err := os.Remove(p.Credentials()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	} else if _, exists := file.Profiles[profile.Name]; exists {
		delete(file.Profiles, profile.Name)
		if err := writeState(p.Credentials(), file); err != nil {
			return err
		}
	}
	if !forget {
		return nil
	}
	if all {
		return os.RemoveAll(filepath.Join(p.Dir, "edge"))
	}
	return os.RemoveAll(p.BrowserProfile(profile))
}

func (p Paths) SelectBusiness(profile Profile, creds Credentials, department, tenant, team string) (BusinessEntry, error) {
	entry, _, err := p.SwitchBusiness(profile, creds, department, tenant, team, false)
	return entry, err
}

var errAlreadySelected = errors.New("当前业务已选中")

// SwitchBusiness resolves the target under the state lock and reports whether the selection changed.
func (p Paths) SwitchBusiness(profile Profile, creds Credentials, department, tenant, team string, matchName bool) (BusinessEntry, bool, error) {
	if err := p.ValidateSession(); err != nil {
		return BusinessEntry{}, false, err
	}
	unlock, err := p.LockState()
	if err != nil {
		return BusinessEntry{}, false, err
	}
	defer unlock()
	cfg, err := LoadConfig(p)
	if err != nil {
		return BusinessEntry{}, false, err
	}
	if cfg.Current != profile.Name || cfg.Profile().Origin() != profile.Origin() {
		return BusinessEntry{}, false, errors.New("选择期间当前环境已变化，请重新选择")
	}
	latest, err := p.LoadCredentials(profile, time.Now())
	if err != nil {
		return BusinessEntry{}, false, err
	}
	if latest.StateID != creds.StateID || latest.Username != creds.Username {
		return BusinessEntry{}, false, errors.New("选择期间登录账号或业务目录已变化，请重新选择")
	}
	var file businessFile
	if err := readJSON(p.Business(), &file); err != nil {
		return BusinessEntry{}, false, err
	}
	entry, err := file.entry(latest, false)
	if err != nil {
		return BusinessEntry{}, false, err
	}
	if matchName {
		target, err := matchTenant(entry.Catalog, department, tenant)
		if err != nil {
			return BusinessEntry{}, false, err
		}
		department, tenant = target.DepartmentID, target.TenantID
	}
	selection, err := chooseBusiness(entry.Catalog, department, tenant, team)
	if err != nil {
		return BusinessEntry{}, false, err
	}
	if !p.IsSessionIsolated() && entry.Selected == selection {
		return entry, false, nil
	}
	entry.Selected = selection
	if p.IsSessionIsolated() {
		err = p.UpdateSessionState(func(state *SessionState) error {
			if state.Current != profile.Name {
				return errors.New("选择期间当前环境已变化，请重新选择")
			}
			if current, ok := state.Selections[profile.Name]; ok && current.matchesAccount(latest) && current.toSelection() == selection {
				return errAlreadySelected
			}
			if state.Selections == nil {
				state.Selections = make(map[string]SessionSelection)
			}
			state.Selections[profile.Name] = sessionSelectionFrom(latest, selection)
			return nil
		})
		if errors.Is(err, errAlreadySelected) {
			return entry, false, nil
		}
		return entry, err == nil, err
	}
	entry.Origin = latest.Origin
	file.Profiles[profile.Name] = entry
	err = writeState(p.Business(), file)
	return entry, err == nil, err
}

func chooseBusiness(catalog []Department, department, tenant, team string) (Selection, error) {
	var matches []Selection
	for _, dept := range catalog {
		if department != "" && dept.ID != department {
			continue
		}
		for _, item := range dept.Tenants {
			if item.ID != tenant {
				continue
			}
			if team == "" && validHeader(item.ID) {
				matches = append(matches, Selection{DepartmentID: dept.ID, TenantID: item.ID, BusinessID: item.ID})
				continue
			}
			for _, candidate := range item.Teams {
				if (candidate.ID == team || candidate.Key == team) && candidate.Status == "available" && validHeader(candidate.BusinessID) {
					matches = append(matches, Selection{dept.ID, item.ID, candidate.ID, candidate.BusinessID})
				}
			}
		}
	}
	if len(matches) != 1 {
		return Selection{}, errors.New("业务不可选或存在歧义，请用 ml business list 核对部门、租户和团队 ID")
	}
	return matches[0], nil
}

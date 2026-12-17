// Package store: 每个 agent 自己的账号表（data/agents/<id>/accounts.json）。
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"k7m3p/internal/core"
)

type Store struct {
	mu       sync.Mutex
	path     string
	accounts []*core.Account
}

func Open(path string) *Store {
	s := &Store{path: path}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &s.accounts)
	}
	return s
}

func (s *Store) Path() string { return s.path }

func (s *Store) All() []*core.Account {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*core.Account, len(s.accounts))
	copy(out, s.accounts)
	return out
}

// Pick 取一个可用账号（启用且区域匹配；region 为空则任意）。
func (s *Store) Pick(region string) *core.Account {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.accounts {
		if a == nil || !a.Enabled || a.UID == "" {
			continue
		}
		if region != "" && a.Region != region {
			continue
		}
		return a
	}
	return nil
}

// Upsert 按 UID 新增或替换，然后落盘。
func (s *Store) Upsert(acc *core.Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if acc.Creds == nil {
		acc.Creds = map[string]string{}
	}
	if acc.Metadata == nil {
		acc.Metadata = map[string]string{}
	}
	for i, a := range s.accounts {
		if a != nil && a.UID == acc.UID {
			s.accounts[i] = acc
			return s.saveLocked()
		}
	}
	s.accounts = append(s.accounts, acc)
	return s.saveLocked()
}

// Remove 删除账号。
func (s *Store) Remove(uid string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.accounts[:0]
	found := false
	for _, a := range s.accounts {
		if a != nil && a.UID == uid {
			found = true
			continue
		}
		out = append(out, a)
	}
	s.accounts = out
	if found {
		_ = s.saveLocked()
	}
	return found
}

func (s *Store) saveLocked() error {
	if dir := filepath.Dir(s.path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	buf, err := json.MarshalIndent(s.accounts, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, buf, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

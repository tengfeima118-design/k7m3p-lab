package core

// 下游 API Key 管理（照 workbuddy2api dkeys 实现）。
//
// Key 形态：sk-dk- 前缀 + base64url(16 字节随机)。只存 sha256 摘要；
// 明文只在创建时返回一次（wb2api internal/dkeys/dkeys.go）。
// 内置 api_key 恒有效（管理员），下游 Key 只用于 /v1/*。

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"
)

type DKey struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Digest        string    `json:"digest"` // sha256 摘要（明文不落盘）
	Secret        string    `json:"-"`
	Summary       string    `json:"summary"`
	Unlimited     bool      `json:"unlimited"`
	CreditLimit   float64   `json:"credit_limit"`
	MaxConcurrent int       `json:"max_concurrent"`
	RatePerMinute int       `json:"rate_per_minute"`
	Enabled       bool      `json:"enabled"`
	CreatedAt     time.Time `json:"created_at"`
	UsedCredits   float64   `json:"used_credits"`
	ReqCount      int64     `json:"req_count"`
}

type DKeyStore struct {
	mu   sync.RWMutex
	path string
	keys []*DKey
	byID map[string]*DKey
	bySm map[string]*DKey // digest → key
}

var DKeys = &DKeyStore{byID: map[string]*DKey{}, bySm: map[string]*DKey{}}

func dkeyDigest(secret string) string {
	h := sha256.Sum256([]byte(secret))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

// SetDKeysPath 设置落盘路径并加载已有数据。
func (s *DKeyStore) SetDKeysPath(path string) {
	s.mu.Lock()
	s.path = path
	s.mu.Unlock()
	if path != "" {
		s.load()
	}
}

// Create 生成一把新 Key，返回明文（仅此一次）。
func (s *DKeyStore) Create(name string, unlimited bool, creditLimit float64, maxConcurrent, ratePerMinute int) (*DKey, string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return nil, "", fmt.Errorf("gen key: %w", err)
	}
	secret := "sk-dk-" + base64.RawURLEncoding.EncodeToString(raw)
	k := &DKey{
		ID:            fmt.Sprintf("k%08x", time.Now().UnixNano()&0xffffffff),
		Name:          name,
		Digest:        dkeyDigest(secret),
		Summary:       "…" + secret[len(secret)-4:],
		Unlimited:     unlimited,
		CreditLimit:   creditLimit,
		MaxConcurrent: maxConcurrent,
		RatePerMinute: ratePerMinute,
		Enabled:       true,
		CreatedAt:     time.Now(),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys = append(s.keys, k)
	s.byID[k.ID] = k
	s.bySm[k.Digest] = k
	s.persistLocked()
	return k, secret, nil
}

// Verify 校验明文 Key；命中且启用返回其记录。
func (s *DKeyStore) Verify(secret string) *DKey {
	if secret == "" {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	k := s.bySm[dkeyDigest(secret)]
	if k == nil || !k.Enabled {
		return nil
	}
	return k
}

func (s *DKeyStore) Admit(k *DKey, estCredits float64) bool {
	if k.Unlimited {
		return true
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return k.UsedCredits+estCredits <= k.CreditLimit
}

func (s *DKeyStore) Record(k *DKey, credits float64) {
	if k == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k.UsedCredits += credits
	k.ReqCount++
}

// List 返回副本（不含明文）。
func (s *DKeyStore) List() []DKey {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]DKey, len(s.keys))
	for i, k := range s.keys {
		out[i] = *k
	}
	return out
}

func (s *DKeyStore) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	k, ok := s.byID[id]
	if !ok {
		return false
	}
	delete(s.byID, id)
	delete(s.bySm, k.Digest)
	for i, e := range s.keys {
		if e == k {
			s.keys = append(s.keys[:i], s.keys[i+1:]...)
			break
		}
	}
	s.persistLocked()
	return true
}

func (s *DKeyStore) SetEnabled(id string, on bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	k, ok := s.byID[id]
	if !ok {
		return false
	}
	k.Enabled = on
	s.persistLocked()
	return true
}

func (s *DKeyStore) persistLocked() {
	if s.path == "" {
		return
	}
	b, err := json.MarshalIndent(struct {
		Keys []*DKey `json:"keys"`
	}{s.keys}, "", "  ")
	if err != nil {
		return
	}
	tmp := s.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) != nil {
		return
	}
	_ = os.Rename(tmp, s.path)
}

func (s *DKeyStore) load() {
	b, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var r struct {
		Keys []*DKey `json:"keys"`
	}
	if json.Unmarshal(b, &r) != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range r.Keys {
		if k == nil || k.ID == "" {
			continue
		}
		s.keys = append(s.keys, k)
		s.byID[k.ID] = k
		if k.Digest != "" {
			s.bySm[k.Digest] = k
		}
	}
}

// VerifyDKeyOrAdmin 先比管理员 api_key（常量时间），再查下游库。
func VerifyDKeyOrAdmin(adminKey, secret string) bool {
	if adminKey != "" && subtle.ConstantTimeCompare([]byte(secret), []byte(adminKey)) == 1 {
		return true
	}
	return DKeys.Verify(secret) != nil
}

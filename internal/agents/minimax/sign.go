package minimax

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"k7m3p/internal/core"
)

// MiniMax Cloud 请求签名（照 SigninHub/backend/signbot/minimax.py 逐字复刻）。
//
// 为什么必须签名：SigninHub 注释原文「签名（缺一不可，否则 403）」。
// gw7 原来的 cloudDo 只发 Authorization: Bearer，能拿到 200 但结果不对：
// 实测 today_status=2（=Claimable 可领）却被当成未领、claim 回 claim_result=1 但余额 0。
//
// 协议（sh_minimax.py 实测 2026-11-20）：
//
//	x-timestamp = 秒级 unix
//	x-signature = md5(str(second) + "I*7Cf%WZ#S&%1RlZJ&C2" + body)
//	yy          = md5(quote(path + "?" + query) + "_" + (body or "{}") + md5(ms) + "ooui")
//	query 固定 22 个参数（含 uuid5 / device_id 按账号派生）
//	认证双通道：token 以 mmoat_ 开头 → Authorization: Bearer；否则只发 token 头。
const (
	signSalt       = "I*7Cf%WZ#S&%1RlZJ&C2"
	yySuffix       = "ooui"
	desktopVersion = "3.1.16"
	appVersionCode = "22201"
	minimaxUA      = "MiniMaxAgent Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) MiniMax/3.1.16 Chrome/148.0.7778.280 Safari/537.36"
)

// dnsNS 是 Python uuid.NAMESPACE_DNS
var dnsNS = [16]byte{0x6b, 0xa7, 0xb8, 0x10, 0x9d, 0xad, 0x11, 0xd1, 0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8}

func md5hex(s string) string {
	h := md5.Sum([]byte(s))
	return hex.EncodeToString(h[:])
}

// pyQuote 等价 Python urllib.parse.quote(s, safe="")：unreserved 保留，其余 %XX 大写。
func pyQuote(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '_' || c == '-' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// uuid5 等价 Python uuid.uuid5(NAMESPACE_DNS, name)。
func uuid5(name string) string {
	h := sha1.New()
	h.Write(dnsNS[:])
	h.Write([]byte(name))
	b := h.Sum(nil)[:16]
	b[6] = (b[6] & 0x0f) | 0x50
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// fingerprintSeed：优先 userId，其次 accessToken 前 32 位，兜底 "minimax"。
func fingerprintSeed(userID, token string) string {
	if v := strings.TrimSpace(userID); v != "" && v != "0" {
		return v
	}
	if t := strings.TrimSpace(token); t != "" {
		if len(t) > 32 {
			return t[:32]
		}
		return t
	}
	return "minimax"
}

// deviceID 等价 python: str(int(sha256("signhub-device:"+seed).hexdigest()[:15],16)).zfill(16)[:16]。
// 注意是 **hexdigest 的前 15 个十六进制字符**（60 bit），不是 digest 的前 15 字节。
func deviceID(seed string) string {
	h := sha256.Sum256([]byte("signhub-device:" + seed))
	hexStr := hex.EncodeToString(h[:])[:15]
	n := new(big.Int)
	_, _ = n.SetString(hexStr, 16)
	s := n.String()
	for len(s) < 16 {
		s = "0" + s
	}
	if len(s) > 16 {
		s = s[:16]
	}
	return s
}

// signedPrefix 返回签名请求要用的 prefix（用于替换 CloudBase）。
// 为了让签名 URL 的 path 是 "/minimax-cloud/api/v1/signin/status"，需要 base 到 host 为止。
func hostBase(c *Client) string {
	b := c.BaseURL
	if i := strings.Index(b, "/mavis/api/"); i >= 0 {
		return b[:i]
	}
	// 已经是 host 或带别的前缀：取 scheme://host
	if u, err := url.Parse(b); err == nil && u.Scheme != "" && u.Host != "" {
		return u.Scheme + "://" + u.Host
	}
	return strings.TrimRight(b, "/")
}

// cloudSigned 带签名的 minimax-cloud 请求（SigninHub 的 _signed_request）。
//
// path 形如 "/minimax-cloud/api/v1/signin/status"（不含 host、不含 query）。
// body: GET 传 ""（x-signature 用空），POST 传 "{}"。返回 (HTTP 状态码, 响应体, err)。
func (c *Client) cloudSigned(ctx context.Context, cred Credentials, userID, method, path, body string) (int, []byte, error) {
	nowMs := time.Now().UnixMilli()
	second := nowMs / 1000
	tok := strings.TrimSpace(cred.AccessToken)
	seed := fingerprintSeed(userID, tok)
	devUUID := uuid5("signhub-minimax:" + seed)
	devID := deviceID(seed)
	if userID == "" {
		userID = "0"
	}

	params := [][2]string{
		{"device_platform", "web"},
		{"biz_id", "3"},
		{"app_id", "3001"},
		{"version_code", appVersionCode},
		{"unix", strconv.FormatInt(nowMs, 10)},
		{"timezone_offset", "28800"},
		{"is_desktop", "1"},
		{"desktop_version", desktopVersion},
		{"sys_language", "zh"},
		{"lang", "zh"},
		{"uuid", devUUID},
		{"device_id", devID},
		{"os_name", "Windows"},
		{"browser_name", "Chrome"},
		{"device_memory", "16"},
		{"cpu_core_num", "20"},
		{"browser_language", "zh-CN"},
		{"browser_platform", "Win32"},
		{"user_id", userID},
		{"screen_width", "1920"},
		{"screen_height", "1080"},
		{"client", "desktop"},
	}
	parts := make([]string, 0, len(params))
	for _, p := range params {
		parts = append(parts, url.QueryEscape(p[0])+"="+url.QueryEscape(p[1]))
	}
	query := strings.Join(parts, "&")
	full := path + "?" + query

	yyBody := body
	if yyBody == "" {
		yyBody = "{}"
	}
	yy := md5hex(pyQuote(full) + "_" + yyBody + md5hex(strconv.FormatInt(nowMs, 10)) + yySuffix)
	sig := md5hex(strconv.FormatInt(second, 10) + signSalt + body)

	var rdr io.Reader
	if method == http.MethodPost {
		rdr = strings.NewReader(body)
	}
	base := hostBase(c)
	u := base + full
	req, err := http.NewRequestWithContext(ctx, method, u, rdr)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("User-Agent", minimaxUA)
	req.Header.Set("Origin", base)
	req.Header.Set("Referer", base+"/")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("yy", yy)
	req.Header.Set("x-timestamp", strconv.FormatInt(second, 10))
	req.Header.Set("x-signature", sig)
	// 认证双通道：mmoat_ 开头 → Bearer；否则只发 token 头（网页 token）
	req.Header.Set("token", tok)
	if strings.HasPrefix(tok, "mmoat_") {
		req.Header.Set("Authorization", "Bearer "+tok)
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return resp.StatusCode, raw, nil
}

// CheckinCapable 检查这个账号能不能走签名（必须有 user_id 或用 token 派生）。
func accountUserID(a *account) string {
	if a == nil {
		return ""
	}
	return strings.TrimSpace(a.UserID)
}

func decodeSignedError(status int, raw []byte) error {
	var doc struct {
		BaseResp *struct {
			StatusCode int    `json:"status_code"`
			StatusMsg  string `json:"status_msg"`
		} `json:"base_resp"`
		Error string `json:"error"`
	}
	_ = json.Unmarshal(raw, &doc)
	if doc.BaseResp != nil && doc.BaseResp.StatusCode != 0 {
		return fmt.Errorf("minimax 接口错误 %d: %s", doc.BaseResp.StatusCode, doc.BaseResp.StatusMsg)
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return fmt.Errorf("minimax 登录态无效（HTTP %d）：%s", status, truncate(string(raw), 120))
	}
	if status != http.StatusOK {
		return fmt.Errorf("minimax 接口 HTTP %d: %s", status, truncate(string(raw), 160))
	}
	return nil
}

var _ = core.Balance{}

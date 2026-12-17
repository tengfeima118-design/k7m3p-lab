package upstream

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"k7m3p/internal/agents/workbuddy/b2a/auth"
	"k7m3p/internal/agents/workbuddy/b2a/billing"
)

func TestStubFlow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/billing/meter/get-user-resource":
			if r.Header.Get("Authorization") != "Bearer tokA" {
				t.Errorf("auth header = %q", r.Header.Get("Authorization"))
			}
			w.Write([]byte(`{"code":0,"data":{"Response":{"Data":{"Accounts":[{"CapacityRemainPrecise":"499.06","CycleCapacityRemainPrecise":"120.5"},{"CapacityRemainPrecise":"10","CycleCapacityRemainPrecise":""}]}}}}`))
		case "/v3/config":
			w.Write([]byte(`{"code":0,"data":{"models":[{"id":"auto","name":"Auto","credits":"x1"},{"id":"glm-5.3","name":"GLM","credits":"x0.5"},{"id":"img","name":"Img","tags":["text-to-image"]}],"agents":[{"name":"craft","models":["auto","glm-5.3"]}]}}`))
		case "/v2/billing/meter/checkin-activity-status":
			w.Write([]byte(`{"code":0,"data":{"active":true,"today_checked_in":false}}`))
		case "/v2/billing/meter/daily-checkin":
			w.Write([]byte(`{"code":0,"data":{"credit":5,"today_checked_in":true}}`))
		case "/v2/chat/completions":
			w.Header().Set("Content-Type", "text/event-stream")
			w.Write([]byte("data: {\"id\":\"c1\",\"model\":\"auto\",\"choices\":[{\"delta\":{\"content\":\"hi \"}}]}\n\n"))
			w.Write([]byte("data: {\"id\":\"c1\",\"choices\":[{\"delta\":{\"content\":\"there\"}}],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":2}}\n\n"))
			w.Write([]byte("data: [DONE]\n\n"))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()

	d := t.TempDir()
	st, err := auth.NewTokenStorePath(d + "/token.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Save(&auth.Token{AccessToken: "tokA", UID: "u1", Domain: "www.codebuddy.cn"}); err != nil {
		t.Fatal(err)
	}
	cl := New(st, func() string { return "cn" }, 30)
	cl.BillingBaseOverride = srv.URL
	cl.ChatBaseOverride = srv.URL
	cl.ConfigBaseOverride = srv.URL

	res, err := cl.Resources()
	if err != nil {
		t.Fatalf("resources: %v", err)
	}
	sum := billing.QuotaSummary(res.Data)
	if sum.Total != 130.5 {
		t.Fatalf("quota total = %v, want 130.5", sum.Total)
	}
	stRes, err := cl.CheckinStatus()
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	var sv struct {
		Data struct {
			TodayCheckedIn bool `json:"today_checked_in"`
		} `json:"data"`
	}
	_ = json.Unmarshal(stRes.Raw, &sv)
	if sv.Data.TodayCheckedIn {
		t.Fatal("expected not checked in")
	}
	cr, err := cl.ClaimCheckin()
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if !strings.Contains(string(cr.Raw), `"credit":5`) {
		t.Fatalf("claim raw: %s", cr.Raw)
	}
	mc, err := cl.FetchConfig()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if len(mc.Craft) != 2 || len(mc.Models) != 3 {
		t.Fatalf("config parsed: %+v", mc)
	}
	resp, err := cl.DoChat(context.Background(), []byte(`{"model":"auto","messages":[{"role":"user","content":"hi"}],"stream":true}`))
	if err != nil {
		t.Fatalf("chat: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("chat status %d", resp.StatusCode)
	}
	rawResp, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(rawResp), "there") {
		t.Fatalf("sse: %s", rawResp)
	}
}

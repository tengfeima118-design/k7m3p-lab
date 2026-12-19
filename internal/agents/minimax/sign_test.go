package minimax

import (
	"testing"
)

// uuid5/deviceID 必须和 SigninHub 的 python 实现逐字节一致（否则 yy/x-signature 全错）。
// 期望值来自 python3:
//
//	seed = '589180116031844354'
//	uuid.uuid5(NAMESPACE_DNS, 'signhub-minimax:'+seed) -> 55eedf9e-8851-5b07-ac54-3de03dd5165c
//	str(int(sha256('signhub-device:'+seed).hexdigest()[:15],16)).zfill(16)[:16] -> 1003275683397735
func TestSigninDerivation(t *testing.T) {
	seed := "589180116031844354"
	if got, want := uuid5("signhub-minimax:"+seed), "55eedf9e-8851-5b07-ac54-3de03dd5165c"; got != want {
		t.Errorf("uuid5 = %q, want %q", got, want)
	}
	if got, want := deviceID(seed), "1003275683397735"; got != want {
		t.Errorf("deviceID = %q, want %q", got, want)
	}
	if got := fingerprintSeed("589180116031844354", "tok"); got != seed {
		t.Errorf("fingerprintSeed = %q, want %q (userId 优先)", got, seed)
	}
	if got := fingerprintSeed("", "abcdefghij0123456789abcdefghij0123456789"); got != "abcdefghij0123456789abcdefghij01" {
		t.Errorf("fingerprintSeed(token) = %q", got)
	}
}

// pyQuote 必须等价 python urllib.parse.quote(s, safe="")。
func TestPyQuote(t *testing.T) {
	in := "/minimax-cloud/api/v1/signin/status?a=1&b=hello world~._-"
	want := "%2Fminimax-cloud%2Fapi%2Fv1%2Fsignin%2Fstatus%3Fa%3D1%26b%3Dhello%20world~._-"
	if got := pyQuote(in); got != want {
		t.Errorf("pyQuote = %q, want %q", got, want)
	}
}

package core

import "testing"

func TestParseRate(t *testing.T) {
	cases := map[string]float64{
		"x0.79":   0.79,
		"倍率 0.78": 0.78,
		"倍率 x1.5": 1.5,
		"0.20x":   0.20,
		"":        0,
		"无价格":     0,
	}
	for in, want := range cases {
		got := ParseRate(in)
		if (want == 0 && got != 0) || (want != 0 && (got < want-0.001 || got > want+0.001)) {
			t.Fatalf("ParseRate(%q)=%v want %v", in, got, want)
		}
	}
}

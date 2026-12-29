package types

import (
	"encoding/json"
	"testing"
)

func TestMoney(t *testing.T) {
	for in, want := range map[string]string{
		"1998.9999999999998": "1999.00", // JS 中 19.99*100
		`"7800"`:             "7800.00",
		"0.005":              "0.01",
		"null":               "0.00",
		`""`:                 "0.00",
		"-1.5":               "-1.50",
	} {
		var m Money
		if err := json.Unmarshal([]byte(in), &m); err != nil || m.String() != want {
			t.Errorf("%s => %s, %v; want %s", in, m, err, want)
		}
	}
	for _, in := range []string{`"abc"`, "1e30", `"Inf"`, "100000000"} {
		var m Money
		if err := json.Unmarshal([]byte(in), &m); err == nil {
			t.Errorf("%s 应当报错，得到 %s", in, m)
		}
	}
	if got := Money(1999_00).CentsToYuan().String(); got != "19.99" {
		t.Errorf("CentsToYuan = %s", got)
	}
}

func TestID(t *testing.T) {
	const s = `"1397844263642378242"`
	for _, in := range []string{s, "1397844263642378242"} {
		var id ID
		if err := json.Unmarshal([]byte(in), &id); err != nil {
			t.Fatal(err)
		}
		if b, _ := json.Marshal(id); string(b) != s {
			t.Errorf("%s => %s", in, b)
		}
	}
}

package commerce

import (
	"os/exec"
	"testing"
)

// TestCanonicalJSON_matchesJavaScript shells out to node and checks that JSON.stringify on an
// object built with keys in the documented order is byte-identical to CanonicalJSON().
func TestCanonicalJSON_matchesJavaScript(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not on PATH; skipping cross-language canonical JSON check")
	}
	run := func(script string) string {
		t.Helper()
		out, err := exec.Command(node, "-e", script).CombinedOutput()
		if err != nil {
			t.Fatalf("node: %v\n%s", err, out)
		}
		return string(out)
	}

	c := baseConstraints()
	c.Note = `窗邊座位 — café 😀 <b>&"q" \ end`
	require.NoError(t, c.Validate())
	want, err := c.CanonicalJSON()
	require.NoError(t, err)
	got := run(`process.stdout.write(JSON.stringify({kind:"flight",origin:"TPE",destination:"NRT",date:"2026-12-20",cabin:"economy",adults:1,maxStops:0,note:"窗邊座位 — café 😀 <b>&\"q\" \\ end"}))`)
	require.Equal(t, string(want), got)

	i := baseItem()
	require.NoError(t, i.Validate())
	want, err = i.CanonicalJSON()
	require.NoError(t, err)
	got = run(`process.stdout.write(JSON.stringify({offerId:"off_123",origin:"TPE",destination:"NRT",date:"2026-12-20",cabin:"economy",adults:1,stops:0,departAt:"2026-12-20T08:30:00+08:00",arriveAt:"2026-12-20T12:45:00+09:00",carrier:"JL",flightNumber:"JL802",priceUsd:"268.00",rate:"0.01"}))`)
	require.Equal(t, string(want), got)
}

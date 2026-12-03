package agent

import (
	"sort"
	"testing"

	"github.com/UranusLin/errand-pay/merchants/aevumair"
)

// Final wave G6: every failure code the merchant can report has our own
// sentence (an unknown code would reach the model as "other").
func TestOrderFailures_matchMerchantVocabulary(t *testing.T) {
	var ours []string
	for k := range orderFailures {
		ours = append(ours, k)
	}
	sort.Strings(ours)
	theirs := aevumair.FailureCodes()
	if len(ours) != len(theirs) {
		t.Fatalf("agent orderFailures %v\nmerchant codes      %v", ours, theirs)
	}
	for i := range ours {
		if ours[i] != theirs[i] {
			t.Fatalf("agent orderFailures %v\nmerchant codes      %v", ours, theirs)
		}
	}
	for k, v := range orderFailures {
		if v == "" {
			t.Fatalf("no sentence for %s", k)
		}
	}
}

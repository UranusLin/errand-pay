package api

import (
	"sort"
	"testing"

	"github.com/UranusLin/errand-pay/merchants/aevumair"
)

// Final wave M8: the order proxy passes through exactly the merchant's
// failure vocabulary (anything else becomes "other").
func TestOrderFailureCodes_matchMerchantVocabulary(t *testing.T) {
	var ours []string
	for k, ok := range orderFailureCodes {
		if ok {
			ours = append(ours, k)
		}
	}
	sort.Strings(ours)
	theirs := aevumair.FailureCodes()
	if len(ours) != len(theirs) {
		t.Fatalf("api orderFailureCodes %v\nmerchant codes      %v", ours, theirs)
	}
	for i := range ours {
		if ours[i] != theirs[i] {
			t.Fatalf("api orderFailureCodes %v\nmerchant codes      %v", ours, theirs)
		}
	}
}

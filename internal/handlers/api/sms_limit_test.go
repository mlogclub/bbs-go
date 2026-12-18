package api

import "testing"

func TestSMSIPLimits(t *testing.T) {
	smsIPCounts.InvalidateAll()
	defer smsIPCounts.InvalidateAll()
	for _, sending := range []bool{true, false} {
		n := 300
		if sending {
			n = 60
		}
		for range n {
			if !allowSMSIP("a", sending) {
				t.Fatal("early lockout")
			}
		}
		if allowSMSIP("a", sending) || !allowSMSIP("b", sending) {
			t.Fatal("limit not isolated")
		}
	}
}

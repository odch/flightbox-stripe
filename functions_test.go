package p

import (
	"encoding/json"
	"testing"
)

func TestRTDBEvent(t *testing.T) {
	var event RTDBEvent
	entry := `{"data": null, "delta": {"method": "checkout", "amount": 3000, "paymentMethodTypes": {"twint": true}, "kiosk": true}}`
	if err := json.Unmarshal([]byte(entry), &event); err != nil {
		t.Fatal(err)
	}
	if types := event.Delta.PaymentMethodTypes; len(types) != 1 || !types["twint"] {
		t.Errorf("got payment methods %v, want twint", types)
	}
	if !event.Delta.Kiosk {
		t.Error("got no kiosk payment, want one")
	}
}

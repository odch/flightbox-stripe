package test

import (
	"strings"
	"testing"
)

func TestSummaryLeavesTheSecretsOut(t *testing.T) {
	config := &Config{
		StripeSecret:        "sk_test_secret123",
		WebHookSecret:       "whsec_secret456",
		ReturnBaseUrl:       "https://lsze-test.web.app",
		AppReturnUrl:        "https://app.dev.flightbox.aero/movements/LSZE/{arrival}/landing-fee",
		TerminalId:          "tmr_1",
		FirebaseDatabaseUrl: "https://lsze-test.firebaseio.com",
		WebHookUrl:          "not_configured",
	}
	summary := config.Summary()
	for _, secret := range []string{"sk_test_secret123", "whsec_secret456"} {
		if strings.Contains(summary, secret) {
			t.Errorf("summary contains a secret: %s", summary)
		}
	}
	for _, part := range []string{"STRIPE_SECRET=set", "WEBHOOK_SECRET=set", "RETURN_BASE_URL=https://lsze-test.web.app", "TERMINAL_ID=tmr_1"} {
		if !strings.Contains(summary, part) {
			t.Errorf("summary lacks %q: %s", part, summary)
		}
	}
	if unset := (&Config{StripeSecret: "not_configured"}).Summary(); !strings.Contains(unset, "STRIPE_SECRET=not set") ||
		!strings.Contains(unset, "WEBHOOK_SECRET=not set") {
		t.Errorf("unset secrets not reported as such: %s", unset)
	}
}

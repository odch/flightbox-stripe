package test

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v74"
	"github.com/stripe/stripe-go/v74/form"
)

func TestCheckoutReturnUrls(t *testing.T) {
	config := &Config{
		ReturnBaseUrl: "https://lsze-test.web.app",
		AppReturnUrl:  "https://app.dev.flightbox.aero/movements/LSZE/{arrival}/landing-fee",
	}
	cases := []struct {
		name, returnTo, success, cancel string
		config                          *Config
	}{
		{"a payment started in the pilot app returns there", "app",
			"https://app.dev.flightbox.aero/movements/LSZE/-Nabc_123/landing-fee?success=true",
			"https://app.dev.flightbox.aero/movements/LSZE/-Nabc_123/landing-fee?cancel=true", config},
		{"any other payment returns to the web app", "",
			"https://lsze-test.web.app/#/arrival/-Nabc_123/payment?success=true",
			"https://lsze-test.web.app/#/arrival/-Nabc_123/payment?cancel=true", config},
		{"an unknown returnTo returns to the web app", "https://evil.example.com",
			"https://lsze-test.web.app/#/arrival/-Nabc_123/payment?success=true",
			"https://lsze-test.web.app/#/arrival/-Nabc_123/payment?cancel=true", config},
		{"without APP_RETURN_URL the pilot app's payments return to the web app", "app",
			"https://lsze-test.web.app/#/arrival/-Nabc_123/payment?success=true",
			"https://lsze-test.web.app/#/arrival/-Nabc_123/payment?cancel=true",
			&Config{ReturnBaseUrl: "https://lsze-test.web.app"}},
	}
	for _, c := range cases {
		success, cancel := CheckoutReturnUrls(c.config, "-Nabc_123", c.returnTo)
		if success != c.success || cancel != c.cancel {
			t.Errorf("%s: got %q, %q; want %q, %q", c.name, success, cancel, c.success, c.cancel)
		}
	}
}

func TestCheckoutReturnUrlsEscapesTheKey(t *testing.T) {
	config := &Config{AppReturnUrl: "https://app.example.com/movements/LSZE/{arrival}/landing-fee"}
	success, _ := CheckoutReturnUrls(config, "a/b?c", "app")
	if want := "https://app.example.com/movements/LSZE/a%2Fb%3Fc/landing-fee?success=true"; success != want {
		t.Errorf("got %q, want %q", success, want)
	}
}

func TestValidateAppReturnUrl(t *testing.T) {
	valid := []string{
		"",
		"https://app.dev.flightbox.aero/movements/LSZE/{arrival}/landing-fee",
		"https://app.flightbox.aero/movements/LSZM/{arrival}",
	}
	for _, value := range valid {
		if err := ValidateAppReturnUrl(value); err != nil {
			t.Errorf("%q: unexpected error %v", value, err)
		}
	}
	invalid := []string{
		"not_configured",
		"http://app.dev.flightbox.aero/movements/LSZE/{arrival}/landing-fee",
		"https://app.dev.flightbox.aero/movements/LSZE/landing-fee",
		"https://app.dev.flightbox.aero/movements/{arrival}/{arrival}",
		"https://app.dev.flightbox.aero/movements/LSZE/landing-fee?key={arrival}",
		"https://app.dev.flightbox.aero/movements/LSZE/{arrival}?x=1",
		"https://app.dev.flightbox.aero/movements/LSZE/{arrival}#top",
		"https://app.dev.flightbox.aero/movements/LSZE/{arrival}?",
		"https://user:pw@app.dev.flightbox.aero/movements/LSZE/{arrival}",
		"https:///movements/LSZE/{arrival}",
		"javascript:alert(1)//{arrival}",
	}
	for _, value := range invalid {
		if err := ValidateAppReturnUrl(value); err == nil {
			t.Errorf("%q: expected an error", value)
		}
	}
}

func TestCheckoutSessionParams(t *testing.T) {
	config := &Config{ReturnBaseUrl: "https://lspl-test.web.app"}
	checkout := Checkout{
		Id: "-Npay", Amount: 3000, Email: "pilot@example.com", Registration: "HBPIV",
		ArrivalReference: "-Nabc_123", RefNr: "_123",
	}
	now := time.Unix(1700000000, 0)
	sent := func(types map[string]bool) map[string][]string {
		checkout.PaymentMethodTypes = types
		body := &form.Values{}
		form.AppendTo(body, CheckoutSessionParams(config, checkout, now))
		return body.ToValues()
	}

	common := map[string]string{
		"mode":                                          "payment",
		"line_items[0][price_data][currency]":           "chf",
		"line_items[0][price_data][unit_amount]":        "3000",
		"line_items[0][price_data][product_data][name]": "Landetaxe",
		"line_items[0][quantity]":                       "1",
		"customer_email":                                "pilot@example.com",
		"success_url":                                   "https://lspl-test.web.app/#/arrival/-Nabc_123/payment?success=true",
		"cancel_url":                                    "https://lspl-test.web.app/#/arrival/-Nabc_123/payment?cancel=true",
		"payment_intent_data[receipt_email]":            "pilot@example.com",
	}
	for _, prefix := range []string{"metadata", "payment_intent_data[metadata]"} {
		common[prefix+"[registration]"] = "HBPIV"
		common[prefix+"[arrival]"] = "-Nabc_123"
		common[prefix+"[refNr]"] = "_123"
		common[prefix+"[external_id]"] = "-Npay"
	}
	want := func(more map[string]string) map[string][]string {
		values := map[string][]string{}
		for _, part := range []map[string]string{common, more} {
			for key, value := range part {
				values[key] = []string{value}
			}
		}
		return values
	}

	cases := []struct {
		name  string
		types map[string]bool
		more  map[string]string
	}{
		{"every method of the account", nil, nil},
		{"none named", map[string]bool{}, nil},
		{"none offered", map[string]bool{"twint": false}, nil},
		{"one method", map[string]bool{"twint": true}, map[string]string{"payment_method_types[0]": "twint"}},
		{"several methods", map[string]bool{"twint": true, "paypal": true, "card": false},
			map[string]string{"payment_method_types[0]": "paypal", "payment_method_types[1]": "twint"}},
	}
	for _, c := range cases {
		if got, want := sent(c.types), want(c.more); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, want %v", c.name, got, want)
		}
	}
	checkout.Kiosk = true
	if got, want := sent(nil), want(map[string]string{"expires_at": "1700001860"}); !reflect.DeepEqual(got, want) {
		t.Errorf("kiosk: got %v, want %v", got, want)
	}
}

func TestClearTerminal(t *testing.T) {
	var paths []string
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		w.WriteHeader(status)
		w.Write([]byte(`{}`))
	}))
	defer server.Close()
	previous := stripe.GetBackend(stripe.APIBackend)
	defer stripe.SetBackend(stripe.APIBackend, previous)
	stripe.SetBackend(stripe.APIBackend, stripe.GetBackendWithConfig(stripe.APIBackend, &stripe.BackendConfig{
		URL: stripe.String(server.URL), MaxNetworkRetries: stripe.Int64(0),
	}))

	// An aerodrome without a terminal
	clearTerminal(&Config{TerminalId: "not_configured"})
	clearTerminal(&Config{})
	if len(paths) != 0 {
		t.Errorf("without a terminal: got %v, want no request", paths)
	}

	config := &Config{TerminalId: "tmr_1"}
	clearTerminal(config)
	// A terminal that cannot be cleared does not stop the online payment.
	status = http.StatusBadRequest
	clearTerminal(config)
	want := "POST /v1/terminal/readers/tmr_1/cancel_action"
	if len(paths) != 2 || paths[0] != want || paths[1] != want {
		t.Errorf("got %v, want twice %q", paths, want)
	}
}

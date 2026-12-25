package test

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/stripe/stripe-go/v74"
	"github.com/stripe/stripe-go/v74/checkout/session"
	"github.com/stripe/stripe-go/v74/paymentintent"
	"github.com/stripe/stripe-go/v74/terminal/reader"
)

func TerminalPayment(config *Config, id string, amount int64, receiptEMail *string, registration string) error {

	stripe.Key = config.StripeSecret

	intentParams := &stripe.PaymentIntentParams{
		Currency:           stripe.String(string(stripe.CurrencyCHF)),
		PaymentMethodTypes: []*string{stripe.String("card_present")},
		CaptureMethod:      stripe.String(string(stripe.PaymentIntentCaptureMethodAutomatic)),
		Amount:             stripe.Int64(amount),
		ReceiptEmail:       receiptEMail,
	}
	intentParams.AddMetadata("external_id", id)
	intentParams.AddMetadata("registration", registration)

	intentResult, err := paymentintent.New(intentParams)
	if err != nil {
		return err
	}
	// Not the whole intent: it holds its client secret.
	log.Printf("payment intent %s created (%s)", intentResult.ID, intentResult.Status)

	paymentParams := &stripe.TerminalReaderProcessPaymentIntentParams{
		PaymentIntent: stripe.String(intentResult.ID),
	}
	paymentResult, err := reader.ProcessPaymentIntent(config.TerminalId, paymentParams)

	if err != nil {
		return err
	}
	log.Println(paymentResult)

	return nil
}

// ReturnToApp marks a card payment started in the pilot app (its
// returnTo, written only by Flightbox's API for pilots of the pilot app).
const ReturnToApp = "app"

// CheckoutReturnUrls gives the pages Stripe sends the pilot to after the
// checkout page, paid (success) or cancelled: for a payment started in
// the pilot app (returnTo "app") the pilot app's page of the arrival,
// where APP_RETURN_URL names it; otherwise this aerodrome's Flightbox web
// app (RETURN_BASE_URL), as for a payment started there.
func CheckoutReturnUrls(config *Config, arrivalReference string, returnTo string) (success string, cancel string) {
	if returnTo == ReturnToApp && config.AppReturnUrl != "" {
		page := strings.Replace(config.AppReturnUrl, ArrivalPlaceholder, url.PathEscape(arrivalReference), 1)
		return page + "?success=true", page + "?cancel=true"
	}
	page := fmt.Sprintf("%s/#/arrival/%s/payment", config.ReturnBaseUrl, arrivalReference)
	return page + "?success=true", page + "?cancel=true"
}

// KioskSessionDuration is how long the checkout page of a kiosk stays open,
// a little above the 30 minutes Stripe asks for at least: a page left
// behind there cannot be paid hours later.
const KioskSessionDuration = 31 * time.Minute

// Checkout is an online payment as Flightbox asks for it.
type Checkout struct {
	Id               string
	Amount           int64 // cents
	Email            string
	Registration     string
	ArrivalReference string
	RefNr            string
	ReturnTo         string
	// The payment methods the page offers, by Stripe's names (e.g. "twint"
	// -> true). Empty: every method active in the Stripe account.
	PaymentMethodTypes map[string]bool
	Kiosk              bool
}

// methodTypes gives the payment methods of the set in a fixed order, or
// nil for none.
func methodTypes(set map[string]bool) []*string {
	var names []string
	for name, offered := range set {
		if offered {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	sort.Strings(names)
	return stripe.StringSlice(names)
}

// CheckoutSessionParams describes the checkout page of a payment. Which
// payment methods it offers is up to Flightbox (PaymentMethodTypes).
func CheckoutSessionParams(config *Config, checkout Checkout, now time.Time) *stripe.CheckoutSessionParams {
	successUrl, cancelUrl := CheckoutReturnUrls(config, checkout.ArrivalReference, checkout.ReturnTo)
	metadata := func() map[string]string {
		return map[string]string{
			"registration": checkout.Registration,
			"arrival":      checkout.ArrivalReference,
			"refNr":        checkout.RefNr,
			"external_id":  checkout.Id,
		}
	}

	params := &stripe.CheckoutSessionParams{
		LineItems: []*stripe.CheckoutSessionLineItemParams{
			{
				PriceData: &stripe.CheckoutSessionLineItemPriceDataParams{
					Currency:   stripe.String(string(stripe.CurrencyCHF)),
					UnitAmount: stripe.Int64(checkout.Amount),
					ProductData: &stripe.CheckoutSessionLineItemPriceDataProductDataParams{
						Name: stripe.String("Landetaxe"),
					},
				},
				Quantity: stripe.Int64(1),
			},
		},
		PaymentMethodTypes: methodTypes(checkout.PaymentMethodTypes),
		Mode:               stripe.String("payment"),
		SuccessURL:         stripe.String(successUrl),
		CancelURL:          stripe.String(cancelUrl),
		Params:             stripe.Params{Metadata: metadata()},
		CustomerEmail:      stripe.String(checkout.Email),
		PaymentIntentData: &stripe.CheckoutSessionPaymentIntentDataParams{
			ReceiptEmail: stripe.String(checkout.Email),
			Metadata:     metadata(),
		},
	}
	if checkout.Kiosk {
		params.ExpiresAt = stripe.Int64(now.Add(KioskSessionDuration).Unix())
	}
	return params
}

// clearTerminal ends what the card terminal, if there is one, still asks
// for: a pilot who gave up a card payment and then pays online must not be
// charged twice. Best effort, as the online payment works without it.
func clearTerminal(config *Config) {
	if setOrNot(config.TerminalId) != "set" {
		return
	}
	if _, err := reader.CancelAction(config.TerminalId, &stripe.TerminalReaderCancelActionParams{}); err != nil {
		log.Printf("could not clear the terminal: %v", err)
	}
}

func CheckoutPayment(config *Config, checkout Checkout) error {
	stripe.Key = config.StripeSecret
	id := checkout.Id

	if checkout.Kiosk {
		clearTerminal(config)
	}

	s, err := session.New(CheckoutSessionParams(config, checkout, time.Now()))
	if err != nil {
		// E.g. a payment method not active in the account. Flightbox learns
		// it at once instead of waiting for a checkout URL that never comes.
		UpdateStatus(config, context.TODO(), id, "failure")
		return fmt.Errorf("create checkout session: %w", err)
	}

	fmt.Println("Checkout Session URL:", s.URL)

	ctx := context.TODO()

	UpdateData(config, ctx, id, s.URL)
	UpdateStatus(config, ctx, id, "pending")

	return nil
}

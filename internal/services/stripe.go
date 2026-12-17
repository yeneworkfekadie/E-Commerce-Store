package services

import (
	"fmt"

	"github.com/stripe/stripe-go/v81"
	paymentintent "github.com/stripe/stripe-go/v81/paymentintent"
	"github.com/stripe/stripe-go/v81/webhook"
)

type StripeService struct {
	secretKey   string
	publishable string
	enabled     bool
}

func NewStripe(secretKey, publishable string) *StripeService {
	s := &StripeService{secretKey: secretKey, publishable: publishable, enabled: secretKey != ""}
	if s.enabled {
		stripe.Key = secretKey
	}
	return s
}

func (s *StripeService) Enabled() bool          { return s.enabled }
func (s *StripeService) PublishableKey() string { return s.publishable }

// CreatePaymentIntent creates a PaymentIntent for the given amount (cents).
func (s *StripeService) CreatePaymentIntent(amountCents int64, orderNumber, currency string) (string, error) {
	params := &stripe.PaymentIntentParams{
		Amount:   stripe.Int64(amountCents),
		Currency: stripe.String(currency),
		Metadata: map[string]string{"order_number": orderNumber},
	}
	pi, err := paymentintent.New(params)
	if err != nil {
		return "", fmt.Errorf("stripe payment intent: %w", err)
	}
	return pi.ID, nil
}

// RetrievePaymentIntent returns the payment intent status.
func (s *StripeService) RetrievePaymentIntent(id string) (*stripe.PaymentIntent, error) {
	return paymentintent.Get(id, nil)
}

// VerifyWebhook validates the Stripe-Signature header and parses the event.
func (s *StripeService) VerifyWebhook(payload []byte, sigHeader, webhookSecret string) (stripe.Event, error) {
	return webhook.ConstructEvent(payload, sigHeader, webhookSecret)
}

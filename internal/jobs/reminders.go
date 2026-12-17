package jobs

import (
	"context"
	"fmt"
	"log"
	"time"

	"ecommerce/internal/models"
	"ecommerce/internal/services"
	"ecommerce/internal/store"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const (
	reminderInterval = 30 * time.Minute
	shippingCents    = int64(999)
	freeShipMin      = int64(5000)
)

// StartCartReminders runs a background loop that emails registered users
// about carts untouched for longer than staleAfter. Runs until ctx is cancelled.
func StartCartReminders(ctx context.Context, st *store.Store, email *services.EmailService, appURL string, staleAfter time.Duration) {
	go func() {
		runCartReminders(ctx, st, email, appURL, staleAfter)
		ticker := time.NewTicker(reminderInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runCartReminders(ctx, st, email, appURL, staleAfter)
			}
		}
	}()
}

func runCartReminders(ctx context.Context, st *store.Store, email *services.EmailService, appURL string, staleAfter time.Duration) {
	carts, err := st.StaleCarts(ctx, time.Now().Add(-staleAfter))
	if err != nil {
		log.Printf("cart reminders: list stale carts: %v", err)
		return
	}
	for _, cart := range carts {
		if cart.UserID == nil {
			continue
		}
		u, err := st.UserByID(ctx, *cart.UserID)
		if err != nil || u == nil {
			continue
		}
		lines, total := cartSummary(ctx, st, cart)
		if len(lines) == 0 {
			continue
		}
		email.AbandonedCart(u.Email, lines, fmt.Sprintf("$%.2f", float64(total)/100), appURL+"/cart")
		if err := st.MarkCartReminderSent(ctx, cart.Key); err != nil {
			log.Printf("cart reminders: mark sent for %s: %v", cart.Key, err)
		}
	}
}

func cartSummary(ctx context.Context, st *store.Store, cart models.Cart) ([]string, int64) {
	ids := make([]bson.ObjectID, 0, len(cart.Items))
	for _, it := range cart.Items {
		ids = append(ids, it.ProductID)
	}
	products, err := st.ProductsByIDs(ctx, ids)
	if err != nil {
		return nil, 0
	}
	pmap := map[string]*models.Product{}
	for i := range products {
		pmap[products[i].ID.Hex()] = &products[i]
	}
	var lines []string
	var subtotal int64
	for _, it := range cart.Items {
		p := pmap[it.ProductID.Hex()]
		if p == nil {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s x%d — $%.2f", p.Name, it.Qty, float64(p.PriceCents*int64(it.Qty))/100))
		subtotal += p.PriceCents * int64(it.Qty)
	}
	if len(lines) == 0 {
		return nil, 0
	}
	if subtotal < freeShipMin {
		subtotal += shippingCents
	}
	return lines, subtotal
}

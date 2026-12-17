package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"ecommerce/internal/middleware"
	"ecommerce/internal/models"

	"github.com/gofiber/fiber/v2"
	"github.com/stripe/stripe-go/v81"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func orderNumber() string {
	b := make([]byte, 8)
	rand.Read(b)
	return "ORD-" + strings.ToUpper(hex.EncodeToString(b))[:12]
}

func (h *Handlers) CheckoutPage(c *fiber.Ctx) error {
	u := middleware.CurrentUser(c, h.store)
	if u == nil {
		return c.Redirect("/login?next=/checkout")
	}
	cv := h.cartView(c)
	h.applyCoupon(c, cv)
	if len(cv.Lines) == 0 {
		return c.Redirect("/cart")
	}
	return h.render(c, "checkout", fiber.Map{
		"CartView":  cv,
		"StripeOn":  h.stripe.Enabled(),
		"Addresses": h.accountAddresses(c, u),
	})
}

// PlaceOrder creates a pending order from the cart.
func (h *Handlers) PlaceOrder(c *fiber.Ctx) error {
	u := middleware.CurrentUser(c, h.store)
	if u == nil {
		return c.Redirect("/login?next=/checkout")
	}
	cv := h.cartView(c)
	h.applyCoupon(c, cv)
	if len(cv.Lines) == 0 {
		return c.Redirect("/cart")
	}

	var addr models.Address
	if aid := c.FormValue("address_id"); aid != "" {
		if id, err := bson.ObjectIDFromHex(aid); err == nil {
			if saved, err := h.store.AddressByID(c.Context(), id, u.ID); err == nil {
				addr = saved.ToAddress()
			}
		}
	}
	if addr.Name == "" {
		addr = models.Address{
			Name:    c.FormValue("name"),
			Line1:   c.FormValue("line1"),
			Line2:   c.FormValue("line2"),
			City:    c.FormValue("city"),
			State:   c.FormValue("state"),
			Zip:     c.FormValue("zip"),
			Country: c.FormValue("country"),
		}
	}
	if addr.Name == "" || addr.Line1 == "" || addr.City == "" || addr.Zip == "" || addr.Country == "" {
		return h.render(c, "checkout", fiber.Map{
			"CartView":  cv,
			"Error":     "Please fill in all required address fields.",
			"Address":   addr,
			"StripeOn":  h.stripe.Enabled(),
			"Addresses": h.accountAddresses(c, u),
		})
	}

	// validate stock
	for _, line := range cv.Lines {
		if line.Product.StockFor(line.Item.VariantID) < line.Item.Qty {
			name := line.Product.Name
			if line.Variant != nil {
				name += " (" + line.Variant.Label + ")"
			}
			return h.render(c, "checkout", fiber.Map{
				"CartView":  cv,
				"Error":     fmt.Sprintf("%s is out of stock.", name),
				"Address":   addr,
				"StripeOn":  h.stripe.Enabled(),
				"Addresses": h.accountAddresses(c, u),
			})
		}
	}

	num := orderNumber()
	items := make([]models.OrderItem, 0, len(cv.Lines))
	for _, line := range cv.Lines {
		img := ""
		if len(line.Product.Images) > 0 {
			img = line.Product.Images[0]
		}
		name := line.Product.Name
		var variantLabel string
		if line.Variant != nil {
			variantLabel = line.Variant.Label
			name += " (" + variantLabel + ")"
		}
		items = append(items, models.OrderItem{
			ProductID:    line.Product.ID,
			VariantID:    line.Item.VariantID,
			VariantLabel: variantLabel,
			Name:         name,
			PriceCents:   line.UnitPrice,
			Qty:          line.Item.Qty,
			Image:        img,
		})
	}
	order := &models.Order{
		OrderNumber:     num,
		UserID:          &u.ID,
		Email:           u.Email,
		Items:           items,
		Status:          models.OrderPending,
		SubtotalCents:   cv.Subtotal,
		DiscountCents:   cv.Discount,
		ShippingCents:   cv.Shipping,
		TotalCents:      cv.Total,
		CouponCode:      cv.Cart.CouponCode,
		ShippingAddress: addr,
	}
	if err := h.store.CreateOrder(c.Context(), order); err != nil {
		return c.Status(500).SendString("Could not create order")
	}

	if h.stripe.Enabled() {
		piID, err := h.stripe.CreatePaymentIntent(cv.Total, num, "usd")
		if err != nil {
			return c.Status(500).SendString("Payment setup failed: " + err.Error())
		}
		order.PaymentIntentID = piID
		h.store.UpdateOrder(c.Context(), order)
		return c.Redirect("/checkout/pay/" + num)
	}

	// No Stripe keys: complete order immediately (mock payment).
	return h.completeOrder(c, order)
}

func (h *Handlers) PaymentPage(c *fiber.Ctx) error {
	u := middleware.CurrentUser(c, h.store)
	if u == nil {
		return c.Redirect("/login?next=/checkout")
	}
	order, err := h.store.OrderByNumber(c.Context(), c.Params("number"))
	if err != nil || order.UserID == nil || *order.UserID != u.ID {
		return c.Status(404).SendString("Order not found")
	}
	if order.Paid {
		return c.Redirect("/order/" + order.OrderNumber + "?paid=1")
	}
	return h.render(c, "payment", fiber.Map{
		"Order":        order,
		"StripeKey":    h.stripe.PublishableKey(),
		"ClientSecret": h.clientSecret(c, order),
	})
}

func (h *Handlers) clientSecret(c *fiber.Ctx, order *models.Order) string {
	if order.PaymentIntentID == "" {
		return ""
	}
	pi, err := h.stripe.RetrievePaymentIntent(order.PaymentIntentID)
	if err != nil {
		return ""
	}
	return pi.ClientSecret
}

// PaymentIntentSecret returns the Stripe client_secret for the order's PaymentIntent.
func (h *Handlers) PaymentIntentSecret(c *fiber.Ctx) error {
	u := middleware.CurrentUser(c, h.store)
	if u == nil {
		return c.Status(401).JSON(fiber.Map{"error": "unauthorized"})
	}
	order, err := h.store.OrderByNumber(c.Context(), c.Params("number"))
	if err != nil || order.UserID == nil || *order.UserID != u.ID {
		return c.Status(404).JSON(fiber.Map{"error": "order not found"})
	}
	pi, err := h.stripe.RetrievePaymentIntent(order.PaymentIntentID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "payment error"})
	}
	return c.JSON(fiber.Map{"client_secret": pi.ClientSecret})
}

// PaymentReturn handles the Stripe redirect return URL.
func (h *Handlers) PaymentReturn(c *fiber.Ctx) error {
	return c.Redirect("/checkout/pay/" + c.Params("number"))
}

// ConfirmPayment is called by stripe.js after successful confirmation.
func (h *Handlers) ConfirmPayment(c *fiber.Ctx) error {
	u := middleware.CurrentUser(c, h.store)
	if u == nil {
		return c.Status(401).SendString("Unauthorized")
	}
	order, err := h.store.OrderByNumber(c.Context(), c.Params("number"))
	if err != nil || order.UserID == nil || *order.UserID != u.ID {
		return c.Status(404).SendString("Order not found")
	}
	if order.Paid {
		return c.Redirect("/order/" + order.OrderNumber)
	}
	if h.stripe.Enabled() {
		pi, err := h.stripe.RetrievePaymentIntent(order.PaymentIntentID)
		if err != nil || pi.Status != "succeeded" {
			return c.Status(402).SendString("Payment not completed")
		}
	}
	return h.completeOrder(c, order)
}

// completeOrder marks the order paid, decrements stock, clears the cart.
func (h *Handlers) completeOrder(c *fiber.Ctx, order *models.Order) error {
	if err := h.finalizePaidOrder(c.Context(), order); err != nil {
		return c.Status(409).SendString(err.Error())
	}
	// clear cart
	cart := h.cart(c)
	cart.Items = nil
	cart.CouponCode = ""
	h.store.SaveCart(c.Context(), cart)
	return c.Redirect("/order/" + order.OrderNumber + "?paid=1")
}

// finalizePaidOrder decrements stock and marks the order paid.
// Safe to call from both the checkout flow and the Stripe webhook.
func (h *Handlers) finalizePaidOrder(ctx context.Context, order *models.Order) error {
	if order.Paid {
		return nil
	}
	for _, item := range order.Items {
		var err error
		if item.VariantID != "" {
			err = h.store.DecrementVariantStock(ctx, item.ProductID, item.VariantID, item.Qty)
		} else {
			err = h.store.DecrementStock(ctx, item.ProductID, item.Qty)
		}
		if err != nil {
			h.store.UpdateOrderStatus(ctx, order.ID, models.OrderCancelled)
			return fmt.Errorf("an item in your order is no longer available")
		}
	}
	order.Status = models.OrderPaid
	order.Paid = true
	if err := h.store.UpdateOrder(ctx, order); err != nil {
		return fmt.Errorf("could not finalize order")
	}
	h.sendOrderConfirmation(order)
	return nil
}

func (h *Handlers) sendOrderConfirmation(order *models.Order) {
	items := make([]string, 0, len(order.Items))
	for _, it := range order.Items {
		items = append(items, fmt.Sprintf("%d x %s — %s", it.Qty, it.Name, money(it.PriceCents*int64(it.Qty))))
	}
	h.email.OrderConfirmation(order.Email, order.OrderNumber, items, money(order.TotalCents))
}

// StripeWebhook handles Stripe webhook events (payment_intent.succeeded).
func (h *Handlers) StripeWebhook(c *fiber.Ctx) error {
	if !h.stripe.Enabled() || h.cfg.StripeWebhookSecret == "" {
		return c.Status(fiber.StatusNotFound).SendString("not found")
	}
	payload := c.Body()
	sig := c.Get("Stripe-Signature")
	event, err := h.stripe.VerifyWebhook(payload, sig, h.cfg.StripeWebhookSecret)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).SendString("invalid signature")
	}
	if event.Type != "payment_intent.succeeded" {
		return c.SendStatus(fiber.StatusOK)
	}
	var pi stripe.PaymentIntent
	if err := json.Unmarshal(event.Data.Raw, &pi); err != nil {
		return c.Status(fiber.StatusBadRequest).SendString("bad payload")
	}
	order, err := h.store.OrderByPaymentIntent(c.Context(), pi.ID)
	if err != nil {
		// order may not exist yet — acknowledge so Stripe doesn't retry forever
		return c.SendStatus(fiber.StatusOK)
	}
	if err := h.finalizePaidOrder(c.Context(), order); err != nil {
		log.Printf("webhook finalize order %s: %v", order.OrderNumber, err)
	}
	return c.SendStatus(fiber.StatusOK)
}

func (h *Handlers) OrderDetail(c *fiber.Ctx) error {
	u := middleware.CurrentUser(c, h.store)
	order, err := h.store.OrderByNumber(c.Context(), c.Params("number"))
	if err != nil {
		return c.Status(404).SendString("Order not found")
	}
	isOwner := u != nil && order.UserID != nil && *order.UserID == u.ID
	isAdmin := u != nil && u.Role == models.RoleAdmin
	if !isOwner && !isAdmin {
		return c.Status(403).SendString("Forbidden")
	}
	return h.render(c, "order", fiber.Map{
		"Order": order,
		"Paid":  c.Query("paid") == "1",
	})
}

// ---------- Admin order management ----------

func (h *Handlers) AdminUpdateOrderStatus(c *fiber.Ctx) error {
	id, err := bson.ObjectIDFromHex(c.Params("id"))
	if err != nil {
		return c.Status(400).SendString("Bad id")
	}
	status := c.FormValue("status")
	valid := map[string]bool{
		models.OrderPending: true, models.OrderPaid: true, models.OrderShipped: true,
		models.OrderDelivered: true, models.OrderCancelled: true,
	}
	if !valid[status] {
		return c.Status(400).SendString("Invalid status")
	}
	order, err := h.store.OrderByID(c.Context(), id)
	if err != nil {
		return c.Status(404).SendString("Order not found")
	}
	// restore stock when cancelling a paid order
	if status == models.OrderCancelled && order.Paid && order.Status != models.OrderCancelled {
		for _, item := range order.Items {
			if item.VariantID != "" {
				h.store.RestoreVariantStock(c.Context(), item.ProductID, item.VariantID, item.Qty)
			} else {
				h.store.RestoreStock(c.Context(), item.ProductID, item.Qty)
			}
		}
	}
	if err := h.store.UpdateOrderStatus(c.Context(), id, status); err != nil {
		return c.Status(500).SendString("Update failed")
	}
	if status == models.OrderShipped || status == models.OrderDelivered {
		h.email.OrderStatusNotification(order.Email, order.OrderNumber, status)
	}
	return c.Redirect("/admin/orders")
}

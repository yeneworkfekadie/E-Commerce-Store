package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	"ecommerce/internal/middleware"
	"ecommerce/internal/models"

	"github.com/gofiber/fiber/v2"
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
		"CartView": cv,
		"StripeOn": h.stripe.Enabled(),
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

	addr := models.Address{
		Name:    c.FormValue("name"),
		Line1:   c.FormValue("line1"),
		Line2:   c.FormValue("line2"),
		City:    c.FormValue("city"),
		State:   c.FormValue("state"),
		Zip:     c.FormValue("zip"),
		Country: c.FormValue("country"),
	}
	if addr.Name == "" || addr.Line1 == "" || addr.City == "" || addr.Zip == "" || addr.Country == "" {
		return h.render(c, "checkout", fiber.Map{
			"CartView": cv,
			"Error":    "Please fill in all required address fields.",
			"Address":  addr,
			"StripeOn": h.stripe.Enabled(),
		})
	}

	// validate stock
	for _, line := range cv.Lines {
		if line.Product.Stock < line.Item.Qty {
			return h.render(c, "checkout", fiber.Map{
				"CartView": cv,
				"Error":    fmt.Sprintf("%s is out of stock.", line.Product.Name),
				"Address":  addr,
				"StripeOn": h.stripe.Enabled(),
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
		items = append(items, models.OrderItem{
			ProductID:  line.Product.ID,
			Name:       line.Product.Name,
			PriceCents: line.Product.PriceCents,
			Qty:        line.Item.Qty,
			Image:      img,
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
	// decrement stock; if it fails, cancel order
	for _, item := range order.Items {
		if err := h.store.DecrementStock(c.Context(), item.ProductID, item.Qty); err != nil {
			h.store.UpdateOrderStatus(c.Context(), order.ID, models.OrderCancelled)
			return c.Status(409).SendString("An item in your order is no longer available. Please review your cart.")
		}
	}
	order.Status = models.OrderPaid
	order.Paid = true
	if err := h.store.UpdateOrder(c.Context(), order); err != nil {
		return c.Status(500).SendString("Could not finalize order")
	}
	// clear cart
	cart := h.cart(c)
	cart.Items = nil
	cart.CouponCode = ""
	h.store.SaveCart(c.Context(), cart)
	return c.Redirect("/order/" + order.OrderNumber + "?paid=1")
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
			h.store.RestoreStock(c.Context(), item.ProductID, item.Qty)
		}
	}
	if err := h.store.UpdateOrderStatus(c.Context(), id, status); err != nil {
		return c.Status(500).SendString("Update failed")
	}
	return c.Redirect("/admin/orders")
}

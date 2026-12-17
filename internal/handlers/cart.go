package handlers

import (
	"strconv"

	"ecommerce/internal/middleware"
	"ecommerce/internal/models"

	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func (h *Handlers) CartPage(c *fiber.Ctx) error {
	cv := h.cartView(c)
	h.applyCoupon(c, cv)
	return h.render(c, "cart", fiber.Map{"CartView": cv})
}

func (h *Handlers) cartFragment(c *fiber.Ctx) error {
	cv := h.cartView(c)
	h.applyCoupon(c, cv)
	return h.renderFragment(c, "cart-page", fiber.Map{
		"CartView":  cv,
		"CartCount": h.cartCount(c),
	})
}

func (h *Handlers) AddToCart(c *fiber.Ctx) error {
	pid, err := bson.ObjectIDFromHex(c.FormValue("product_id"))
	if err != nil {
		return c.Status(400).SendString("Bad product id")
	}
	qty, _ := strconv.Atoi(c.FormValue("qty", "1"))
	if qty < 1 {
		qty = 1
	}
	if qty > 99 {
		qty = 99
	}
	variantID := c.FormValue("variant_id")
	p, err := h.store.ProductByID(c.Context(), pid)
	if err != nil || p.StockFor(variantID) < qty {
		return c.Status(400).SendString("Product unavailable")
	}

	cart := h.cart(c)
	found := false
	for i := range cart.Items {
		if cart.Items[i].ProductID == pid && cart.Items[i].VariantID == variantID {
			cart.Items[i].Qty += qty
			if cart.Items[i].Qty > p.StockFor(variantID) {
				cart.Items[i].Qty = p.StockFor(variantID)
			}
			found = true
			break
		}
	}
	if !found {
		cart.Items = append(cart.Items, models.CartItem{ProductID: pid, VariantID: variantID, Qty: qty})
	}
	if err := h.store.SaveCart(c.Context(), cart); err != nil {
		return c.Status(500).SendString("Could not update cart")
	}

	if middleware.IsHTMX(c) {
		return h.cartFragment(c)
	}
	return c.Redirect("/cart")
}

func (h *Handlers) UpdateCartItem(c *fiber.Ctx) error {
	pid, err := bson.ObjectIDFromHex(c.Params("product_id"))
	if err != nil {
		return c.Status(400).SendString("Bad product id")
	}
	qty, _ := strconv.Atoi(c.FormValue("qty"))
	variantID := c.FormValue("variant_id")
	cart := h.cart(c)
	for i := range cart.Items {
		if cart.Items[i].ProductID == pid && cart.Items[i].VariantID == variantID {
			if qty <= 0 {
				cart.Items = append(cart.Items[:i], cart.Items[i+1:]...)
			} else {
				cart.Items[i].Qty = qty
			}
			break
		}
	}
	h.store.SaveCart(c.Context(), cart)
	if middleware.IsHTMX(c) {
		return h.cartFragment(c)
	}
	return c.Redirect("/cart")
}

func (h *Handlers) RemoveCartItem(c *fiber.Ctx) error {
	pid, err := bson.ObjectIDFromHex(c.Params("product_id"))
	if err != nil {
		return c.Status(400).SendString("Bad product id")
	}
	variantID := c.FormValue("variant_id")
	cart := h.cart(c)
	for i := range cart.Items {
		if cart.Items[i].ProductID == pid && cart.Items[i].VariantID == variantID {
			cart.Items = append(cart.Items[:i], cart.Items[i+1:]...)
			break
		}
	}
	h.store.SaveCart(c.Context(), cart)
	if middleware.IsHTMX(c) {
		return h.cartFragment(c)
	}
	return c.Redirect("/cart")
}

func (h *Handlers) ClearCart(c *fiber.Ctx) error {
	cart := h.cart(c)
	cart.Items = []models.CartItem{}
	cart.CouponCode = ""
	h.store.SaveCart(c.Context(), cart)
	if middleware.IsHTMX(c) {
		return h.cartFragment(c)
	}
	return c.Redirect("/cart")
}

func (h *Handlers) ApplyCoupon(c *fiber.Ctx) error {
	code := c.FormValue("coupon")
	cart := h.cart(c)
	cart.CouponCode = code
	h.store.SaveCart(c.Context(), cart)
	if middleware.IsHTMX(c) {
		return h.cartFragment(c)
	}
	return c.Redirect("/cart")
}

package handlers

import (
	"ecommerce/internal/middleware"
	"ecommerce/internal/models"

	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func (h *Handlers) WishlistPage(c *fiber.Ctx) error {
	u := middleware.CurrentUser(c, h.store)
	if u == nil {
		return c.Redirect("/login?next=/wishlist")
	}
	var products []models.Product
	if w, err := h.store.WishlistByUser(c.Context(), u.ID); err == nil && len(w.ProductIDs) > 0 {
		products, _ = h.store.ProductsByIDs(c.Context(), w.ProductIDs)
	}
	return h.render(c, "wishlist", fiber.Map{"Products": products})
}

func (h *Handlers) ToggleWishlist(c *fiber.Ctx) error {
	u := middleware.CurrentUser(c, h.store)
	if u == nil {
		if middleware.IsHTMX(c) {
			return c.Redirect("/login?next=" + c.OriginalURL())
		}
		return c.Redirect("/login?next=" + c.OriginalURL())
	}
	pid, err := bson.ObjectIDFromHex(c.FormValue("product_id"))
	if err != nil {
		return c.Status(400).SendString("Bad product id")
	}
	w, err := h.store.WishlistByUser(c.Context(), u.ID)
	if err != nil {
		w = &models.Wishlist{UserID: u.ID, ProductIDs: []bson.ObjectID{}}
	}
	found := false
	for i, id := range w.ProductIDs {
		if id == pid {
			w.ProductIDs = append(w.ProductIDs[:i], w.ProductIDs[i+1:]...)
			found = true
			break
		}
	}
	if !found {
		w.ProductIDs = append(w.ProductIDs, pid)
	}
	h.store.SaveWishlist(c.Context(), w)

	if middleware.IsHTMX(c) {
		inList := !found
		return h.renderFragment(c, "wishlist-btn", fiber.Map{
			"ProductID":   pid.Hex(),
			"InWishlist":  inList,
			"ProductSlug": c.FormValue("slug"),
		})
	}
	return c.Redirect(c.FormValue("redirect", "/products"))
}

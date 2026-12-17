package handlers

import (
	"strings"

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

// ---------- Saved addresses ----------

func (h *Handlers) accountAddresses(c *fiber.Ctx, u *models.User) []models.SavedAddress {
	addrs, _ := h.store.AddressesByUser(c.Context(), u.ID)
	return addrs
}

func (h *Handlers) AddAddress(c *fiber.Ctx) error {
	u := middleware.CurrentUser(c, h.store)
	if u == nil {
		return c.Redirect("/login?next=/account")
	}
	a := &models.SavedAddress{
		UserID:  u.ID,
		Label:   strings.TrimSpace(c.FormValue("label")),
		Name:    strings.TrimSpace(c.FormValue("name")),
		Line1:   strings.TrimSpace(c.FormValue("line1")),
		Line2:   strings.TrimSpace(c.FormValue("line2")),
		City:    strings.TrimSpace(c.FormValue("city")),
		State:   strings.TrimSpace(c.FormValue("state")),
		Zip:     strings.TrimSpace(c.FormValue("zip")),
		Country: strings.TrimSpace(c.FormValue("country")),
	}
	if a.Label == "" {
		a.Label = "Address"
	}
	a.IsDefault = c.FormValue("is_default") == "on" || c.FormValue("is_default") == "true"
	if a.Name == "" || a.Line1 == "" || a.City == "" || a.Zip == "" || a.Country == "" {
		return c.Redirect("/account#addresses")
	}
	if err := h.store.CreateAddress(c.Context(), a); err != nil {
		return c.Status(500).SendString("Could not save address")
	}
	return c.Redirect("/account#addresses")
}

func (h *Handlers) DeleteAddress(c *fiber.Ctx) error {
	u := middleware.CurrentUser(c, h.store)
	if u == nil {
		return c.Redirect("/login?next=/account")
	}
	id, err := bson.ObjectIDFromHex(c.Params("id"))
	if err != nil {
		return c.Status(400).SendString("Bad id")
	}
	h.store.DeleteAddress(c.Context(), id, u.ID)
	return c.Redirect("/account#addresses")
}

func (h *Handlers) SetDefaultAddress(c *fiber.Ctx) error {
	u := middleware.CurrentUser(c, h.store)
	if u == nil {
		return c.Redirect("/login?next=/account")
	}
	id, err := bson.ObjectIDFromHex(c.Params("id"))
	if err != nil {
		return c.Status(400).SendString("Bad id")
	}
	h.store.SetDefaultAddress(c.Context(), id, u.ID)
	return c.Redirect("/account#addresses")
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

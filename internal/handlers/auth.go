package handlers

import (
	"strings"

	"ecommerce/internal/middleware"
	"ecommerce/internal/models"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/session"
	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/bcrypt"
)

func (h *Handlers) RegisterPage(c *fiber.Ctx) error {
	return h.render(c, "register", fiber.Map{"Next": c.Query("next", "/account")})
}

func (h *Handlers) Register(c *fiber.Ctx) error {
	name := strings.TrimSpace(c.FormValue("name"))
	email := strings.ToLower(strings.TrimSpace(c.FormValue("email")))
	password := c.FormValue("password")
	next := c.FormValue("next", "/account")

	if name == "" || email == "" || len(password) < 8 {
		return h.render(c, "register", fiber.Map{
			"Error": "Name, email and a password of at least 8 characters are required.",
			"Name":  name, "Email": email, "Next": next,
		})
	}
	if _, err := h.store.UserByEmail(c.Context(), email); err == nil {
		return h.render(c, "register", fiber.Map{
			"Error": "An account with that email already exists.",
			"Name":  name, "Email": email, "Next": next,
		})
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return c.Status(500).SendString("Server error")
	}
	u := &models.User{Name: name, Email: email, PasswordHash: string(hash), Role: models.RoleCustomer}
	if err := h.store.CreateUser(c.Context(), u); err != nil {
		return c.Status(500).SendString("Could not create account")
	}

	// log in + merge anonymous cart
	sess := c.Locals("session").(*session.Session)
	sess.Set("user_id", u.ID.Hex())
	h.mergeCart(c, u.ID)
	return c.Redirect(next)
}

func (h *Handlers) LoginPage(c *fiber.Ctx) error {
	return h.render(c, "login", fiber.Map{"Next": c.Query("next", "/account")})
}

func (h *Handlers) Login(c *fiber.Ctx) error {
	email := strings.ToLower(strings.TrimSpace(c.FormValue("email")))
	password := c.FormValue("password")
	next := c.FormValue("next", "/account")

	u, err := h.store.UserByEmail(c.Context(), email)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return h.render(c, "login", fiber.Map{
			"Error": "Invalid email or password.",
			"Email": email, "Next": next,
		})
	}
	sess := c.Locals("session").(*session.Session)
	if err := sess.Regenerate(); err != nil {
		return c.Status(500).SendString("Server error")
	}
	sess.Set("user_id", u.ID.Hex())
	h.mergeCart(c, u.ID)
	return c.Redirect(next)
}

func (h *Handlers) Logout(c *fiber.Ctx) error {
	sess := c.Locals("session").(*session.Session)
	sess.Destroy()
	return c.Redirect("/")
}

// mergeCart merges the anonymous cart into the user's cart after login.
func (h *Handlers) mergeCart(c *fiber.Ctx, userID bson.ObjectID) {
	anonKey := c.Cookies("cart_key")
	if anonKey == "" {
		return
	}
	userKey := "user:" + userID.Hex()
	if err := h.store.MergeCart(c.Context(), anonKey, userKey, &userID); err != nil {
		return
	}
	// point cart_key cookie at the user cart and drop the anonymous cart
	c.Cookie(&fiber.Cookie{Name: "cart_key", Value: userKey, Path: "/", MaxAge: 30 * 24 * 3600, HTTPOnly: true, SameSite: "Lax"})
	h.store.DeleteCart(c.Context(), anonKey)
}

func (h *Handlers) AccountPage(c *fiber.Ctx) error {
	u := middleware.CurrentUser(c, h.store)
	orders, err := h.store.OrdersByUser(c.Context(), u.ID)
	if err != nil {
		orders = nil
	}
	return h.render(c, "account", fiber.Map{"Orders": orders, "Addresses": h.accountAddresses(c, u)})
}

func (h *Handlers) UpdateAccount(c *fiber.Ctx) error {
	u := middleware.CurrentUser(c, h.store)
	name := strings.TrimSpace(c.FormValue("name"))
	current := c.FormValue("current_password")
	newPass := c.FormValue("new_password")

	if name != "" {
		u.Name = name
	}
	msg := "Profile updated."
	if newPass != "" {
		if len(newPass) < 8 {
			return h.renderAccountError(c, u, "New password must be at least 8 characters.")
		}
		if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(current)) != nil {
			return h.renderAccountError(c, u, "Current password is incorrect.")
		}
		hash, _ := bcrypt.GenerateFromPassword([]byte(newPass), bcrypt.DefaultCost)
		u.PasswordHash = string(hash)
		msg = "Profile and password updated."
	}
	if err := h.store.UpdateUser(c.Context(), u); err != nil {
		return c.Status(500).SendString("Could not update profile")
	}
	orders, _ := h.store.OrdersByUser(c.Context(), u.ID)
	return h.render(c, "account", fiber.Map{"Orders": orders, "Success": msg, "Addresses": h.accountAddresses(c, u)})
}

func (h *Handlers) renderAccountError(c *fiber.Ctx, u *models.User, msg string) error {
	orders, _ := h.store.OrdersByUser(c.Context(), u.ID)
	return h.render(c, "account", fiber.Map{"Orders": orders, "Error": msg, "Addresses": h.accountAddresses(c, u)})
}

package middleware

import (
	"ecommerce/internal/models"
	"ecommerce/internal/store"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/session"
	"go.mongodb.org/mongo-driver/v2/bson"
)

const LocalsUser = "user"
const LocalsCartCount = "cart_count"

func getSession(c *fiber.Ctx) *session.Session {
	if s, ok := c.Locals("session").(*session.Session); ok {
		return s
	}
	return nil
}

// CurrentUser returns the logged-in user or nil.
func CurrentUser(c *fiber.Ctx, st *store.Store) *models.User {
	sess := getSession(c)
	if sess == nil {
		return nil
	}
	uid, ok := sess.Get("user_id").(string)
	if !ok || uid == "" {
		return nil
	}
	id, err := bson.ObjectIDFromHex(uid)
	if err != nil {
		return nil
	}
	u, err := st.UserByID(c.Context(), id)
	if err != nil {
		return nil
	}
	return u
}

func RequireAuth(st *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if CurrentUser(c, st) == nil {
			if c.Get("HX-Request") == "true" {
				return c.SendStatus(fiber.StatusUnauthorized)
			}
			return c.Redirect("/login?next=" + c.OriginalURL())
		}
		return c.Next()
	}
}

func RequireAdmin(st *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		u := CurrentUser(c, st)
		if u == nil || u.Role != models.RoleAdmin {
			return c.Status(fiber.StatusForbidden).SendString("Forbidden")
		}
		return c.Next()
	}
}

func IsHTMX(c *fiber.Ctx) bool {
	return c.Get("HX-Request") == "true"
}

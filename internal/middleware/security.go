package middleware

import (
	"strings"

	"github.com/gofiber/fiber/v2"
)

// SecurityHeaders adds baseline security headers to every response.
func SecurityHeaders() fiber.Handler {
	return func(c *fiber.Ctx) error {
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("X-Frame-Options", "DENY")
		c.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		c.Set("Content-Security-Policy",
			"default-src 'self'; "+
				"img-src 'self' data: https:; "+
				"script-src 'self' 'unsafe-inline' https://js.stripe.com https://unpkg.com; "+
				"style-src 'self' 'unsafe-inline'; "+
				"frame-src https://js.stripe.com https://hooks.stripe.com; "+
				"connect-src 'self' https://api.stripe.com")
		return c.Next()
	}
}

// OriginCheck provides CSRF protection for state-changing requests by
// requiring the Origin (or Referer) host to match the request host.
// Safe methods (GET/HEAD/OPTIONS) are always allowed.
func OriginCheck() fiber.Handler {
	return func(c *fiber.Ctx) error {
		method := c.Method()
		if method == fiber.MethodGet || method == fiber.MethodHead || method == fiber.MethodOptions {
			return c.Next()
		}
		origin := c.Get("Origin")
		if origin == "" {
			origin = c.Get("Referer")
		}
		if origin == "" {
			// no origin info — allow non-browser clients (curl, webhooks)
			return c.Next()
		}
		// extract host from origin URL (strip scheme)
		host := origin
		if i := strings.Index(host, "://"); i >= 0 {
			host = host[i+3:]
		}
		if i := strings.IndexAny(host, "/"); i >= 0 {
			host = host[:i]
		}
		if !strings.EqualFold(host, c.Hostname()) {
			return c.Status(fiber.StatusForbidden).SendString("Forbidden: cross-origin request")
		}
		return c.Next()
	}
}

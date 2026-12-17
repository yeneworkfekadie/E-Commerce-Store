package middleware

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func testApp() *fiber.App {
	app := fiber.New()
	app.Use(OriginCheck())
	app.Post("/submit", func(c *fiber.Ctx) error { return c.SendString("ok") })
	app.Get("/page", func(c *fiber.Ctx) error { return c.SendString("ok") })
	return app
}

func TestOriginCheck(t *testing.T) {
	app := testApp()

	// same-origin POST allowed
	req := httptest.NewRequest("POST", "/submit", nil)
	req.Header.Set("Origin", "http://example.com")
	req.Host = "example.com"
	resp, err := app.Test(req)
	if err != nil || resp.StatusCode != 200 {
		t.Errorf("same-origin POST: got %v, err %v", resp.StatusCode, err)
	}

	// cross-origin POST blocked
	req = httptest.NewRequest("POST", "/submit", nil)
	req.Header.Set("Origin", "http://evil.com")
	req.Host = "example.com"
	resp, err = app.Test(req)
	if err != nil || resp.StatusCode != 403 {
		t.Errorf("cross-origin POST: got %v, err %v", resp.StatusCode, err)
	}

	// GET always allowed
	req = httptest.NewRequest("GET", "/page", nil)
	req.Header.Set("Origin", "http://evil.com")
	req.Host = "example.com"
	resp, err = app.Test(req)
	if err != nil || resp.StatusCode != 200 {
		t.Errorf("GET with foreign origin: got %v, err %v", resp.StatusCode, err)
	}

	// POST without Origin allowed (non-browser clients)
	req = httptest.NewRequest("POST", "/submit", nil)
	req.Host = "example.com"
	resp, err = app.Test(req)
	if err != nil || resp.StatusCode != 200 {
		t.Errorf("POST without origin: got %v, err %v", resp.StatusCode, err)
	}
}

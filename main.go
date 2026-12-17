package main

import (
	"context"
	"fmt"
	"html/template"
	"log"
	"os"
	"strings"
	"time"

	"ecommerce/internal/config"
	"ecommerce/internal/db"
	"ecommerce/internal/handlers"
	"ecommerce/internal/jobs"
	"ecommerce/internal/middleware"
	"ecommerce/internal/models"
	"ecommerce/internal/services"
	"ecommerce/internal/store"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/fiber/v2/middleware/session"
	storage "github.com/gofiber/storage/memory"
	redisstorage "github.com/gofiber/storage/redis"
)

func main() {
	// load .env if present (simple parser, no dependency)
	loadDotEnv(".env")
	cfg := config.Load()

	d, err := db.Connect(cfg)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		d.Close(ctx)
	}()

	st := store.New(d)
	stripeSvc := services.NewStripe(cfg.StripeSecretKey, cfg.StripePublishable)
	emailSvc := services.NewEmail(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUser, cfg.SMTPPass, cfg.MailFrom)

	tmpl := template.Must(template.New("").Funcs(template.FuncMap{
		"money":   func(c int64) string { return fmt.Sprintf("$%.2f", float64(c)/100) },
		"stars":   starsFmt,
		"timeago": timeAgoFmt,
		"add":     func(a, b int) int { return a + b },
		"sub":     func(a, b int) int { return a - b },
		"seq": func(n int) []int {
			s := make([]int, n)
			for i := range s {
				s[i] = i + 1
			}
			return s
		},
		"dollars": func(c int64) string { return fmt.Sprintf("%.2f", float64(c)/100) },
		"mul":     func(a int64, b int) int64 { return a * int64(b) },
		"variantprice": func(p *models.Product, v models.Variant) int64 {
			return p.PriceFor(v.ID)
		},
		"div": func(a, b int64) float64 {
			if b == 0 {
				return 0
			}
			return float64(a) / float64(b)
		},
		"pagetitle": func(s string) string {
			s = strings.ReplaceAll(s, "_", " ")
			return strings.ToUpper(s[:1]) + s[1:]
		},
		"now":  func() int { return time.Now().Year() },
		"list": func(items ...string) []string { return items },
		"ostep": func(s string) int {
			switch s {
			case "pending":
				return 0
			case "paid":
				return 1
			case "shipped":
				return 2
			case "delivered":
				return 3
			default:
				return -1 // cancelled etc.
			}
		},
		"pimg": func(p *models.Product) string {
			if len(p.Images) > 0 && p.Images[0] != "" {
				return p.Images[0]
			}
			return "https://picsum.photos/seed/product-" + p.Slug + "/800/600"
		},
	}).ParseFS(os.DirFS("web/templates"), "*.html", "admin/*.html"))

	if err := seed(st); err != nil {
		log.Printf("seed: %v", err)
	}

	h := handlers.New(st, stripeSvc, emailSvc, cfg, tmpl)

	jobs.StartCartReminders(context.Background(), st, emailSvc, cfg.AppURL,
		time.Duration(cfg.CartReminderHours)*time.Hour)

	app := fiber.New(fiber.Config{
		BodyLimit: 4 * 1024 * 1024,
	})
	app.Use(recover.New(recover.Config{EnableStackTrace: true}))
	app.Use(middleware.SecurityHeaders())
	app.Use(middleware.OriginCheck())
	app.Use(logger.New(logger.Config{Format: "${status} ${method} ${path} ${latency}\n"}))
	// ensure upload dir exists and serve it
	if err := os.MkdirAll(cfg.UploadDir, 0o755); err != nil {
		log.Fatalf("upload dir: %v", err)
	}
	app.Static("/static", "web/static", fiber.Static{MaxAge: 3600})
	app.Static("/uploads", cfg.UploadDir, fiber.Static{MaxAge: 86400})

	var sessStorage fiber.Storage
	if cfg.RedisURL != "" {
		sessStorage = redisstorage.New(redisstorage.Config{URL: cfg.RedisURL})
		log.Printf("sessions: redis (%s)", cfg.RedisURL)
	} else {
		sessStorage = storage.New()
		log.Printf("sessions: in-memory (set REDIS_URL for production)")
	}
	sessStore := session.New(session.Config{
		Expiration:     7 * 24 * time.Hour,
		Storage:        sessStorage,
		KeyLookup:      "cookie:session_id",
		CookieHTTPOnly: true,
		CookieSameSite: "Lax",
	})
	app.Use(func(c *fiber.Ctx) error {
		sess, err := sessStore.Get(c)
		if err != nil {
			return err
		}
		c.Locals("session", sess)
		defer func() {
			if err := sess.Save(); err != nil {
				log.Printf("session save error: %v", err)
			}
		}()
		return c.Next()
	})

	mwUser := middleware.RequireAuth(st)
	mwAdmin := middleware.RequireAdmin(st)

	authLimiter := limiter.New(limiter.Config{
		Max:        10,
		Expiration: time.Minute,
		LimitReached: func(c *fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).SendString("Too many attempts — please try again in a minute.")
		},
	})

	// Storefront
	app.Get("/", h.Home)
	app.Get("/products", h.ProductList)
	app.Get("/products/:slug", h.ProductDetail)
	app.Post("/products/:slug/reviews", mwUser, h.AddReview)
	app.Post("/products/:slug/questions", mwUser, h.AddQuestion)
	app.Post("/reviews/:id/delete", mwUser, h.DeleteReview)

	// Cart
	app.Get("/cart", h.CartPage)
	app.Post("/cart/add", h.AddToCart)
	app.Post("/cart/item/:product_id", h.UpdateCartItem)
	app.Post("/cart/item/:product_id/remove", h.RemoveCartItem)
	app.Post("/cart/clear", h.ClearCart)
	app.Post("/cart/coupon", h.ApplyCoupon)

	// Auth
	app.Get("/register", h.RegisterPage)
	app.Post("/register", authLimiter, h.Register)
	app.Get("/login", h.LoginPage)
	app.Post("/login", authLimiter, h.Login)
	app.Post("/logout", h.Logout)

	// Checkout
	app.Get("/checkout", mwUser, h.CheckoutPage)
	app.Post("/checkout", mwUser, h.PlaceOrder)
	app.Get("/checkout/pay/:number", mwUser, h.PaymentPage)
	app.Get("/checkout/pay/:number/return", mwUser, h.PaymentReturn)
	app.Post("/checkout/pay/:number/intent", mwUser, h.PaymentIntentSecret)
	app.Post("/checkout/pay/:number/confirm", mwUser, h.ConfirmPayment)
	app.Post("/webhooks/stripe", h.StripeWebhook)
	app.Get("/order/:number", h.OrderDetail)

	// Account
	app.Get("/account", mwUser, h.AccountPage)
	app.Post("/account", mwUser, h.UpdateAccount)
	app.Get("/wishlist", mwUser, h.WishlistPage)
	app.Post("/wishlist/toggle", mwUser, h.ToggleWishlist)
	app.Post("/account/addresses", mwUser, h.AddAddress)
	app.Post("/account/addresses/:id/delete", mwUser, h.DeleteAddress)
	app.Post("/account/addresses/:id/default", mwUser, h.SetDefaultAddress)

	// Admin
	adm := app.Group("/admin", mwAdmin)
	adm.Get("/", h.AdminDashboard)
	adm.Get("/products", h.AdminProducts)
	adm.Get("/products/new", h.AdminProductForm)
	adm.Post("/products/new", h.AdminSaveProduct)
	adm.Get("/products/:id/edit", h.AdminProductForm)
	adm.Post("/products/:id", h.AdminSaveProduct)
	adm.Post("/products/:id/delete", h.AdminDeleteProduct)
	adm.Get("/categories", h.AdminCategories)
	adm.Post("/categories", h.AdminSaveCategory)
	adm.Post("/categories/:id", h.AdminSaveCategory)
	adm.Post("/categories/:id/delete", h.AdminDeleteCategory)
	adm.Get("/orders", h.AdminOrders)
	adm.Get("/orders/export", h.AdminOrdersCSV)
	adm.Get("/orders/:id", h.AdminOrderDetail)
	adm.Post("/orders/:id/status", h.AdminUpdateOrderStatus)
	adm.Get("/users", h.AdminUsers)
	adm.Post("/users/:id/role", h.AdminToggleRole)
	adm.Get("/coupons", h.AdminCoupons)
	adm.Post("/coupons", h.AdminSaveCoupon)
	adm.Post("/coupons/:id", h.AdminSaveCoupon)
	adm.Post("/coupons/:id/delete", h.AdminDeleteCoupon)
	adm.Get("/reviews", h.AdminReviews)
	adm.Post("/reviews/:id/delete", h.AdminDeleteReview)
	adm.Get("/questions", h.AdminQuestions)
	adm.Post("/questions/:id/answer", h.AdminAnswerQuestion)
	adm.Post("/questions/:id/delete", h.AdminDeleteQuestion)

	// 404
	app.Use(func(c *fiber.Ctx) error {
		c.Status(404)
		return h.RenderPage(c, "error404", nil)
	})

	addr := ":" + cfg.Port
	fmt.Printf("E-commerce store running at http://localhost%s\n", addr)
	log.Fatal(app.Listen(addr))
}

func starsFmt(avg float64) string {
	n := int(avg + 0.5)
	if n < 0 {
		n = 0
	}
	if n > 5 {
		n = 5
	}
	return strings.Repeat("★", n) + strings.Repeat("☆", 5-n)
}

func timeAgoFmt(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	default:
		return t.Format("Jan 2, 2006")
	}
}

func loadDotEnv(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
		if os.Getenv(key) == "" {
			os.Setenv(key, val)
		}
	}
}

package handlers

import (
	"bytes"
	"fmt"
	"html/template"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"ecommerce/internal/config"
	"ecommerce/internal/middleware"
	"ecommerce/internal/models"
	"ecommerce/internal/services"
	"ecommerce/internal/store"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type Handlers struct {
	store  *store.Store
	stripe *services.StripeService
	email  *services.EmailService
	cfg    config.Config
	tmpl   *template.Template
}

func New(st *store.Store, stripe *services.StripeService, email *services.EmailService, cfg config.Config, tmpl *template.Template) *Handlers {
	return &Handlers{store: st, stripe: stripe, email: email, cfg: cfg, tmpl: tmpl}
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteRune('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func money(cents int64) string {
	return fmt.Sprintf("$%.2f", float64(cents)/100)
}

func stars(avg float64) string {
	n := int(math.Round(avg))
	if n < 0 {
		n = 0
	}
	if n > 5 {
		n = 5
	}
	return strings.Repeat("★", n) + strings.Repeat("☆", 5-n)
}

func timeAgo(t time.Time) string {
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

func imgURL(seed string) string {
	return "https://picsum.photos/seed/" + url.PathEscape(seed) + "/600/400"
}

// RenderPage renders a full page template; exported for use by main.go (404 handler).
func (h *Handlers) RenderPage(c *fiber.Ctx, page string, data fiber.Map) error {
	return h.render(c, page, data)
}

func (h *Handlers) render(c *fiber.Ctx, page string, data fiber.Map) error {
	d := fiber.Map{
		"Page":       page,
		"User":       middleware.CurrentUser(c, h.store),
		"CartCount":  h.cartCount(c),
		"Categories": h.categories(c),
		"StripeKey":  h.stripe.PublishableKey(),
		"StripeOn":   h.stripe.Enabled(),
		"Path":       c.Path(),
		"Query":      c.Queries(),
	}
	for k, v := range data {
		d[k] = v
	}
	// two-pass render: content block first, then inject into base layout
	var buf bytes.Buffer
	if err := h.tmpl.ExecuteTemplate(&buf, "content-"+page, d); err != nil {
		return c.Status(500).SendString("Template error: " + err.Error())
	}
	d["ContentHTML"] = template.HTML(buf.String())
	c.Set("Content-Type", "text/html; charset=utf-8")
	return h.tmpl.ExecuteTemplate(c.Response().BodyWriter(), "base", d)
}

func (h *Handlers) renderFragment(c *fiber.Ctx, name string, data fiber.Map) error {
	c.Set("Content-Type", "text/html; charset=utf-8")
	return h.tmpl.ExecuteTemplate(c.Response().BodyWriter(), name, data)
}

func (h *Handlers) categories(c *fiber.Ctx) []models.Category {
	cats, err := h.store.Categories(c.Context())
	if err != nil {
		return nil
	}
	return cats
}

func (h *Handlers) cartKey(c *fiber.Ctx) string {
	key := c.Cookies("cart_key")
	if key == "" {
		key = uuid.NewString()
		c.Cookie(&fiber.Cookie{
			Name:     "cart_key",
			Value:    key,
			Path:     "/",
			MaxAge:   30 * 24 * 3600,
			HTTPOnly: true,
			SameSite: "Lax",
		})
	}
	return key
}

func (h *Handlers) cart(c *fiber.Ctx) *models.Cart {
	cart, err := h.store.CartByKey(c.Context(), h.cartKey(c))
	if err != nil {
		return &models.Cart{Key: h.cartKey(c), Items: []models.CartItem{}}
	}
	return cart
}

// cartView enriches cart items with product data and totals.
type cartView struct {
	Cart      *models.Cart
	Lines     []cartLine
	Subtotal  int64
	Discount  int64
	Shipping  int64
	Total     int64
	CouponOK  bool
	CouponMsg string
	FreeShip  bool
}

type cartLine struct {
	Item      models.CartItem
	Product   *models.Product
	Variant   *models.Variant
	UnitPrice int64
	LineTotal int64
}

const shippingCents int64 = 999
const freeShipThreshold int64 = 5000

func (h *Handlers) cartView(c *fiber.Ctx) *cartView {
	cart := h.cart(c)
	cv := &cartView{Cart: cart}
	if len(cart.Items) == 0 {
		return cv
	}
	ids := make([]bson.ObjectID, 0, len(cart.Items))
	for _, it := range cart.Items {
		ids = append(ids, it.ProductID)
	}
	products, err := h.store.ProductsByIDs(c.Context(), ids)
	if err != nil {
		return cv
	}
	pmap := map[string]*models.Product{}
	for i := range products {
		pmap[products[i].ID.Hex()] = &products[i]
	}
	for _, it := range cart.Items {
		p := pmap[it.ProductID.Hex()]
		if p == nil {
			continue
		}
		var variant *models.Variant
		if it.VariantID != "" {
			variant = p.VariantByID(it.VariantID)
			if variant == nil {
				continue // variant removed — skip stale line
			}
		}
		price := p.PriceFor(it.VariantID)
		line := cartLine{
			Item:      it,
			Product:   p,
			Variant:   variant,
			UnitPrice: price,
			LineTotal: price * int64(it.Qty),
		}
		cv.Lines = append(cv.Lines, line)
		cv.Subtotal += line.LineTotal
	}
	cv.Shipping = shippingCents
	if cv.Subtotal >= freeShipThreshold || cv.Subtotal == 0 {
		cv.Shipping = 0
		cv.FreeShip = cv.Subtotal >= freeShipThreshold
	}
	cv.Total = cv.Subtotal - cv.Discount + cv.Shipping
	return cv
}

func (h *Handlers) cartCount(c *fiber.Ctx) int {
	cart, err := h.store.CartByKey(c.Context(), h.cartKey(c))
	if err != nil {
		return 0
	}
	n := 0
	for _, it := range cart.Items {
		n += it.Qty
	}
	return n
}

func (h *Handlers) applyCoupon(c *fiber.Ctx, cv *cartView) {
	if cv.Cart.CouponCode == "" {
		return
	}
	coupon, err := h.store.CouponByCode(c.Context(), cv.Cart.CouponCode)
	if err != nil || !coupon.Active {
		cv.CouponMsg = "Invalid coupon"
		return
	}
	if coupon.ExpiresAt != nil && coupon.ExpiresAt.Before(time.Now()) {
		cv.CouponMsg = "Coupon expired"
		return
	}
	if cv.Subtotal < coupon.MinOrderCents {
		cv.CouponMsg = fmt.Sprintf("Requires min order of %s", money(coupon.MinOrderCents))
		return
	}
	var discount int64
	if coupon.Type == models.CouponPercent {
		discount = cv.Subtotal * coupon.Value / 100
	} else {
		discount = coupon.Value
	}
	if discount > cv.Subtotal {
		discount = cv.Subtotal
	}
	cv.Discount = discount
	cv.CouponOK = true
	cv.Total = cv.Subtotal - cv.Discount + cv.Shipping
}

func pageParam(c *fiber.Ctx) int {
	p, _ := strconv.Atoi(c.Query("page", "1"))
	if p < 1 {
		p = 1
	}
	return p
}

package handlers

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"ecommerce/internal/middleware"
	"ecommerce/internal/models"
	"ecommerce/internal/store"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// ---------- Dashboard ----------

func (h *Handlers) AdminDashboard(c *fiber.Ctx) error {
	ctx := c.Context()
	products, productCount, _ := h.store.Products(ctx, store.ProductFilter{PerPage: 5})
	orders, orderCount, _ := h.store.Orders(ctx, 0, 5)
	users, _ := h.store.Users(ctx, 0, 5)
	userCount, _ := h.store.UserCount(ctx)
	revenue, _ := h.store.Revenue(ctx)
	lowStock, _ := h.store.LowStockProducts(ctx, 5)
	return h.render(c, "admin_dashboard", fiber.Map{
		"LowStock":       lowStock,
		"RecentProducts": products,
		"RecentOrders":   orders,
		"RecentUsers":    users,
		"ProductCount":   productCount,
		"OrderCount":     orderCount,
		"UserCount":      userCount,
		"Revenue":        revenue,
	})
}

// ---------- Products ----------

func (h *Handlers) AdminProducts(c *fiber.Ctx) error {
	f := store.ProductFilter{Page: pageParam(c), PerPage: 20, Sort: c.Query("sort")}
	if cid := c.Query("category"); cid != "" {
		if id, err := bson.ObjectIDFromHex(cid); err == nil {
			f.CategoryID = id
		}
	}
	products, total, err := h.store.Products(c.Context(), f)
	if err != nil {
		return c.Status(500).SendString("Database error")
	}
	pages := int((total + int64(f.PerPage) - 1) / int64(f.PerPage))
	return h.render(c, "admin_products", fiber.Map{
		"Products": products, "Total": total, "CurPage": f.Page, "Pages": pages,
		"Sort": c.Query("sort"),
	})
}

func (h *Handlers) AdminProductForm(c *fiber.Ctx) error {
	var p *models.Product
	var err error
	if id := c.Params("id"); id != "" {
		oid, e := bson.ObjectIDFromHex(id)
		if e != nil {
			return c.Status(400).SendString("Bad id")
		}
		p, err = h.store.ProductByID(c.Context(), oid)
		if err != nil {
			return c.Status(404).SendString("Product not found")
		}
	}
	if p == nil {
		p = &models.Product{Stock: 0}
	}
	cats, _ := h.store.Categories(c.Context())
	return h.render(c, "admin_product_form", fiber.Map{
		"Product": p, "Categories": cats, "IsNew": c.Params("id") == "",
		"VariantsText": variantText(p),
	})
}

func (h *Handlers) AdminSaveProduct(c *fiber.Ctx) error {
	var p *models.Product
	isNew := c.Params("id") == ""
	if isNew {
		p = &models.Product{}
	} else {
		oid, err := bson.ObjectIDFromHex(c.Params("id"))
		if err != nil {
			return c.Status(400).SendString("Bad id")
		}
		var err2 error
		p, err2 = h.store.ProductByID(c.Context(), oid)
		if err2 != nil {
			return c.Status(404).SendString("Product not found")
		}
	}

	p.Name = strings.TrimSpace(c.FormValue("name"))
	p.Description = c.FormValue("description")
	p.PriceCents = parseDollars(c.FormValue("price"))
	p.CompareAtCents = parseDollars(c.FormValue("compare_at"))
	p.Stock, _ = strconv.Atoi(c.FormValue("stock"))
	p.Featured = c.FormValue("featured") == "on"
	if cid := c.FormValue("category_id"); cid != "" {
		if id, err := bson.ObjectIDFromHex(cid); err == nil {
			p.CategoryID = id
		}
	}
	images := c.FormValue("images")
	p.Images = nil
	for _, img := range strings.Split(images, "\n") {
		if s := strings.TrimSpace(img); s != "" {
			p.Images = append(p.Images, s)
		}
	}
	// handle uploaded image files (multipart)
	uploaded, err := h.saveUploadedImages(c)
	if err != nil {
		return h.render(c, "admin_product_form", fiber.Map{
			"Product": p, "Error": err.Error(), "IsNew": isNew, "Categories": mustCategories(c, h),
			"VariantsText": c.FormValue("variants"),
		})
	}
	p.Images = append(p.Images, uploaded...)
	p.Variants = parseVariants(c.FormValue("variants"), p.Variants)
	if p.Slug == "" || isNew {
		p.Slug = slugify(p.Name)
		// ensure uniqueness
		base := p.Slug
		for i := 2; ; i++ {
			if _, err := h.store.ProductBySlug(c.Context(), p.Slug); err != nil {
				break
			}
			p.Slug = base + "-" + strconv.Itoa(i)
		}
	}
	if p.Name == "" || p.PriceCents <= 0 {
		return h.render(c, "admin_product_form", fiber.Map{
			"Product": p, "Error": "Name and a valid price are required.", "IsNew": isNew,
			"VariantsText": c.FormValue("variants"),
		})
	}

	if isNew {
		err = h.store.CreateProduct(c.Context(), p)
	} else {
		err = h.store.UpdateProduct(c.Context(), p)
	}
	if err != nil {
		return c.Status(500).SendString("Save failed: " + err.Error())
	}
	return c.Redirect("/admin/products")
}

// variantText renders existing variants for the admin form textarea.
// Format per line: "Label | +delta | stock"
func variantText(p *models.Product) string {
	var b strings.Builder
	for _, v := range p.Variants {
		fmt.Fprintf(&b, "%s | %+.2f | %d\n", v.Label, float64(v.PriceDeltaCents)/100, v.Stock)
	}
	return b.String()
}

// parseVariants parses "Label | +delta | stock" lines. Existing variant IDs
// are preserved when the label matches so carts/orders keep working.
func parseVariants(text string, existing []models.Variant) []models.Variant {
	idByLabel := map[string]string{}
	for _, v := range existing {
		idByLabel[v.Label] = v.ID
	}
	var variants []models.Variant
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "|")
		if len(parts) < 3 {
			continue
		}
		label := strings.TrimSpace(parts[0])
		if label == "" {
			continue
		}
		// delta may be written as "+5.00", "-2.00", or "5.00"
		deltaStr := strings.TrimSpace(parts[1])
		delta, err := strconv.ParseFloat(deltaStr, 64)
		if err != nil {
			continue
		}
		stock, _ := strconv.Atoi(strings.TrimSpace(parts[2]))
		id := idByLabel[label]
		if id == "" {
			id = uuid.NewString()[:8]
		}
		variants = append(variants, models.Variant{
			ID:              id,
			Label:           label,
			PriceDeltaCents: int64(math.Round(delta * 100)),
			Stock:           stock,
		})
	}
	return variants
}

var allowedImageExt = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true,
}

const maxUploadBytes = 5 << 20 // 5 MB

// saveUploadedImages saves multipart files from the "images" field into the upload dir.
func (h *Handlers) saveUploadedImages(c *fiber.Ctx) ([]string, error) {
	form, err := c.MultipartForm()
	if err != nil {
		return nil, nil // not a multipart form — nothing to upload
	}
	files := form.File["images"]
	if len(files) == 0 {
		return nil, nil
	}
	var urls []string
	for _, fh := range files {
		if fh.Size > maxUploadBytes {
			return nil, fmt.Errorf("%s exceeds 5MB limit", fh.Filename)
		}
		ext := strings.ToLower(filepath.Ext(fh.Filename))
		if !allowedImageExt[ext] {
			return nil, fmt.Errorf("%s is not an allowed image type", fh.Filename)
		}
		f, err := fh.Open()
		if err != nil {
			return nil, err
		}
		name := uuid.NewString() + ext
		dst := filepath.Join(h.cfg.UploadDir, name)
		out, err := os.Create(dst)
		if err != nil {
			f.Close()
			return nil, err
		}
		if _, err := io.Copy(out, f); err != nil {
			out.Close()
			f.Close()
			return nil, err
		}
		out.Close()
		f.Close()
		urls = append(urls, "/uploads/"+name)
	}
	return urls, nil
}

func mustCategories(c *fiber.Ctx, h *Handlers) []models.Category {
	cats, _ := h.store.Categories(c.Context())
	return cats
}

func (h *Handlers) AdminDeleteProduct(c *fiber.Ctx) error {
	id, err := bson.ObjectIDFromHex(c.Params("id"))
	if err != nil {
		return c.Status(400).SendString("Bad id")
	}
	h.store.DeleteProduct(c.Context(), id)
	return c.Redirect("/admin/products")
}

// ---------- Categories ----------

func (h *Handlers) AdminCategories(c *fiber.Ctx) error {
	cats, _ := h.store.Categories(c.Context())
	return h.render(c, "admin_categories", fiber.Map{"Categories": cats})
}

func (h *Handlers) AdminSaveCategory(c *fiber.Ctx) error {
	var cat *models.Category
	if id := c.Params("id"); id != "" {
		oid, err := bson.ObjectIDFromHex(id)
		if err != nil {
			return c.Status(400).SendString("Bad id")
		}
		cat, err = h.store.CategoryByID(c.Context(), oid)
		if err != nil {
			return c.Status(404).SendString("Category not found")
		}
	} else {
		cat = &models.Category{}
	}
	cat.Name = strings.TrimSpace(c.FormValue("name"))
	cat.Description = c.FormValue("description")
	cat.Image = c.FormValue("image")
	if cat.Slug == "" {
		cat.Slug = slugify(cat.Name)
	}
	if cat.Name == "" {
		return c.Status(400).SendString("Name required")
	}
	var err error
	if c.Params("id") == "" {
		err = h.store.CreateCategory(c.Context(), cat)
	} else {
		err = h.store.UpdateCategory(c.Context(), cat)
	}
	if err != nil {
		return c.Status(500).SendString("Save failed: " + err.Error())
	}
	return c.Redirect("/admin/categories")
}

func (h *Handlers) AdminDeleteCategory(c *fiber.Ctx) error {
	id, err := bson.ObjectIDFromHex(c.Params("id"))
	if err != nil {
		return c.Status(400).SendString("Bad id")
	}
	h.store.DeleteCategory(c.Context(), id)
	return c.Redirect("/admin/categories")
}

// ---------- Orders ----------

func (h *Handlers) AdminOrders(c *fiber.Ctx) error {
	page := pageParam(c)
	orders, total, _ := h.store.Orders(c.Context(), int64((page-1)*20), 20)
	pages := int((total + 19) / 20)
	return h.render(c, "admin_orders", fiber.Map{"Orders": orders, "CurPage": page, "Pages": pages, "Total": total})
}

func (h *Handlers) AdminOrdersCSV(c *fiber.Ctx) error {
	orders, err := h.store.AllOrders(c.Context())
	if err != nil {
		return c.Status(500).SendString("Database error")
	}
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", "attachment; filename=orders.csv")
	w := csv.NewWriter(c.Response().BodyWriter())
	defer w.Flush()
	w.Write([]string{"order_number", "date", "email", "status", "paid", "items", "subtotal", "discount", "shipping", "total", "coupon", "shipping_address"})
	for _, o := range orders {
		var items []string
		for _, it := range o.Items {
			items = append(items, fmt.Sprintf("%s x%d", it.Name, it.Qty))
		}
		addr := strings.Join([]string{o.ShippingAddress.Line1, o.ShippingAddress.Line2, o.ShippingAddress.City, o.ShippingAddress.State, o.ShippingAddress.Zip, o.ShippingAddress.Country}, ", ")
		w.Write([]string{
			o.OrderNumber,
			o.CreatedAt.Format("2006-01-02 15:04"),
			o.Email,
			o.Status,
			strconv.FormatBool(o.Paid),
			strings.Join(items, "; "),
			fmt.Sprintf("%.2f", float64(o.SubtotalCents)/100),
			fmt.Sprintf("%.2f", float64(o.DiscountCents)/100),
			fmt.Sprintf("%.2f", float64(o.ShippingCents)/100),
			fmt.Sprintf("%.2f", float64(o.TotalCents)/100),
			o.CouponCode,
			addr,
		})
	}
	return nil
}

func (h *Handlers) AdminOrderDetail(c *fiber.Ctx) error {
	id, err := bson.ObjectIDFromHex(c.Params("id"))
	if err != nil {
		return c.Status(400).SendString("Bad id")
	}
	order, err := h.store.OrderByID(c.Context(), id)
	if err != nil {
		return c.Status(404).SendString("Order not found")
	}
	return h.render(c, "admin_order_detail", fiber.Map{"Order": order})
}

// ---------- Users ----------

func (h *Handlers) AdminUsers(c *fiber.Ctx) error {
	q := strings.TrimSpace(c.Query("q"))
	page := c.QueryInt("page", 1)
	if page < 1 {
		page = 1
	}
	const perPage = 25
	skip := int64((page - 1) * perPage)
	users, total, err := h.store.UsersSearch(c.Context(), q, skip, perPage)
	if err != nil {
		return c.Status(500).SendString("Database error")
	}
	pages := int((total + perPage - 1) / perPage)
	return h.render(c, "admin_users", fiber.Map{
		"Users":   users,
		"Total":   total,
		"CurPage": page,
		"Pages":   pages,
		"Q":       q,
	})
}

func (h *Handlers) AdminToggleRole(c *fiber.Ctx) error {
	me := middleware.CurrentUser(c, h.store)
	id, err := bson.ObjectIDFromHex(c.Params("id"))
	if err != nil {
		return c.Status(400).SendString("Bad id")
	}
	if me != nil && me.ID == id {
		return c.Redirect("/admin/users") // can't demote yourself
	}
	u, err := h.store.UserByID(c.Context(), id)
	if err != nil {
		return c.Status(404).SendString("User not found")
	}
	if u.Role == models.RoleAdmin {
		u.Role = models.RoleCustomer
	} else {
		u.Role = models.RoleAdmin
	}
	h.store.UpdateUser(c.Context(), u)
	return c.Redirect("/admin/users")
}

// ---------- Questions ----------

func (h *Handlers) AdminQuestions(c *fiber.Ctx) error {
	questions, err := h.store.PendingQuestions(c.Context())
	if err != nil {
		return c.Status(500).SendString("Database error")
	}
	return h.render(c, "admin_questions", fiber.Map{"Questions": questions})
}

func (h *Handlers) AdminAnswerQuestion(c *fiber.Ctx) error {
	id, err := bson.ObjectIDFromHex(c.Params("id"))
	if err != nil {
		return c.Status(400).SendString("Bad id")
	}
	answer := strings.TrimSpace(c.FormValue("answer"))
	if answer == "" {
		return c.Redirect("/admin/questions")
	}
	if len(answer) > 2000 {
		answer = answer[:2000]
	}
	if err := h.store.AnswerQuestion(c.Context(), id, answer); err != nil {
		return c.Status(404).SendString("Question not found")
	}
	return c.Redirect("/admin/questions")
}

func (h *Handlers) AdminDeleteQuestion(c *fiber.Ctx) error {
	id, err := bson.ObjectIDFromHex(c.Params("id"))
	if err != nil {
		return c.Status(400).SendString("Bad id")
	}
	h.store.DeleteQuestion(c.Context(), id)
	return c.Redirect("/admin/questions")
}

// ---------- Coupons ----------

func (h *Handlers) AdminCoupons(c *fiber.Ctx) error {
	coupons, _ := h.store.Coupons(c.Context())
	return h.render(c, "admin_coupons", fiber.Map{"Coupons": coupons})
}

func (h *Handlers) AdminSaveCoupon(c *fiber.Ctx) error {
	var coupon *models.Coupon
	if id := c.Params("id"); id != "" {
		oid, err := bson.ObjectIDFromHex(id)
		if err != nil {
			return c.Status(400).SendString("Bad id")
		}
		coupon, err = h.store.CouponByID(c.Context(), oid)
		if err != nil {
			return c.Status(404).SendString("Coupon not found")
		}
	} else {
		coupon = &models.Coupon{Active: true}
	}
	coupon.Code = strings.ToUpper(strings.TrimSpace(c.FormValue("code")))
	typ := c.FormValue("type")
	if typ == string(models.CouponFixed) {
		coupon.Type = models.CouponFixed
		coupon.Value = parseDollars(c.FormValue("value"))
	} else {
		coupon.Type = models.CouponPercent
		v, _ := strconv.ParseInt(c.FormValue("value"), 10, 64)
		if v > 100 {
			v = 100
		}
		coupon.Value = v
	}
	coupon.MinOrderCents = parseDollars(c.FormValue("min_order"))
	coupon.Active = c.FormValue("active") == "on" || c.FormValue("active") == "true" || c.Params("id") == ""
	if coupon.Code == "" || coupon.Value <= 0 {
		return c.Status(400).SendString("Code and value required")
	}
	var err error
	if c.Params("id") == "" {
		err = h.store.CreateCoupon(c.Context(), coupon)
	} else {
		err = h.store.UpdateCoupon(c.Context(), coupon)
	}
	if err != nil {
		return c.Status(500).SendString("Save failed: " + err.Error())
	}
	return c.Redirect("/admin/coupons")
}

func (h *Handlers) AdminDeleteCoupon(c *fiber.Ctx) error {
	id, err := bson.ObjectIDFromHex(c.Params("id"))
	if err != nil {
		return c.Status(400).SendString("Bad id")
	}
	h.store.DeleteCoupon(c.Context(), id)
	return c.Redirect("/admin/coupons")
}

// ---------- Reviews moderation ----------

func (h *Handlers) AdminReviews(c *fiber.Ctx) error {
	reviews, _ := h.store.AllReviews(c.Context(), 100)
	return h.render(c, "admin_reviews", fiber.Map{"Reviews": reviews})
}

func (h *Handlers) AdminDeleteReview(c *fiber.Ctx) error {
	id, err := bson.ObjectIDFromHex(c.Params("id"))
	if err != nil {
		return c.Status(400).SendString("Bad id")
	}
	h.store.DeleteReviewByIDAdmin(c.Context(), id)
	return c.Redirect("/admin/reviews")
}

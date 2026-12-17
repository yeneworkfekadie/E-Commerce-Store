package handlers

import (
	"math"
	"strconv"
	"strings"

	"ecommerce/internal/middleware"
	"ecommerce/internal/models"
	"ecommerce/internal/store"

	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func (h *Handlers) Home(c *fiber.Ctx) error {
	featured, _ := h.store.FeaturedProducts(c.Context(), 8)
	cats, _ := h.store.Categories(c.Context())
	return h.render(c, "home", fiber.Map{
		"Featured":   featured,
		"Categories": cats,
	})
}

func (h *Handlers) ProductList(c *fiber.Ctx) error {
	f := store.ProductFilter{
		Search:  c.Query("q"),
		Sort:    c.Query("sort"),
		Page:    pageParam(c),
		PerPage: 12,
	}
	if cid := c.Query("category"); cid != "" {
		if id, err := bson.ObjectIDFromHex(cid); err == nil {
			f.CategoryID = id
		}
	}
	if v := c.Query("min"); v != "" {
		if cents := parseDollars(v); cents > 0 {
			f.MinPrice = &cents
		}
	}
	if v := c.Query("max"); v != "" {
		if cents := parseDollars(v); cents > 0 {
			f.MaxPrice = &cents
		}
	}
	products, total, err := h.store.Products(c.Context(), f)
	if err != nil {
		return c.Status(500).SendString("Database error")
	}
	pages := int((total + int64(f.PerPage) - 1) / int64(f.PerPage))
	var category *models.Category
	if f.CategoryID != bson.NilObjectID {
		category, _ = h.store.CategoryByID(c.Context(), f.CategoryID)
	}
	return h.render(c, "products", fiber.Map{
		"Products": products,
		"Total":    total,
		"CurPage":  f.Page,
		"Pages":    pages,
		"Category": category,
		"Search":   f.Search,
		"Query":    c.Queries(),
		"Min":      c.Query("min"),
		"Max":      c.Query("max"),
		"Sort":     f.Sort,
	})
}

func (h *Handlers) ProductDetail(c *fiber.Ctx) error {
	p, err := h.store.ProductBySlug(c.Context(), c.Params("slug"))
	if err != nil {
		c.Status(404)
		return h.RenderPage(c, "error404", nil)
	}
	cat, _ := h.store.CategoryByID(c.Context(), p.CategoryID)
	reviews, _ := h.store.ReviewsByProduct(c.Context(), p.ID)
	questions, _ := h.store.QuestionsByProduct(c.Context(), p.ID)
	u := middleware.CurrentUser(c, h.store)
	var inWishlist bool
	if u != nil {
		if w, err := h.store.WishlistByUser(c.Context(), u.ID); err == nil {
			for _, id := range w.ProductIDs {
				if id == p.ID {
					inWishlist = true
					break
				}
			}
		}
	}
	var userReview *models.Review
	var hasReviewed bool
	if u != nil {
		for i := range reviews {
			if reviews[i].UserID == u.ID {
				hasReviewed = true
				userReview = &reviews[i]
				break
			}
		}
	}
	return h.render(c, "product", fiber.Map{
		"Product":     p,
		"Category":    cat,
		"Reviews":     reviews,
		"Questions":   questions,
		"InWishlist":  inWishlist,
		"HasReviewed": hasReviewed,
		"UserReview":  userReview,
		"Image":       productImage(p),
	})
}

func productImage(p *models.Product) string {
	if len(p.Images) > 0 && p.Images[0] != "" {
		return p.Images[0]
	}
	return imgURL("product-" + p.Slug)
}

func parseDollars(s string) int64 {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return int64(math.Round(f * 100))
}

func (h *Handlers) AddReview(c *fiber.Ctx) error {
	u := middleware.CurrentUser(c, h.store)
	if u == nil {
		return c.Redirect("/login?next=" + c.OriginalURL())
	}
	p, err := h.store.ProductBySlug(c.Context(), c.Params("slug"))
	if err != nil {
		return c.Status(404).SendString("Product not found")
	}
	exists, _ := h.store.ReviewExists(c.Context(), p.ID, u.ID)
	if exists {
		return c.Redirect("/products/" + p.Slug + "#reviews")
	}
	rating, _ := strconv.Atoi(c.FormValue("rating"))
	if rating < 1 || rating > 5 {
		rating = 5
	}
	comment := c.FormValue("comment")
	if len(comment) > 2000 {
		comment = comment[:2000]
	}
	review := &models.Review{
		ProductID: p.ID,
		UserID:    u.ID,
		UserName:  u.Name,
		Rating:    rating,
		Comment:   comment,
	}
	if err := h.store.CreateReview(c.Context(), review); err != nil {
		return c.Status(500).SendString("Could not save review")
	}
	return c.Redirect("/products/" + p.Slug + "#reviews")
}

func (h *Handlers) AddQuestion(c *fiber.Ctx) error {
	u := middleware.CurrentUser(c, h.store)
	if u == nil {
		return c.Redirect("/login?next=" + c.OriginalURL())
	}
	p, err := h.store.ProductBySlug(c.Context(), c.Params("slug"))
	if err != nil {
		return c.Status(404).SendString("Product not found")
	}
	text := strings.TrimSpace(c.FormValue("question"))
	if text == "" {
		return c.Redirect("/products/" + p.Slug + "#questions")
	}
	if len(text) > 1000 {
		text = text[:1000]
	}
	q := &models.Question{
		ProductID:   p.ID,
		ProductSlug: p.Slug,
		ProductName: p.Name,
		UserID:      u.ID,
		UserName:    u.Name,
		Question:    text,
	}
	if err := h.store.CreateQuestion(c.Context(), q); err != nil {
		return c.Status(500).SendString("Could not save question")
	}
	return c.Redirect("/products/" + p.Slug + "#questions")
}

func (h *Handlers) DeleteReview(c *fiber.Ctx) error {
	u := middleware.CurrentUser(c, h.store)
	if u == nil {
		return c.Redirect("/login")
	}
	id, err := bson.ObjectIDFromHex(c.Params("id"))
	if err != nil {
		return c.Status(400).SendString("Bad id")
	}
	slug, err := h.store.DeleteReviewByID(c.Context(), id, u)
	if err != nil {
		return c.Status(404).SendString("Review not found")
	}
	return c.Redirect("/products/" + slug + "#reviews")
}

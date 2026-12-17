package main

import (
	"context"
	"log"
	"time"

	"ecommerce/internal/models"
	"ecommerce/internal/store"

	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/bcrypt"
)

func seed(st *store.Store) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// admin user (only if none exists)
	if _, err := st.UserByEmail(ctx, "admin@example.com"); err != nil {
		hash, _ := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.DefaultCost)
		admin := &models.User{
			Name: "Store Admin", Email: "admin@example.com",
			PasswordHash: string(hash), Role: models.RoleAdmin,
		}
		if err := st.CreateUser(ctx, admin); err != nil {
			return err
		}
		log.Println("seeded admin user: admin@example.com / admin123")
	}

	// categories
	catDefs := []models.Category{
		{Name: "Electronics", Slug: "electronics", Description: "Gadgets and devices"},
		{Name: "Clothing", Slug: "clothing", Description: "Apparel and accessories"},
		{Name: "Home & Kitchen", Slug: "home-kitchen", Description: "Everything for your home"},
		{Name: "Books", Slug: "books", Description: "Bestsellers and more"},
		{Name: "Sports", Slug: "sports", Description: "Gear for active living"},
	}
	catIDs := map[string]bson.ObjectID{}
	for _, cd := range catDefs {
		cat := cd
		cats, _ := st.Categories(ctx)
		found := false
		for _, ex := range cats {
			if ex.Slug == cat.Slug {
				catIDs[cat.Slug] = ex.ID
				found = true
				break
			}
		}
		if !found {
			if err := st.CreateCategory(ctx, &cat); err != nil {
				return err
			}
			catIDs[cat.Slug] = cat.ID
		}
	}

	// products
	type pd struct {
		name, slug, desc, cat string
		price                 int64
		compare               int64
		stock                 int
		featured              bool
		variants              []models.Variant
	}
	products := []pd{
		{"Aurora Wireless Headphones", "aurora-headphones", "Over-ear noise cancelling headphones with 40h battery", "electronics", 12999, 15999, 42, true, nil},
		{"Nebula Smart Watch", "nebula-watch", "AMOLED display, heart rate and sleep tracking", "electronics", 19999, 0, 30, true, nil},
		{"Pixel Art Camera", "pixel-camera", "Mirrorless camera with 24MP sensor and 4K video", "electronics", 89900, 99900, 15, true, nil},
		{"Echo Bluetooth Speaker", "echo-speaker", "Portable waterproof speaker with deep bass", "electronics", 7999, 0, 60, false, nil},
		{"Classic Denim Jacket", "denim-jacket", "Timeless mid-wash denim jacket, unisex fit", "clothing", 8999, 11999, 35, true, nil},
		{"Merino Wool Sweater", "wool-sweater", "Soft merino blend crewneck sweater", "clothing", 6499, 0, 48, false, nil},
		{"Everyday Sneakers", "sneakers", "Lightweight knit sneakers with cushioned sole", "clothing", 9999, 0, 55, false,
			[]models.Variant{
				{ID: "sz-7", Label: "Size 7", Stock: 12},
				{ID: "sz-8", Label: "Size 8", Stock: 18},
				{ID: "sz-9", Label: "Size 9", Stock: 15},
				{ID: "sz-10", Label: "Size 10", Stock: 10},
			}},
		{"Ceramic Pour-Over Set", "pour-over-set", "Dripper, carafe and filters for perfect coffee", "home-kitchen", 5499, 0, 40, false, nil},
		{"Chef's Knife 8\"", "chef-knife", "German steel chef knife with ergonomic handle", "home-kitchen", 12999, 14999, 25, false, nil},
		{"Linen Duvet Set", "linen-duvet", "Washed European linen duvet cover set", "home-kitchen", 13999, 0, 20, false, nil},
		{"The Pragmatic Programmer", "pragmatic-programmer", "David Thomas & Andrew Hunt — a must-read for developers", "books", 3999, 0, 80, true, nil},
		{"Atomic Habits", "atomic-habits", "James Clear — tiny changes, remarkable results", "books", 2799, 3499, 120, false, nil},
		{"Yoga Mat Pro", "yoga-mat", "6mm non-slip exercise mat with alignment lines", "sports", 4599, 5999, 70, false, nil},
		{"Adjustable Dumbbells 25lb", "dumbbells", "Space-saving adjustable dumbbell pair", "sports", 24999, 29999, 18, false, nil},
	}
	for _, pd := range products {
		slug := pd.slug
		existing, err := st.ProductBySlug(ctx, slug)
		if err == nil && existing != nil {
			continue
		}
		p := &models.Product{
			Name:           pd.name,
			Slug:           pd.slug,
			Description:    pd.desc,
			PriceCents:     pd.price,
			CompareAtCents: pd.compare,
			Stock:          pd.stock,
			CategoryID:     catIDs[pd.cat],
			Featured:       pd.featured,
			Variants:       pd.variants,
			Images:         []string{"https://picsum.photos/seed/" + pd.slug + "/800/600"},
		}
		if err := st.CreateProduct(ctx, p); err != nil {
			log.Printf("seed product %s: %v", pd.slug, err)
		}
	}

	// sample coupon
	coupons, _ := st.Coupons(ctx)
	hasCoupon := false
	for _, cp := range coupons {
		if cp.Code == "WELCOME10" {
			hasCoupon = true
		}
	}
	if !hasCoupon {
		st.CreateCoupon(ctx, &models.Coupon{
			Code: "WELCOME10", Type: models.CouponPercent, Value: 10,
			MinOrderCents: 0, Active: true,
		})
		log.Println("seeded coupon WELCOME10 (10% off)")
	}

	return nil
}

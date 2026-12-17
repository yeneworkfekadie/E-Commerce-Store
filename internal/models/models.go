package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type Role string

const (
	RoleCustomer Role = "customer"
	RoleAdmin    Role = "admin"
)

type User struct {
	ID           bson.ObjectID `bson:"_id,omitempty" json:"id"`
	Name         string        `bson:"name" json:"name"`
	Email        string        `bson:"email" json:"email"`
	PasswordHash string        `bson:"password_hash" json:"-"`
	Role         Role          `bson:"role" json:"role"`
	CreatedAt    time.Time     `bson:"created_at" json:"created_at"`
}

type Category struct {
	ID          bson.ObjectID `bson:"_id,omitempty" json:"id"`
	Name        string        `bson:"name" json:"name"`
	Slug        string        `bson:"slug" json:"slug"`
	Description string        `bson:"description" json:"description"`
	Image       string        `bson:"image" json:"image"`
}

type Variant struct {
	ID              string `bson:"id" json:"id"`
	Label           string `bson:"label" json:"label"`
	PriceDeltaCents int64  `bson:"price_delta_cents" json:"price_delta_cents"`
	Stock           int    `bson:"stock" json:"stock"`
}

// VariantByID returns the variant with the given id, or nil.
func (p *Product) VariantByID(id string) *Variant {
	for i := range p.Variants {
		if p.Variants[i].ID == id {
			return &p.Variants[i]
		}
	}
	return nil
}

// PriceFor returns the unit price in cents for a variant ("" = base product).
func (p *Product) PriceFor(variantID string) int64 {
	if v := p.VariantByID(variantID); v != nil {
		price := p.PriceCents + v.PriceDeltaCents
		if price < 0 {
			return 0
		}
		return price
	}
	return p.PriceCents
}

// StockFor returns available stock for a variant ("" = base product stock).
func (p *Product) StockFor(variantID string) int {
	if v := p.VariantByID(variantID); v != nil {
		return v.Stock
	}
	return p.Stock
}

type Product struct {
	ID             bson.ObjectID `bson:"_id,omitempty" json:"id"`
	Name           string        `bson:"name" json:"name"`
	Slug           string        `bson:"slug" json:"slug"`
	Description    string        `bson:"description" json:"description"`
	PriceCents     int64         `bson:"price_cents" json:"price_cents"`
	CompareAtCents int64         `bson:"compare_at_cents" json:"compare_at_cents"`
	Stock          int           `bson:"stock" json:"stock"`
	Variants       []Variant     `bson:"variants,omitempty" json:"variants,omitempty"`
	CategoryID     bson.ObjectID `bson:"category_id" json:"category_id"`
	Images         []string      `bson:"images" json:"images"`
	Featured       bool          `bson:"featured" json:"featured"`
	RatingAvg      float64       `bson:"rating_avg" json:"rating_avg"`
	RatingCount    int           `bson:"rating_count" json:"rating_count"`
	CreatedAt      time.Time     `bson:"created_at" json:"created_at"`
}

type CartItem struct {
	ProductID bson.ObjectID `bson:"product_id" json:"product_id"`
	VariantID string        `bson:"variant_id,omitempty" json:"variant_id,omitempty"`
	Qty       int           `bson:"qty" json:"qty"`
}

type Cart struct {
	ID             bson.ObjectID  `bson:"_id,omitempty" json:"id"`
	Key            string         `bson:"key" json:"key"`
	UserID         *bson.ObjectID `bson:"user_id,omitempty" json:"user_id,omitempty"`
	Items          []CartItem     `bson:"items" json:"items"`
	CouponCode     string         `bson:"coupon_code" json:"coupon_code"`
	UpdatedAt      time.Time      `bson:"updated_at" json:"updated_at"`
	ReminderSentAt *time.Time     `bson:"reminder_sent_at,omitempty" json:"reminder_sent_at,omitempty"`
}

type Address struct {
	Name    string `bson:"name" json:"name"`
	Line1   string `bson:"line1" json:"line1"`
	Line2   string `bson:"line2" json:"line2"`
	City    string `bson:"city" json:"city"`
	State   string `bson:"state" json:"state"`
	Zip     string `bson:"zip" json:"zip"`
	Country string `bson:"country" json:"country"`
}

type OrderItem struct {
	ProductID    bson.ObjectID `bson:"product_id" json:"product_id"`
	VariantID    string        `bson:"variant_id,omitempty" json:"variant_id,omitempty"`
	VariantLabel string        `bson:"variant_label,omitempty" json:"variant_label,omitempty"`
	Name         string        `bson:"name" json:"name"`
	PriceCents   int64         `bson:"price_cents" json:"price_cents"`
	Qty          int           `bson:"qty" json:"qty"`
	Image        string        `bson:"image" json:"image"`
}

type Order struct {
	ID              bson.ObjectID  `bson:"_id,omitempty" json:"id"`
	OrderNumber     string         `bson:"order_number" json:"order_number"`
	UserID          *bson.ObjectID `bson:"user_id,omitempty" json:"user_id,omitempty"`
	Email           string         `bson:"email" json:"email"`
	Items           []OrderItem    `bson:"items" json:"items"`
	Status          string         `bson:"status" json:"status"`
	SubtotalCents   int64          `bson:"subtotal_cents" json:"subtotal_cents"`
	DiscountCents   int64          `bson:"discount_cents" json:"discount_cents"`
	ShippingCents   int64          `bson:"shipping_cents" json:"shipping_cents"`
	TotalCents      int64          `bson:"total_cents" json:"total_cents"`
	CouponCode      string         `bson:"coupon_code" json:"coupon_code"`
	ShippingAddress Address        `bson:"shipping_address" json:"shipping_address"`
	PaymentIntentID string         `bson:"payment_intent_id" json:"payment_intent_id"`
	Paid            bool           `bson:"paid" json:"paid"`
	CreatedAt       time.Time      `bson:"created_at" json:"created_at"`
}

const (
	OrderPending   = "pending"
	OrderPaid      = "paid"
	OrderShipped   = "shipped"
	OrderDelivered = "delivered"
	OrderCancelled = "cancelled"
)

type Review struct {
	ID        bson.ObjectID `bson:"_id,omitempty" json:"id"`
	ProductID bson.ObjectID `bson:"product_id" json:"product_id"`
	UserID    bson.ObjectID `bson:"user_id" json:"user_id"`
	UserName  string        `bson:"user_name" json:"user_name"`
	Rating    int           `bson:"rating" json:"rating"`
	Comment   string        `bson:"comment" json:"comment"`
	CreatedAt time.Time     `bson:"created_at" json:"created_at"`
}

type Question struct {
	ID          bson.ObjectID `bson:"_id,omitempty" json:"id"`
	ProductID   bson.ObjectID `bson:"product_id" json:"product_id"`
	ProductSlug string        `bson:"product_slug" json:"product_slug"`
	ProductName string        `bson:"product_name" json:"product_name"`
	UserID      bson.ObjectID `bson:"user_id" json:"user_id"`
	UserName    string        `bson:"user_name" json:"user_name"`
	Question    string        `bson:"question" json:"question"`
	Answer      string        `bson:"answer" json:"answer"`
	Answered    bool          `bson:"answered" json:"answered"`
	CreatedAt   time.Time     `bson:"created_at" json:"created_at"`
	AnsweredAt  *time.Time    `bson:"answered_at,omitempty" json:"answered_at,omitempty"`
}

type CouponType string

const (
	CouponPercent CouponType = "percent"
	CouponFixed   CouponType = "fixed"
)

type Coupon struct {
	ID            bson.ObjectID `bson:"_id,omitempty" json:"id"`
	Code          string        `bson:"code" json:"code"`
	Type          CouponType    `bson:"type" json:"type"`
	Value         int64         `bson:"value" json:"value"` // percent (0-100) or cents
	MinOrderCents int64         `bson:"min_order_cents" json:"min_order_cents"`
	ExpiresAt     *time.Time    `bson:"expires_at,omitempty" json:"expires_at,omitempty"`
	Active        bool          `bson:"active" json:"active"`
}

type SavedAddress struct {
	ID        bson.ObjectID `bson:"_id,omitempty" json:"id"`
	UserID    bson.ObjectID `bson:"user_id" json:"user_id"`
	Label     string        `bson:"label" json:"label"`
	Name      string        `bson:"name" json:"name"`
	Line1     string        `bson:"line1" json:"line1"`
	Line2     string        `bson:"line2" json:"line2"`
	City      string        `bson:"city" json:"city"`
	State     string        `bson:"state" json:"state"`
	Zip       string        `bson:"zip" json:"zip"`
	Country   string        `bson:"country" json:"country"`
	IsDefault bool          `bson:"is_default" json:"is_default"`
	CreatedAt time.Time     `bson:"created_at" json:"created_at"`
}

func (a *SavedAddress) ToAddress() Address {
	return Address{Name: a.Name, Line1: a.Line1, Line2: a.Line2, City: a.City, State: a.State, Zip: a.Zip, Country: a.Country}
}

type Wishlist struct {
	ID         bson.ObjectID   `bson:"_id,omitempty" json:"id"`
	UserID     bson.ObjectID   `bson:"user_id" json:"user_id"`
	ProductIDs []bson.ObjectID `bson:"product_ids" json:"product_ids"`
}

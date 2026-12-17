# Shop — E-Commerce Platform

A full-stack e-commerce platform built with **Go (Fiber)**, **MongoDB**, and **htmx** server-rendered templates, with **Stripe** payments.

## Features

- **Storefront** — product catalog with search, category filters, price range, sorting, pagination
- **Product pages** — ratings, reviews (one per customer), wishlist toggle
- **Cart** — guest carts (cookie-keyed), quantities, coupon codes, free-shipping threshold, htmx-powered updates
- **Checkout** — address capture, order summary, Stripe PaymentIntent flow (falls back to instant "mock" checkout when no Stripe keys are set)
- **Accounts** — register/login (session cookies), order history, profile & password update, wishlist
- **Admin dashboard** — sales stats, product & category CRUD, order status management (auto stock restore on cancel), user role management, coupon CRUD, review moderation
- **Coupons** — percent or fixed-amount discounts with minimum order and expiry support

## Quick start

```bash
# 1. Start MongoDB
docker compose up -d

# 2. Configure
cp .env.example .env   # edit if needed

# 3. Run
export PATH=$PATH:"/c/Program Files/Go/bin"   # Windows: Go install location
go run .
```

Open http://localhost:3000

### Demo accounts

| Role | Email | Password |
|------|-------|----------|
| Admin | admin@example.com | admin123 |
| Customer | register your own | — |

Seed data (14 products, 5 categories, `WELCOME10` coupon = 10% off) is created automatically on first run.

## Stripe setup (optional)

Without keys, checkout completes instantly (demo mode). For real payments, add to `.env`:

```
STRIPE_SECRET_KEY=sk_test_...
STRIPE_PUBLISHABLE_KEY=pk_test_...
STRIPE_WEBHOOK_SECRET=whsec_...   # optional
```

Use Stripe test keys. The checkout flow creates a PaymentIntent, confirms it client-side with Stripe.js, then verifies the status server-side before marking the order paid.

## Project layout

```
main.go               # app bootstrap, routes, template funcs
seed.go               # demo data seeding
docker-compose.yml    # MongoDB
internal/
  config/             # env config
  db/                 # mongo connection + indexes
  models/             # documents (User, Product, Order, ...)
  store/              # data-access layer
  middleware/         # auth guards
  handlers/           # HTTP handlers (storefront, cart, checkout, account, admin)
  services/           # Stripe client
web/
  templates/          # html/template pages (base + content-* blocks, admin/*)
  static/             # CSS
```

## Notes

- Cart is stored in Mongo keyed by a `cart_key` cookie; on login it merges into a per-user cart.
- Prices are stored as integer cents.
- Session storage is in-memory — restart logs everyone out. Swap `storage.New()` for Redis for production.
- No CSRF protection yet — add Fiber's csrf middleware before deploying publicly.

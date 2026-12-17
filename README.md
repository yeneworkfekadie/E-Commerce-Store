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
docker compose up -d mongo

# 2. Configure
cp .env.example .env   # edit if needed

# 3. Run
go run .
```

Open http://localhost:3000

### Docker (app + database)

```bash
docker compose up -d --build
```

Builds the Go binary in a multi-stage Dockerfile and runs it alongside MongoDB.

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

For production, also configure a webhook endpoint in the Stripe dashboard:

```
POST https://your-domain/webhooks/stripe
Events: payment_intent.succeeded
```

and set `STRIPE_WEBHOOK_SECRET` to the signing secret Stripe provides.

## Email

Order confirmations and shipping notifications are sent when `SMTP_HOST` is configured (works with any SMTP relay — Gmail app password, SES, Mailgun, etc.). With no SMTP config, emails are logged to the console instead.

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

## Testing

```bash
go test ./...
```

## Security notes

- POST forms are protected by an Origin/Referer host check (CSRF mitigation)
- Login/register endpoints are rate-limited to 10 req/min per IP
- Security headers + a Content-Security-Policy are set on every response
- Passwords are bcrypt-hashed; session cookies are HttpOnly + SameSite=Lax
- Still TODO for production: Redis-backed sessions, per-route CSRF tokens, audit logging

## Notes

- Cart is stored in Mongo keyed by a `cart_key` cookie; on login it merges into a per-user cart.
- Prices are stored as integer cents.
- Session storage is in-memory — restart logs everyone out. Swap `storage.New()` for Redis for production.

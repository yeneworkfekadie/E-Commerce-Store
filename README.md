# Shop — E-Commerce Platform

[![Go](https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![MongoDB](https://img.shields.io/badge/MongoDB-Database-47A248?logo=mongodb&logoColor=white)](https://www.mongodb.com)
[![htmx](https://img.shields.io/badge/htmx-Frontend-3366FF?logo=htmx&logoColor=white)](https://htmx.org)
[![Stripe](https://img.shields.io/badge/Stripe-Payments-635BFF?logo=stripe&logoColor=white)](https://stripe.com)
[![Docker](https://img.shields.io/badge/Docker-Ready-2496ED?logo=docker&logoColor=white)](docker-compose.yml)

A full-stack e-commerce platform built with **Go (Fiber)**, **MongoDB**, and **htmx** server-rendered templates, with **Stripe** payments and order email notifications.

## Features

- **Storefront** — product catalog with full-text search, category filters, price range, sorting, pagination
- **Product pages** — star ratings, reviews (one per customer), wishlist toggle, product variants (size/color-style options with per-variant price delta and stock)
- **Media** — admin image uploads (jpg/png/webp/gif) served locally
- **Cart** — guest carts via cookie, live htmx updates, coupon codes, free-shipping threshold, cart merge on login
- **Checkout** — address capture, order summary, Stripe PaymentIntent flow (instant demo checkout when no keys are set)
- **Payments** — signature-verified Stripe webhook (`/webhooks/stripe`) finalizes paid orders server-side
- **Accounts** — register/login (bcrypt + sessions), order history, profile & password update, wishlist page
- **Email** — order confirmations, shipping notifications, and abandoned-cart reminders via SMTP, console fallback
- **Admin dashboard** — sales stats & revenue, product/category CRUD, order status management (auto stock restore on cancel), user role management, coupon CRUD, review moderation
- **Coupons** — percent or fixed-amount discounts with minimum order and expiry support
- **Security** — CSRF origin checks, login rate limiting, security headers + CSP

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

Order confirmations, shipping notifications, and abandoned-cart reminders are sent when `SMTP_HOST` is configured (works with any SMTP relay — Gmail app password, SES, Mailgun, etc.). With no SMTP config, emails are logged to the console instead.

Abandoned-cart reminders go to registered users whose cart hasn't changed for `CART_REMINDER_HOURS` (default 24); a background job checks every 30 minutes. Set `APP_URL` to your public origin so email links point at the real site.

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
  middleware/         # auth guards, security headers, rate limiting
  handlers/           # HTTP handlers (storefront, cart, checkout, account, admin)
  services/           # Stripe client, SMTP email
web/
  templates/          # html/template pages (base + content-* blocks, admin/*)
  static/             # CSS
  uploads/            # admin-uploaded product images (gitignored)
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
- Sessions use in-memory storage by default (restarts log everyone out). Set `REDIS_URL=redis://host:6379` for persistent, horizontally-scalable sessions — `docker compose up -d` includes a Redis service.

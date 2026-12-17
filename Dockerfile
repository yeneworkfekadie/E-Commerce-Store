# Build stage
FROM golang:1.27-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o ecommerce .

# Runtime stage
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /app/ecommerce .
COPY --from=builder /app/web ./web
RUN mkdir -p uploads
EXPOSE 3000
ENV PORT=3000
CMD ["./ecommerce"]

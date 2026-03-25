FROM golang:1.22-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /unifi-adguard-sync .

# ────────────────────────────────────────────────────────────────────────────
FROM alpine:3.21

COPY --from=builder /unifi-adguard-sync /unifi-adguard-sync

CMD ["/bin/sh", "-c", "sleep infinity"]

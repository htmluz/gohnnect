# syntax=docker/dockerfile:1

# ---- builder -----------------------------------------------------------------
FROM golang:1.26-alpine AS builder

WORKDIR /build

# Cache dependency downloads separately from source changes
COPY go.mod go.sum ./
RUN go mod download

# Copy source
COPY . .

# Build a fully static binary (CGO disabled)
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" \
    -o /build/bin/gohnnect ./cmd/server

# ---- final (distroless) ------------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /build/bin/gohnnect /gohnnect

EXPOSE 8080

ENTRYPOINT ["/gohnnect"]

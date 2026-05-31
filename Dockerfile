# syntax=docker/dockerfile:1

# ---- Builder ----
FROM golang:1.23-alpine AS builder

ARG NODE_TYPE=fullnode

# Skip the sum database so go mod tidy can generate go.sum without network access
# to sum.golang.org (modules are still hash-verified locally).
ENV GONOSUMDB=* GOFLAGS=-mod=mod

WORKDIR /src

# Cache the dependency download layer separately from source compilation.
COPY go.mod ./
RUN go mod download

# Copy source and build.
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" \
    -o /app ./cmd/${NODE_TYPE}

# ---- Runtime ----
FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /app /app

# 8545 = JSON-RPC   30303 = P2P TCP
EXPOSE 8545 30303

ENTRYPOINT ["/app"]

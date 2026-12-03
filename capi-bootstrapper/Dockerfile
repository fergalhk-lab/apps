# Stage 1: build Go binary
# Context: repo root (docker build -f capi-bootstrapper/Dockerfile .)
FROM golang:1.26-alpine AS go-builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/capi-bootstrapper ./capi-bootstrapper/

# Stage 2: minimal runtime
FROM alpine:3.21
RUN apk add --no-cache ca-certificates
COPY --from=go-builder /out/capi-bootstrapper /usr/local/bin/capi-bootstrapper
ENTRYPOINT ["/usr/local/bin/capi-bootstrapper"]

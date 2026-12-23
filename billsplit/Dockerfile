# Stage 1: build frontend
# Context: repo root (docker build -f billsplit/Dockerfile .)
FROM node:22-alpine AS frontend-builder
WORKDIR /app/billsplit/frontend
COPY billsplit/frontend/package*.json ./
RUN npm ci
COPY billsplit/frontend/ ./
RUN npm run build

# Stage 2: build Go binary
FROM golang:1.26-alpine AS go-builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend-builder /app/billsplit/frontend/dist ./billsplit/frontend/dist
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/billsplit ./billsplit/ && \
    CGO_ENABLED=0 GOOS=linux go build -o /out/seed ./billsplit/cmd/seed/ && \
    CGO_ENABLED=0 GOOS=linux go build -o /out/fxrates-sync ./billsplit/cmd/fxrates-sync/ && \
    CGO_ENABLED=0 GOOS=linux go build -o /out/migrate-money ./billsplit/cmd/migrate-money/

# Stage 3: minimal runtime
FROM alpine:3.21
RUN apk add --no-cache ca-certificates
COPY --from=go-builder /out/billsplit /usr/local/bin/billsplit
COPY --from=go-builder /out/seed /usr/local/bin/seed
COPY --from=go-builder /out/fxrates-sync /usr/local/bin/fxrates-sync
COPY --from=go-builder /out/migrate-money /usr/local/bin/migrate-money
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/billsplit"]

# Build stage
FROM golang:alpine AS builder

RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /geazy-api ./cmd/api

# Run stage
FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

COPY --from=builder /geazy-api /app/geazy-api
COPY --from=builder /app/data/datasets /app/data/datasets

EXPOSE 8080

ENTRYPOINT ["/app/geazy-api"]

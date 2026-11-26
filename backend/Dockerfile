# syntax=docker/dockerfile:1
FROM golang:1.24-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOFLAGS=-mod=mod go build -o server ./cmd/server

FROM alpine:3.21
RUN adduser -D -u 1001 appuser
USER appuser
COPY --from=builder /app/server /usr/local/bin/server
EXPOSE 8080
CMD ["server"]

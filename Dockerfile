FROM golang:1.25.6 as builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o inventory-app .

FROM debian:bookworm-slim

WORKDIR /app
COPY --from=builder /app/inventory-app .
COPY --from=builder /app/templates ./templates

EXPOSE 8000

CMD ["./inventory-app"]
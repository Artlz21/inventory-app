FROM golang:1.25.6

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN go build -o inventory-app .

EXPOSE 8000

CMD ["./inventory-app"]
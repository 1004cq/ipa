FROM golang:1.22-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -o ipa-server .

FROM alpine:latest
RUN apk --no-cache add ca-certificates unzip
WORKDIR /root/
COPY --from=builder /app/ipa-server .

EXPOSE 8080
CMD ["./ipa-server"]

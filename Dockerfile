FROM golang:1.21-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
WORKDIR /app/cmd/gateway
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o gateway .

FROM alpine:3.18
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /root/
COPY --from=builder /app/cmd/gateway/gateway .
COPY --from=builder /app/configs/config.yaml ./configs/config.yaml

EXPOSE 8080
CMD ["./gateway", "/root/configs/config.yaml"]

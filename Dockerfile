# syntax=docker/dockerfile:1
# Build stage
FROM golang:1.24-alpine AS builder

RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags='-w -s' -o /bin/apigw ./cmd/gateway

# Runtime stage
FROM gcr.io/distroless/static:nonroot

COPY --from=builder /bin/apigw /usr/local/bin/apigw
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/

EXPOSE 8080 8081

USER nonroot:nonroot

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD ["/usr/local/bin/apigw", "--healthcheck"] || exit 1

ENTRYPOINT ["/usr/local/bin/apigw"]

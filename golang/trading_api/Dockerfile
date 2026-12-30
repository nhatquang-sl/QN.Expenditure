# docker build . --no-cache --progress plain -t go-trading-api:local -f golang/trading_api/Dockerfile
# docker run --rm go-trading-api:local

FROM golang:1.27-alpine3.24 AS build
WORKDIR /workspace

COPY golang/shared ./shared
# trading_bot owns the trading schema (sqlc reads it) and the test helpers.
COPY golang/trading_bot ./trading_bot
COPY golang/trading_api ./trading_api

WORKDIR /workspace/trading_api
RUN go mod download && go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1
RUN sqlc generate -f internal/database/sqlc.yaml
ARG VERSION=0.0.1
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /trading-api \
    ./cmd/main.go

FROM alpine:3.24
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /app
COPY --from=build /trading-api .
ARG VERSION=0.0.1
ENV VERSION=${VERSION}
EXPOSE 8080
ENTRYPOINT ["/app/trading-api"]

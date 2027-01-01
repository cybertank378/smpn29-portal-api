# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS builder

ARG SERVICE=gateway
WORKDIR /src

RUN apk add --no-cache ca-certificates git

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/app \
    ./cmd/${SERVICE}

FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S appgroup \
    && adduser -S appuser -G appgroup

ENV TZ=Asia/Jakarta

WORKDIR /app

COPY --from=builder /out/app /app/app

USER appuser

EXPOSE 8080

ENTRYPOINT ["/app/app"]

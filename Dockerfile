FROM golang:1.22-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /ai-reviewer ./cmd/reviewer

FROM alpine:3.19

RUN apk add --no-cache ca-certificates

COPY --from=builder /ai-reviewer /usr/local/bin/ai-reviewer

ENTRYPOINT ["/usr/local/bin/ai-reviewer"]
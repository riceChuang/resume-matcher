FROM golang:1.23-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o /resume-matcher ./cmd/server

FROM alpine:3.19

RUN apk --no-cache add ca-certificates tzdata

WORKDIR /app

COPY --from=builder /resume-matcher .
COPY config/ ./config/

RUN mkdir -p data credentials

EXPOSE 8080

ENTRYPOINT ["./resume-matcher"]

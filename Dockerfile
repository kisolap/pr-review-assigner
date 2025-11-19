FROM golang:1.25-alpine AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /pr-autoreviewer ./cmd/app

FROM alpine:3.18
RUN apk add --no-cache ca-certificates
COPY --from=builder /pr-autoreviewer /usr/local/bin/pr-autoreviewer
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/pr-autoreviewer"]
FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/messaging ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates && adduser -D -H app
WORKDIR /app
COPY --from=build /out/messaging /app/messaging
COPY web /app/web
RUN mkdir -p /app/data && chown -R app:app /app
USER app
ENV PORT=8080 DATA_FILE=/app/data/messaging.json
EXPOSE 8080
ENTRYPOINT ["/app/messaging"]

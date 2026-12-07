FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/api ./cmd/api && \
    CGO_ENABLED=0 go build -o /out/migrate ./cmd/migrate

FROM alpine:3.21
WORKDIR /app
RUN adduser -D -u 10001 app
COPY --from=build /out/api /out/migrate ./
USER app
EXPOSE 8080
ENTRYPOINT ["/app/api"]

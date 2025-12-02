# syntax=docker/dockerfile:1.6

FROM golang:1.22 AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /shorter-url cmd/server/main.go

FROM gcr.io/distroless/base-debian12:nonroot
WORKDIR /app
COPY --from=builder /shorter-url /app/shorter-url
ENV PORT=8080
EXPOSE 8080
ENTRYPOINT ["/app/shorter-url"]

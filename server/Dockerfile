FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/imserver ./cmd/imserver

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -g 10001 im \
    && adduser -D -u 10001 -G im im
COPY --from=build /out/imserver /app/imserver
USER 10001:10001
EXPOSE 8080 8081 9090 9091
ENTRYPOINT ["/app/imserver"]

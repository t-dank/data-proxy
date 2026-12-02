FROM golang:1.27-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -v -o data-proxy ./cmd/data-proxy

FROM alpine:3

RUN adduser -D -u 10001 data-proxy \
	&& mkdir -p /var/lib/data-proxy \
	&& chown 10001 /var/lib/data-proxy

VOLUME /var/lib/data-proxy

USER 10001

COPY --from=builder /app/data-proxy /data-proxy

EXPOSE 8080 9090

ENTRYPOINT ["/data-proxy"]
CMD ["-config", "/etc/data-proxy/config.yaml"]

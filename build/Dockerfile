FROM golang:1.25-alpine AS builder

WORKDIR /src

COPY go.mod go.sum* ./
RUN go mod download

COPY . .

ARG LDFLAGS
RUN CGO_ENABLED=0 go build -ldflags "$LDFLAGS" -o /out/anti-bruteforce ./cmd/anti-bruteforce

FROM alpine:3.22

COPY --from=builder /out/anti-bruteforce /usr/local/bin/anti-bruteforce
COPY configs/config.yaml /etc/anti-bruteforce/config.yaml

RUN adduser -D -H app
USER app

EXPOSE 50051

ENTRYPOINT ["anti-bruteforce"]
CMD ["-config", "/etc/anti-bruteforce/config.yaml"]

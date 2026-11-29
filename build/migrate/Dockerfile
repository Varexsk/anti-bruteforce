FROM golang:1.25-alpine AS build

RUN CGO_ENABLED=0 go install github.com/pressly/goose/v3/cmd/goose@v3.27.0

FROM alpine:3.22

COPY --from=build /go/bin/goose /usr/local/bin/goose
COPY migrations /migrations

RUN adduser -D -H app
USER app

ENTRYPOINT ["sh", "-c", "goose -dir /migrations postgres \"$DATABASE_DSN\" up"]

FROM golang:1.25-alpine

RUN go install github.com/pressly/goose/v3/cmd/goose@v3.27.0

COPY migrations /migrations

ENTRYPOINT ["sh", "-c", "goose -dir /migrations postgres \"$DATABASE_DSN\" up"]

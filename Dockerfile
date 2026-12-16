FROM golang:1.26-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/trans-pulse-api ./cmd/api && \
    CGO_ENABLED=0 go build -o /out/trans-pulse-gen ./cmd/gen && \
	CGO_ENABLED=0 go build -o /out/trans-pulse-createadmin ./cmd/createadmin && \
    CGO_ENABLED=0 go build -o /out/gps-emulator ./cmd/gps-emulator && \
    go install github.com/pressly/goose/v3/cmd/goose@v3.26.0

FROM alpine:3.22
RUN adduser -D -u 10001 app
COPY --from=build /out/gps-emulator /usr/local/bin/gps-emulator
COPY --from=build /out/trans-pulse-api /usr/local/bin/trans-pulse-api
COPY --from=build /out/trans-pulse-gen /usr/local/bin/trans-pulse-gen
COPY --from=build /out/trans-pulse-createadmin /usr/local/bin/trans-pulse-createadmin
COPY --from=build /go/bin/goose /usr/local/bin/goose
COPY --from=build /src/migrations /migrations
USER app
ENTRYPOINT ["/usr/local/bin/trans-pulse-api"]

FROM golang:1.26 AS build
WORKDIR /src/user-service
COPY user-service/go.mod user-service/go.sum ./
RUN go mod download
COPY user-service/ ./
RUN go test -mod=readonly ./... && CGO_ENABLED=0 go build -mod=readonly -trimpath -o /out/user-service ./cmd/server

FROM alpine:3.23
COPY --from=build /out/user-service /usr/local/bin/user-service
USER 65534:65534
EXPOSE 8081 9091
ENTRYPOINT ["/usr/local/bin/user-service"]

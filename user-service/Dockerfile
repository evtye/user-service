FROM golang:1.26 AS build
WORKDIR /src/user-service
COPY proto/go.mod proto/go.sum /src/proto/
COPY user-service/go.mod user-service/go.sum ./
RUN go mod download
COPY proto/users/ /src/proto/users/
COPY user-service/ ./
RUN cd /src/proto && go test -mod=readonly ./...
RUN go test -mod=readonly ./... && CGO_ENABLED=0 go build -mod=readonly -trimpath -o /out/user-service ./cmd/server

FROM alpine:3.23 AS swagger
ADD --checksum=sha256:685a2b38b5d6eab2dbc096a8596db11cc7409cdb671d2e3bec8f9b017d0d566b \
    https://registry.npmjs.org/swagger-ui-dist/-/swagger-ui-dist-5.36.0.tgz /tmp/swagger-ui.tgz
RUN mkdir -p /out/swagger-ui && tar -xzf /tmp/swagger-ui.tgz -C /out/swagger-ui --strip-components=1 \
    package/swagger-ui.css package/swagger-ui-bundle.js package/LICENSE package/swagger-ui-bundle.js.LICENSE.txt

FROM alpine:3.23
COPY --from=build /out/user-service /usr/local/bin/user-service
COPY --from=swagger /out/swagger-ui /usr/share/swagger-ui
USER 65534:65534
EXPOSE 8081 9091
ENTRYPOINT ["/usr/local/bin/user-service"]

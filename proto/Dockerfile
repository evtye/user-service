FROM golang:1.26
RUN apt-get update && apt-get install -y --no-install-recommends protobuf-compiler \
    && test "$(protoc --version)" = "libprotoc 3.21.12" \
    && rm -rf /var/lib/apt/lists/*
RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.10 \
    && go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1
WORKDIR /proto
ENTRYPOINT ["protoc"]

.PHONY: up down build logs

up:
	docker compose up --build -d

down:
	docker compose down

build:
	docker compose build

logs:
	docker compose logs -f

.PHONY: test-user
test-user:
	docker compose -f docker-compose.yml -f docker-compose.test.yml run --build --rm -T user-tests

.PHONY: proto
proto:
	docker build -t training-proto-tools -f proto/Dockerfile proto
	docker run --rm --user "$(shell id -u):$(shell id -g)" -v "$(CURDIR)/proto:/proto" training-proto-tools --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative users/v1/user.proto

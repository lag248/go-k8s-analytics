IMAGE ?= docker.io/library/go-stream-analytics:0.1.0

.PHONY: test evaluate build image deploy clean

test:
	go test ./...

evaluate:
	go run ./cmd/evaluate

build:
	mkdir -p bin
	CGO_ENABLED=0 go build -o bin/server ./cmd/server

image:
	podman build -t $(IMAGE) .

deploy:
	kubectl apply -f k8s/redis.yaml
	kubectl apply -f k8s/app.yaml
	kubectl apply -f k8s/hpa.yaml

clean:
	rm -rf bin

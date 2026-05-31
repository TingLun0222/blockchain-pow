.PHONY: build up logs down reset status test tidy

## Docker targets -------------------------------------------------------

build:
	docker compose build

up:
	docker compose up -d

logs:
	docker compose logs -f

down:
	docker compose down

reset: down
	docker compose down -v
	docker compose up -d --build

## Query each node's current block height --------------------------------

status:
	@echo "=== Block Heights ==="
	@for svc in "miner:8545" "full_node_1:8546" "full_node_2:8547" "light_node:8548"; do \
		name=$$(echo $$svc | cut -d: -f1); \
		port=$$(echo $$svc | cut -d: -f2); \
		result=$$(curl -sf -X POST http://localhost:$$port/rpc \
			-H "Content-Type: application/json" \
			-d '{"jsonrpc":"2.0","method":"eth_blockNumber","params":[],"id":1}' \
			2>/dev/null | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('result','?'))" 2>/dev/null || echo "unreachable"); \
		echo "  $$name: $$result"; \
	done

## Local development -----------------------------------------------------

tidy:
	go mod tidy

test:
	go test ./... -v -timeout 60s

build-local:
	go build ./cmd/fullnode
	go build ./cmd/miner
	go build ./cmd/lightnode

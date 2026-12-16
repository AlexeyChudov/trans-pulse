.PHONY: up demo test backup
up:
	bash scripts/start.sh
demo:
	bash scripts/demo.sh
test:
	go test ./...
backup:
	bash scripts/backup.sh

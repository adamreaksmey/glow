.PHONY: test race vet fmt bench tidy check

GO ?= go
GO_TEST_FLAGS ?= -count=1

test:
	$(GO) test $(GO_TEST_FLAGS) ./...

race:
	$(GO) test $(GO_TEST_FLAGS) -race ./...

vet:
	$(GO) vet ./...

fmt:
	@files="$$(gofmt -l .)"; \
	if [ -n "$$files" ]; then \
		echo "gofmt needed on:"; echo "$$files"; exit 1; \
	fi

bench:
	$(GO) test -run=^$$ -bench=. -benchmem ./...

tidy:
	$(GO) mod tidy

check: fmt vet test race

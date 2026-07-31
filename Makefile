.PHONY: test race vet fmt bench fuzz fuzz-long tidy check modules

GO ?= go
GO_TEST_FLAGS ?= -count=1
FUZZ_TIME ?= 5s

# Root module plus every integration submodule (each has its own go.mod).
MODULES := . \
	./integrations/gin \
	./integrations/echo \
	./integrations/fiber \
	./integrations/chi \
	./integrations/cobra \
	./integrations/bubbletea \
	./integrations/otel

test:
	@for mod in $(MODULES); do \
		echo "test $$mod"; \
		(cd $$mod && $(GO) test $(GO_TEST_FLAGS) ./...) || exit 1; \
	done

race:
	@for mod in $(MODULES); do \
		echo "race $$mod"; \
		(cd $$mod && $(GO) test $(GO_TEST_FLAGS) -race ./...) || exit 1; \
	done

vet:
	@for mod in $(MODULES); do \
		echo "vet $$mod"; \
		(cd $$mod && $(GO) vet ./...) || exit 1; \
	done

fmt:
	@files="$$(gofmt -l .)"; \
	if [ -n "$$files" ]; then \
		echo "gofmt needed on:"; echo "$$files"; exit 1; \
	fi

bench:
	$(GO) test -run=^$$ -bench=. -benchmem ./...

# Seed corpus only (fast CI). Use fuzz-long for timed fuzzing locally.
fuzz:
	$(GO) test $(GO_TEST_FLAGS) -run='^Fuzz' ./...

fuzz-long:
	$(GO) test -run=^$$ -fuzz=FuzzEncodeEntryJSON -fuzztime=$(FUZZ_TIME) .
	$(GO) test -run=^$$ -fuzz=FuzzFormatDevelopment -fuzztime=$(FUZZ_TIME) .
	$(GO) test -run=^$$ -fuzz=FuzzFieldFormatValue -fuzztime=$(FUZZ_TIME) .
	$(GO) test -run=^$$ -fuzz=FuzzLoggerHandlers -fuzztime=$(FUZZ_TIME) .

tidy:
	@for mod in $(MODULES); do \
		echo "tidy $$mod"; \
		(cd $$mod && $(GO) mod tidy) || exit 1; \
	done

check: fmt vet test race fuzz

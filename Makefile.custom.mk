
##@ Ginkgo

.PHONY: ginkgo-run
ginkgo-run: ## Runs ginkgo against the test suites.
	@echo "====> $@"
	ginkgo --skip-package /X -v ./...

.PHONY: ginkgo-lint
ginkgo-lint: ## Runs ginkgolinter.
	@echo "====> $@"
	ginkgolinter --suppress-async-assertion=true ./...

# ginkgo runs one `go test -c` per suite, so `go build` first compiles what they
# share only once.
.PHONY: build-tests
build-tests: export GOOS = linux
build-tests: export GOARCH = amd64
build-tests: export CGO_ENABLED = 0
build-tests: ## Builds the test binaries and the ginkgo runner for the container image.
	@echo "====> $@"
	GOOS= GOARCH= go build -o bin/ginkgo-host github.com/onsi/ginkgo/v2/ginkgo
	go build ./...
	bin/ginkgo-host build --compilers=2 --ldflags="-s -w" -r ./providers
	rm bin/ginkgo-host
	go build -ldflags="-s -w" -o bin/ginkgo github.com/onsi/ginkgo/v2/ginkgo

.PHONY: pack-tests
pack-tests: ## Packs the test binaries and their test data for the container image.
	@echo "====> $@"
	tar -cf - bin providers | zstd -T4 -3 --long=27 -f -o tests.tar.zst

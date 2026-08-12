.PHONY: help build test unit-test integration-test lint fmt schema gen-sdk clean

# The integration stack previews against the real AWS provider, which requires
# credentials to initialise even for a preview. These stubs keep the check
# credential-free; nothing is ever applied.
INTEGRATION_ENV = PULUMI_CONFIG_PASSPHRASE=integration

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

build: ## Compile the plugin
	go build ./...

unit-test: ## Run unit and graph-shape tests
	go test ./... -race

test: unit-test integration-test ## Run the whole suite

integration-test: ## Preview a real consumer program through `pulumi package add`
	$(INTEGRATION_ENV) pulumi -C tests/integration stack select dev --create --non-interactive
	$(INTEGRATION_ENV) pulumi -C tests/integration config set aws:region eu-west-1 --non-interactive
	$(INTEGRATION_ENV) pulumi -C tests/integration config set aws:accessKey test --non-interactive
	$(INTEGRATION_ENV) pulumi -C tests/integration config set aws:secretKey test --secret --non-interactive
	$(INTEGRATION_ENV) pulumi -C tests/integration config set aws:skipCredentialsValidation true --non-interactive
	$(INTEGRATION_ENV) pulumi -C tests/integration config set aws:skipMetadataApiCheck true --non-interactive
	$(INTEGRATION_ENV) pulumi -C tests/integration config set aws:skipRequestingAccountId true --non-interactive
	$(INTEGRATION_ENV) pulumi -C tests/integration preview --non-interactive

lint: ## Run golangci-lint
	golangci-lint run

fmt: ## Format the code
	go fmt ./...

schema: ## Print the generated Pulumi schema
	pulumi package get-schema .

gen-sdk: ## Generate SDKs for every supported language into ./sdk
	pulumi package gen-sdk . --language all --out sdk

clean: ## Remove build and test artefacts
	rm -rf sdk sdks tests/integration/sdks coverage.out coverage.html
	go clean -testcache

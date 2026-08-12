.PHONY: help build plugin test unit-test integration-test lint fmt generate generate-schema generate-go-sdk schema-check sdk-check gen-sdk clean

PLUGIN_NAME = pulumi-resource-components
GO_SDK_DIR = sdk/go/components
GO_SDK_MODULE = github.com/charlesbalderson/pulumi-components/sdk/go/components

# The integration stack previews against the real AWS provider, which requires
# credentials to initialise even for a preview. These stubs keep the check
# credential-free; nothing is ever applied.
INTEGRATION_ENV = PULUMI_CONFIG_PASSPHRASE=integration

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

build: ## Compile the plugin
	go build ./...

plugin: ## Build the executable plugin into ./bin
	mkdir -p bin
	go build -o bin/$(PLUGIN_NAME) .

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

generate: generate-schema generate-go-sdk ## Regenerate committed package artifacts

generate-schema: ## Regenerate schema.json
	@schema_tmp=$$(mktemp); \
	trap 'rm -f "$$schema_tmp"' EXIT; \
	pulumi package get-schema . > "$$schema_tmp"; \
	mv "$$schema_tmp" schema.json

generate-go-sdk: generate-schema ## Regenerate the committed Go SDK
	rm -rf sdk/go
	pulumi package gen-sdk schema.json --language go --out sdk
	cd $(GO_SDK_DIR) && go mod init $(GO_SDK_MODULE) && go mod edit -go=1.25.11 && go mod tidy

schema-check: ## Verify schema.json matches the provider
	@schema_tmp=$$(mktemp); \
	trap 'rm -f "$$schema_tmp"' EXIT; \
	pulumi package get-schema . > "$$schema_tmp"; \
	diff -u schema.json "$$schema_tmp"

sdk-check: ## Verify the committed Go SDK matches schema.json
	@sdk_tmp=$$(mktemp -d); \
	trap 'rm -rf "$$sdk_tmp"' EXIT; \
	pulumi package gen-sdk schema.json --language go --out "$$sdk_tmp"; \
	diff -ru --exclude=go.mod --exclude=go.sum $(GO_SDK_DIR) "$$sdk_tmp/go/components"

gen-sdk: ## Generate SDKs for every supported language into ./sdk
	pulumi package gen-sdk schema.json --language all --out sdk

clean: ## Remove build and test artefacts
	rm -rf bin sdks tests/integration/sdks coverage.out coverage.html
	go clean -testcache

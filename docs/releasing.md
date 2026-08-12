# Releasing

Releases publish one Pulumi package containing every component in this repository. A release
creates plugin archives for Linux, macOS, and Windows on amd64 and arm64; publishes SDKs for
Node.js, Python, Go, .NET, and Java; and attaches the schema and checksums to a GitHub release.

## One-time setup

Create a protected GitHub environment named `release` and add these environment secrets:

| Secret | Used for |
|---|---|
| `NPM_TOKEN` | `@charlesbalderson/pulumi-components` on npm |
| `PYPI_TOKEN` | `charlesbalderson-components` on PyPI |
| `NUGET_PUBLISH_KEY` | `Charlesbalderson.Components` on NuGet |
| `MAVEN_USERNAME` | Maven Central publishing account |
| `MAVEN_PASSWORD` | Maven Central publishing token/password |
| `MAVEN_SIGNING_KEY` | ASCII-armored in-memory PGP private key |
| `MAVEN_SIGNING_PASSWORD` | PGP key passphrase |

The npm account must control the `@charlesbalderson` scope. Maven Central must verify the
`io.github.charlesbalderson` namespace through the matching GitHub account before the first
release. Configure every credential before pushing a tag; the workflow checks them before
publishing any registry-backed language SDK.

Protect `main` and require every job in the `test` workflow before merging.

## Publish a version

1. Update `version` in `main.go`.
2. Run `make generate` and commit the resulting `schema.json` and Go SDK changes.
3. Open and merge a pull request. Confirm the complete `test` workflow passes.
4. Tag the merge commit and push the tag:

   ```bash
   git tag v0.1.0
   git push origin v0.1.0
   ```

The release workflow validates the tag against `schema.json`. Do not move or reuse a published
version tag. The Go SDK receives the additional tag `sdk/go/components/v0.1.0` automatically.

## Add the package to the public Pulumi Registry

After the first release and every SDK package are visible publicly, open a pull request against
[`pulumi/registry`](https://github.com/pulumi/registry) adding this entry to
`community-packages/package-list.json`:

```json
{
  "repoSlug": "charlesbalderson/pulumi-components",
  "schemaFile": "schema.json"
}
```

The Registry reads `docs/_index.md`, `docs/installation-configuration.md`, and `schema.json`
from this repository. Address its automated fact-sheet findings in this repository, then comment
`/check` on the Registry pull request to re-run validation.

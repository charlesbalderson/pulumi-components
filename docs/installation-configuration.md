---
title: Pulumi AWS Components Installation & Configuration
meta_desc: Install Pulumi AWS Components and configure AWS credentials.
layout: package
---

# Pulumi AWS Components Installation & Configuration

## Node.js

```bash
npm install @charlesbalderson/pulumi-components
```

Package: [npm](https://www.npmjs.com/package/@charlesbalderson/pulumi-components)

## Python

```bash
pip install charlesbalderson-components
```

Package: [PyPI](https://pypi.org/project/charlesbalderson-components/)

## Go

```bash
go get github.com/charlesbalderson/pulumi-components/sdk/go/components
```

Package: [pkg.go.dev](https://pkg.go.dev/github.com/charlesbalderson/pulumi-components/sdk/go/components)

## .NET

```bash
dotnet add package Charlesbalderson.Components
```

Package: [NuGet](https://www.nuget.org/packages/Charlesbalderson.Components)

## Java

Maven coordinates: `io.github.charlesbalderson:components`

Package: [Maven Central](https://central.sonatype.com/artifact/io.github.charlesbalderson/components)

## YAML and local packages

YAML programs can generate an SDK directly from a tagged source release:

```yaml
packages:
  components: github.com/charlesbalderson/pulumi-components@v0.1.0
```

For local development, replace the Git source with the path to a checkout:

```bash
pulumi package add ../pulumi-components
```

## AWS configuration

The components use the Pulumi AWS provider and support its standard configuration. At a
minimum, select an AWS region:

```bash
pulumi config set aws:region eu-west-1
```

Authenticate with the AWS CLI, environment variables, workload identity, or another method
supported by the AWS provider. Avoid storing long-lived credentials in Pulumi configuration.

See the [Pulumi AWS installation guide](https://www.pulumi.com/registry/packages/aws/installation-configuration/)
for the complete authentication and provider configuration reference.

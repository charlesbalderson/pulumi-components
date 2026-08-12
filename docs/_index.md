---
title: Pulumi AWS Components
meta_desc: Build production-ready AWS networking with reusable Pulumi components.
layout: package
---

# Pulumi AWS Components

Pulumi AWS Components provides reusable, multi-language components for AWS infrastructure.
The first component creates a VPC with subnets, route tables, gateways, network ACLs, IPv6,
VPN connectivity, and zonal or regional NAT gateways.

## TypeScript

```typescript
import * as components from "@charlesbalderson/pulumi-components";

const network = new components.aws.Vpc("network", {
    name: "my-vpc",
    cidr: "10.0.0.0/16",
    azs: ["eu-west-1a", "eu-west-1b", "eu-west-1c"],
    public: { cidrs: ["10.0.101.0/24", "10.0.102.0/24", "10.0.103.0/24"] },
    private: { cidrs: ["10.0.1.0/24", "10.0.2.0/24", "10.0.3.0/24"] },
    natGateway: { strategy: "OnePerAz" },
});
```

## Python

```python
from charlesbalderson_components import aws

network = aws.Vpc("network",
    name="my-vpc",
    cidr="10.0.0.0/16",
    azs=["eu-west-1a", "eu-west-1b", "eu-west-1c"],
    public={"cidrs": ["10.0.101.0/24", "10.0.102.0/24", "10.0.103.0/24"]},
    private={"cidrs": ["10.0.1.0/24", "10.0.2.0/24", "10.0.3.0/24"]},
    nat_gateway={"strategy": "OnePerAz"})
```

## Go

```go
package main

import (
	componentaws "github.com/charlesbalderson/pulumi-components/sdk/go/components/aws"
	componentvpc "github.com/charlesbalderson/pulumi-components/sdk/go/components/vpc"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

func main() {
	pulumi.Run(func(ctx *pulumi.Context) error {
		cidr := "10.0.0.0/16"
		_, err := componentaws.NewVpc(ctx, "network", &componentaws.VpcArgs{
			Name: "my-vpc",
			Cidr: &cidr,
			Azs: pulumi.StringArray{pulumi.String("eu-west-1a"), pulumi.String("eu-west-1b")},
			Private: componentvpc.PrivateSubnetSpecArgs{
				Cidrs: pulumi.StringArray{pulumi.String("10.0.1.0/24"), pulumi.String("10.0.2.0/24")},
			},
		})
		return err
	})
}
```

## .NET

```csharp
using Pulumi;
using Components = Charlesbalderson.Components;

return await Deployment.RunAsync(() =>
{
    var network = new Components.Aws.Vpc("network", new()
    {
        Name = "my-vpc",
        Cidr = "10.0.0.0/16",
        Azs = { "eu-west-1a", "eu-west-1b" },
        Private = new Components.Vpc.Inputs.PrivateSubnetSpecArgs
        {
            Cidrs = { "10.0.1.0/24", "10.0.2.0/24" },
        },
    });
});
```

## Java

```java
import io.github.charlesbalderson.components.aws.Vpc;
import io.github.charlesbalderson.components.aws.VpcArgs;
import com.pulumi.Pulumi;

public class App {
    public static void main(String[] args) {
        Pulumi.run(ctx -> new Vpc("network", VpcArgs.builder()
            .name("my-vpc")
            .cidr("10.0.0.0/16")
            .azs("eu-west-1a", "eu-west-1b")
            .build()));
    }
}
```

## YAML

```yaml
packages:
  components: github.com/charlesbalderson/pulumi-components@v0.1.0

resources:
  network:
    type: components:aws:Vpc
    properties:
      name: my-vpc
      cidr: 10.0.0.0/16
      azs: [eu-west-1a, eu-west-1b]
      private:
        cidrs: [10.0.1.0/24, 10.0.2.0/24]
```

See the [VPC guide](https://github.com/charlesbalderson/pulumi-components/blob/main/docs/vpc.md)
for the complete configuration reference and NAT gateway guidance.

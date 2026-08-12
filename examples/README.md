# Examples

Each example is a self-contained Pulumi YAML program. Point it at a released version:

```yaml
packages:
  components: github.com/charlesbalderson/pulumi-components@v0.1.0
```

or at a local checkout while developing:

```bash
pulumi package add ../..
```

| Example | Shows |
|---|---|
| [`simple`](simple/) | The smallest useful VPC: public and private subnets, one NAT gateway per AZ. |
| [`regional-nat`](regional-nat/) | Egress with **no public subnets**, using an AWS regional NAT gateway. |
| [`complete`](complete/) | All seven subnet families, network ACLs, IPv6, and default-resource adoption. |

None of these apply anything by themselves — run `pulumi preview` first and read the plan.
Note that NAT gateways cost roughly $32/month each plus data processing, so `simple` and
`complete` are not free to run.

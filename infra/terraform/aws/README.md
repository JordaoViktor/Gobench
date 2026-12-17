# Optional AWS scaffold (study-only — not provisioned by default)

This directory defines an **optional staging cloud runtime** for the GoBench API on
AWS ECS Fargate behind an ALB, with ECR, CloudWatch logs, a dedicated VPC/NAT, and
restricted ingress. The Next.js frontend is intended for Vercel (see
`docs/runbooks/cloud-deploy.md`).

GoBench is **local-first and not an anonymous public load-testing service**. Public
hosting requires separate design review, ownership verification, authentication,
quotas, abuse prevention, and egress controls; this scaffold exists for study and
must not be exposed publicly without those controls. Nothing is applied
automatically. Run `terraform plan` first and review cost/security; do **not** run
`terraform apply` unless you explicitly decide to pay and have reviewed the risks.

## What it creates
- Dedicated VPC (2 AZs, public ALB subnets, private task subnets, one NAT EIP/gateway)
- ECR repository (`gobench-<env>-api`) with scan-on-push and 10-image lifecycle
- ECS Fargate cluster, service and task definition for the GoBench API (`Dockerfile.api`)
- ALB HTTP :80 → API :8080 (add ACM/TLS and restrict ingress before any real use)
- CloudWatch log group with 14-day default retention
- Least-privilege ECS execution role and empty task role
- No Redis, database, or Secrets Manager entries: the MVP needs none. SQLite history
  uses ephemeral `/tmp/gobench-history.db` in this scaffold (see Persistence below).

## Variables
Copy `terraform.tfvars.example` to `terraform.tfvars` (gitignored) or pass
`TF_VAR_*` from CI/secret storage. Required: `api_image` (prefer an ECR digest) and
`web_origin` (exact Vercel production/preview origin). `allowed_ingress_cidrs` defaults
to `0.0.0.0/0` for validation only — restrict it for any shared environment.
`extra_allowed_hosts` adds custom exact Host header values.

## Engine safety in this scaffold
- `GOBENCH_ALLOW_LOCAL=false`: local development origins (fixture/demo) are disabled
  in the cloud task; default SSRF policy denies private, loopback, link-local,
  multicast, reserved, and metadata addresses.
- `GOBENCH_ALLOWED_ORIGINS` is set to `var.web_origin`; CORS is not permissive and no
  `Access-Control-Allow-Origin` wildcard is returned.
- `GOBENCH_ALLOWED_HOSTS` includes loopback names, the ALB DNS name, and
  `extra_allowed_hosts` (DNS rebinding protection).
- `GOBENCH_METRICS_ENABLED=false` and `GOBENCH_PPROF_ADDR` is unset in cloud. If you
  enable metrics later, scrape privately or restrict routing/auth on the ALB.
- Tasks use private subnets with a NAT gateway so outbound requests can reach
  authorized public targets. Do not route the API publicly without additional abuse,
  quota, and target-ownership controls.

## Build and push the API image
```bash
docker build -f Dockerfile.api -t <ecr>/gobench-staging-api:<sha> .
# authenticate/push to ECR, then set api_image to the immutable digest
```

## Persistence (history)
The scaffold stores SQLite history at `/tmp/gobench-history.db` inside the task, so
baseline history is lost when a task is replaced. Durable history would require a
separate design (EFS mount/access point on Fargate or a managed database), which is
not provisioned here.

## Rough monthly cost (us-east-1, verify current AWS pricing)
- NAT Gateway + EIP + data: ~$33+
- ALB: ~$18+ (LCU varies)
- Fargate API 0.25 vCPU/0.5 GiB: ~$10-20 depending on runtime
- ECR/CloudWatch: a few dollars at low volume
- Vercel plan is separate (free/paid tiers vary)
Total baseline is materially non-zero; this is why nothing is provisioned by default.

## Guardrails
- TLS/ACM on ALB is not configured here; restrict `allowed_ingress_cidrs` or terminate
  TLS before exposing to real users. Prefer private ALB/VPN/WAF for internal testing.
- Do not enable `GOBENCH_ALLOW_LOCAL` or add private CIDRs to the allowlist in cloud.
- No authentication exists in the local MVP; public exposure needs separate auth,
  ownership verification, quotas, abuse prevention, and egress restrictions.
- TODO hardening: private ALB/VPN, WAF, rate limiting/quotas, authentication,
  remote state with locking, image signing, durable history design, HTTPS listener.
- Teardown: `terraform destroy` after reviewing resources/state; ECR images and log
  retention are billable until removed.

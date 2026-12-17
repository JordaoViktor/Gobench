# Cloud deployment runbook (optional — guarded, nothing provisioned by default)

> **Study-only guardrail:** this repo does not include any deploy/apply automation.
> CI only validates Terraform (`fmt`, `init -backend=false`, `validate`) without
> cloud credentials and builds Docker images locally without pushing. Do **not** run
> `terraform apply`, create cloud accounts/resources, or connect a paid Vercel/AWS
> project unless you explicitly decide to pay. Keep everything local for study, and
> do not expose GoBench publicly: it is a local-first tool that sends real requests
> and is **not an anonymous public load-testing service** (see `docs/security.md`).
>
> Public hosting requires a separate design review covering authentication, target
> ownership verification, quotas, abuse prevention, network egress controls, TLS, and
> target policy/allowlist moderation. This scaffold is intentionally study-only.

Prerequisites require explicit owner approval and accounts: AWS account with
credentials/OIDC and Vercel account. No cloud resource is created by the repo, CI,
or Terraform without running commands manually. Do not put secrets in git, Vercel
public env, or Terraform tfvars committed.

## 1. AWS runtime (Terraform scaffold in `infra/terraform/aws`)

1. Review `infra/terraform/aws/README.md`, cost notes, `variables.tf`, and
   `terraform.tfvars.example`.
2. Prefer remote encrypted state (`backend.tf.example`) and pass sensitive values via
   `TF_VAR_*`/secret storage; never commit `terraform.tfvars` or state. This scaffold
   creates no application secrets (GoBench MVP needs none).
3. Run `terraform init` (with backend), then `terraform plan` — review every change
   and cost. Apply only after explicit approval and payment decision.
4. Build and push the API image using the existing multi-stage Dockerfile:
   `docker build -f Dockerfile.api -t <ecr>/gobench-staging-api:<sha> .`
   Authenticate to ECR, push, and set `api_image` to the immutable digest.
5. Configure `web_origin` to the exact Vercel production or preview origin. The task
   definition sets `GOBENCH_ALLOWED_ORIGINS=web_origin`, keeps
   `GOBENCH_ALLOW_LOCAL=false`, and allowlists loopback names, the ALB DNS name, and
   optional `extra_allowed_hosts` for the `Host` header policy.
6. Keep the default engine SSRF policy: private, loopback, link-local, multicast,
   reserved, and metadata addresses remain denied; redirects and environment proxies
   stay disabled. Do not enable local development mode in cloud. Tasks use private
   subnets with a NAT gateway for authorized outbound requests.
7. Before any real use, restrict `allowed_ingress_cidrs`, add ACM/TLS (the scaffold
   ships HTTP :80 only for validation), and add authentication/quotas/abuse controls
   at the edge. Without those controls, do not expose the engine.
8. Run a staging smoke against an endpoint you own and are authorized to test:
   `GET <api_url>/healthz`, then `POST <api_url>/api/v1/runs` with
   `{"authorized": true, ...}` and follow the run via SSE or polling. Verify logs and
   metrics in CloudWatch. Roll back by redeploying the previous task definition/image.
9. Note: SQLite history is ephemeral at `/tmp/gobench-history.db` in this scaffold;
   durable history requires a separate EFS or managed database decision (not
   provisioned). `/metrics` stays disabled in cloud by default; if enabled later,
   scrape privately or protect the path with ALB routing/auth.

## 2. Vercel frontend previews

1. Import the repo in Vercel; set root directory `web` (Next.js is auto-detected).
   Add `vercel.json` only if needed.
2. Environment variables (per Preview/Production scope):
   - `GOBENCH_API_URL`: the staging API ALB URL (server-side proxy target; never do
     browser-direct API calls from Vercel public env)
   - `GOBENCH_DEMO_URL`: optional label/URL shown by "Use demo endpoint"; the demo
     fixture is local-only, so in cloud leave it pointing to an authorized endpoint
     you own or hide/avoid the demo button expectation.
   - Never put secrets in Vercel public env; this MVP has no server secrets.
3. Preview guardrails:
   - Point Preview `GOBENCH_API_URL` to a staging API, never production unless
     intentionally testing.
   - Set the staging API `GOBENCH_ALLOWED_ORIGINS` to the exact Vercel preview origin
     (Vercel preview URLs vary by branch; configure per environment or use a fixed
     staging alias). CORS/origin checks are exact allowlists, not wildcards.
   - Enable Vercel Deployment Protection/Preview Authentication for private previews.
   - Only promote to production after CI is green and explicit human approval.
4. Rollback: Vercel instant rollback to a prior deployment; rotate any keys if leaked.
5. If demoing offline, keep the local path (`make dev`, fixture on `127.0.0.1:8081`)
   instead of cloud.

## 3. Teardown

- `terraform destroy` after reviewing resources/state; confirm ECR images, NAT,
  ALB, and CloudWatch log retention stop billing.
- Remove the Vercel project/env only when data retention is not needed. Local `.env`
  and SQLite history files stay gitignored.

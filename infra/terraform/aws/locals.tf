locals {
  name = "${var.project_name}-${var.environment}"
  common_tags = merge(
    {
      Project     = var.project_name
      Environment = var.environment
      ManagedBy   = "terraform"
    },
    var.tags
  )

  # GoBench is local-first; this scaffold intentionally keeps local dev mode
  # disabled and blocks private/loopback/metadata targets via the engine policy.
  api_environment = [
    { name = "API_ADDR", value = "0.0.0.0:8080" },
    { name = "GOBENCH_ALLOW_LOCAL", value = "false" },
    { name = "GOBENCH_ALLOWED_ORIGINS", value = var.web_origin },
    {
      name  = "GOBENCH_ALLOWED_HOSTS",
      value = join(",", concat(["localhost", "127.0.0.1", "::1", aws_lb.api.dns_name], var.extra_allowed_hosts))
    },
    { name = "GOBENCH_DB_PATH", value = "/tmp/gobench-history.db" },
    { name = "GOBENCH_METRICS_ENABLED", value = "false" },
  ]
}

output "api_url" {
  description = "Public ALB HTTP endpoint (add ACM/TLS and restrict ingress before production)."
  value       = "http://${aws_lb.api.dns_name}"
}

output "api_health_url" {
  description = "Liveness endpoint behind the ALB."
  value       = "http://${aws_lb.api.dns_name}/healthz"
}

output "ecr_repository_url" {
  description = "ECR repository for the GoBench API image."
  value       = aws_ecr_repository.api.repository_url
}

output "ecs_cluster_name" {
  description = "ECS cluster name."
  value       = aws_ecs_cluster.main.name
}

output "api_service_name" {
  description = "ECS service name for the GoBench API."
  value       = aws_ecs_service.api.name
}

output "task_execution_role_arn" {
  description = "ECS task execution role ARN."
  value       = aws_iam_role.task_execution.arn
}

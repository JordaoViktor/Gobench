variable "project_name" {
  description = "Short lowercase project identifier used in resource names."
  type        = string
  default     = "gobench"
  validation {
    condition     = can(regex("^[a-z0-9-]+$", var.project_name)) && length(var.project_name) <= 24
    error_message = "project_name must be lowercase alphanumeric/hyphen and <= 24 chars."
  }
}

variable "environment" {
  description = "Deployment environment name."
  type        = string
  default     = "staging"
  validation {
    condition     = contains(["dev", "staging", "prod"], var.environment)
    error_message = "environment must be dev, staging or prod."
  }
}

variable "aws_region" {
  description = "AWS region for the optional API runtime."
  type        = string
  default     = "us-east-1"
}

variable "vpc_cidr" {
  description = "CIDR block for the dedicated VPC."
  type        = string
  default     = "10.30.0.0/16"
}

variable "allowed_ingress_cidrs" {
  description = "CIDRs allowed to reach the public HTTP listener. Restrict before any expose; GoBench is local-first."
  type        = list(string)
  default     = ["0.0.0.0/0"]
}

variable "api_image" {
  description = "Immutable container image URI for the GoBench API (ECR digest recommended)."
  type        = string
}

variable "api_cpu" {
  description = "Fargate CPU units for the API task."
  type        = number
  default     = 256
}

variable "api_memory" {
  description = "Fargate memory (MiB) for the API task."
  type        = number
  default     = 512
}

variable "api_desired_count" {
  description = "Desired API task count."
  type        = number
  default     = 1
  validation {
    condition     = var.api_desired_count >= 0 && var.api_desired_count <= 5
    error_message = "api_desired_count must be between 0 and 5."
  }
}

variable "web_origin" {
  description = "Exact browser origin allowed by the API (Vercel production/preview origin)."
  type        = string
}

variable "extra_allowed_hosts" {
  description = "Additional exact Host header values allowed by the API (custom domain)."
  type        = list(string)
  default     = []
}

variable "log_retention_days" {
  description = "CloudWatch log retention in days."
  type        = number
  default     = 14
  validation {
    condition     = contains([1, 3, 5, 7, 14, 30, 60, 90, 120, 150, 180, 365], var.log_retention_days)
    error_message = "log_retention_days must be a supported CloudWatch retention value."
  }
}

variable "tags" {
  description = "Additional tags merged into default tags."
  type        = map(string)
  default     = {}
}

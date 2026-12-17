resource "aws_security_group" "alb" {
  name        = "${local.name}-alb"
  description = "Public HTTP listener for the GoBench API load balancer"
  vpc_id      = aws_vpc.main.id

  ingress {
    description = "HTTP listener (restrict allowed_ingress_cidrs or add TLS/ACM)"
    from_port   = 80
    to_port     = 80
    protocol    = "tcp"
    cidr_blocks = var.allowed_ingress_cidrs
  }

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }

  tags = { Name = "${local.name}-alb-sg" }
}

resource "aws_security_group" "api" {
  name        = "${local.name}-api"
  description = "GoBench API tasks private networking"
  vpc_id      = aws_vpc.main.id

  ingress {
    description     = "API port from ALB only"
    from_port       = 8080
    to_port         = 8080
    protocol        = "tcp"
    security_groups = [aws_security_group.alb.id]
  }

  # Required for ECR image pulls and for authorized outbound benchmark targets
  # through the NAT gateway. GoBench never exposes the engine directly.
  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }

  tags = { Name = "${local.name}-api-sg" }
}

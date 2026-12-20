terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 6.28.0"
    }
    random = {
      source  = "hashicorp/random"
      version = ">= 3.0"
    }
  }
}

data "aws_region" "here" {}
data "aws_caller_identity" "here" {}

locals {
  key_parameter_arn = "arn:aws:ssm:${data.aws_region.here.region}:${data.aws_caller_identity.here.account_id}:parameter/${trimprefix(var.key_parameter, "/")}"
  source            = "${path.module}/.."
  zip               = "${path.module}/build/${var.name}.zip"
  source_hash = sha256(join("", [
    for f in sort(concat(tolist(fileset(local.source, "*.go")), ["go.mod", "go.sum"])) : filesha256("${local.source}/${f}")
  ]))
}

# 「[Opus 5.5] The Lambda is built from the source this module came with, where it is applied: Go is all it takes.」
resource "terraform_data" "build" {
  triggers_replace = local.source_hash
  input            = local.source_hash

  provisioner "local-exec" {
    working_dir = local.source
    environment = {
      GOOS        = "linux"
      GOARCH      = "arm64"
      CGO_ENABLED = "0"
    }
    command = "mkdir -p tofu/build && go build -trimpath -tags lambda.norpc -ldflags=-s -o tofu/build/bootstrap . && rm -f tofu/build/${var.name}.zip && zip -q -j -X tofu/build/${var.name}.zip tofu/build/bootstrap"
  }
}

# 「[Opus 5.5] Fixed capacity within DynamoDB's always-free 25 reads and 25 writes: the per-request mode has no free part.」
resource "aws_dynamodb_table" "activities" {
  name           = var.name
  billing_mode   = "PROVISIONED"
  read_capacity  = var.read_capacity
  write_capacity = var.write_capacity
  hash_key       = "id"

  attribute {
    name = "id"
    type = "S"
  }

  ttl {
    attribute_name = "expires"
    enabled        = true
  }
}

resource "aws_cloudwatch_log_group" "logs" {
  name              = "/aws/lambda/${var.name}"
  retention_in_days = var.log_days
}

data "aws_iam_policy_document" "lambda_assumes" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["lambda.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "service" {
  name               = var.name
  assume_role_policy = data.aws_iam_policy_document.lambda_assumes.json
}

data "aws_kms_alias" "ssm" {
  name = "alias/aws/ssm"
}

data "aws_iam_policy_document" "service" {
  statement {
    actions   = ["logs:CreateLogStream", "logs:PutLogEvents"]
    resources = ["${aws_cloudwatch_log_group.logs.arn}:*", "${aws_cloudwatch_log_group.phones.arn}:*"]
  }
  statement {
    actions   = ["dynamodb:GetItem", "dynamodb:PutItem", "dynamodb:UpdateItem", "dynamodb:Scan"]
    resources = [aws_dynamodb_table.activities.arn]
  }
  statement {
    actions   = ["ssm:GetParameter"]
    resources = [local.key_parameter_arn, aws_ssm_parameter.phones.arn]
  }
  statement {
    actions   = ["kms:Decrypt"]
    resources = [data.aws_kms_alias.ssm.target_key_arn]
  }
}

resource "aws_iam_role_policy" "service" {
  role   = aws_iam_role.service.id
  policy = data.aws_iam_policy_document.service.json
}

# 「[Opus 5.5] A run has one second: its whole job is to be done well under it.」
# 「[Opus 5.5] What the service and the phones' door both run with: the table, where errors go, and the rules both keep.」
locals {
  both = {
    TABLE          = aws_dynamodb_table.activities.name
    NAME           = var.name
    ERRORS_NODE    = var.errors_node
    SENTRY_DSN     = var.sentry_dsn
    ERRORS_PER_DAY = var.errors_per_day
    ERRORS_FLUSH   = var.errors_flush
    CHANGES        = var.changes
    UNTOLD         = var.untold
    PHONE_KEPT     = var.phone_kept
    POLL           = var.poll
  }
}

resource "aws_lambda_function" "service" {
  function_name    = var.name
  role             = aws_iam_role.service.arn
  runtime          = "provided.al2023"
  architectures    = ["arm64"]
  handler          = "bootstrap"
  filename         = local.zip
  source_code_hash = terraform_data.build.output
  memory_size      = var.memory
  timeout          = var.service_timeout

  environment {
    variables = merge(local.both, {
      BUNDLE_ID           = var.bundle_id
      APNS_HOST           = var.apns_host
      KEY_PARAMETER       = var.key_parameter
      KEY_ID              = var.key_id
      TEAM_ID             = var.team_id
      MAX_HOURS           = var.max_hours
      MAX_ACTIVE          = var.max_active
      MAX_URGENT_PER_HOUR = var.max_urgent_per_hour
      CALLERS             = join(",", var.callers)
      BETWEEN             = var.between
      QUEUE_LIVES         = var.queue_lives
      QUEUED_AT_MOST      = var.queued_at_most
      FOLLOW_UPS          = var.follow_ups
      STAYS               = var.stays
      KEPT                = var.kept
    })
  }

  depends_on = [aws_cloudwatch_log_group.logs, aws_iam_role_policy.service]
}

# 「[Opus 5.5] A caller is known by the signature dq puts on its request, which the service checks itself.」
resource "aws_lambda_function_url" "service" {
  function_name      = aws_lambda_function.service.function_name
  authorization_type = "NONE"
}

resource "aws_lambda_permission" "url" {
  statement_id           = "url-open-to-signed-callers"
  action                 = "lambda:InvokeFunctionUrl"
  function_name          = aws_lambda_function.service.function_name
  principal              = "*"
  function_url_auth_type = "NONE"
}

resource "aws_lambda_permission" "url_invoke" {
  statement_id             = "invoke-through-the-url"
  action                   = "lambda:InvokeFunction"
  function_name            = aws_lambda_function.service.function_name
  principal                = "*"
  invoked_via_function_url = true
}

data "aws_iam_policy_document" "scheduler_assumes" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["scheduler.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "minute" {
  name               = "${var.name}-minute"
  assume_role_policy = data.aws_iam_policy_document.scheduler_assumes.json
}

resource "aws_iam_role_policy" "minute" {
  role = aws_iam_role.minute.id
  policy = jsonencode({
    Version   = "2012-10-17"
    Statement = [{ Effect = "Allow", Action = "lambda:InvokeFunction", Resource = aws_lambda_function.service.arn }]
  })
}

# 「[Opus 5.5] Once a minute, what is past its hours is ended.」
resource "aws_scheduler_schedule" "minute" {
  name                = "${var.name}-minute"
  schedule_expression = "rate(1 minute)"

  flexible_time_window {
    mode = "OFF"
  }

  target {
    arn      = aws_lambda_function.service.arn
    role_arn = aws_iam_role.minute.arn
    input    = jsonencode({ end = "overdue" })

    retry_policy {
      maximum_retry_attempts = 0
    }
  }
}

# 「[Opus 5.5] The phones' door: the same program, started with the phones' secret, at a URL a phone reaches without AWS's」
# 「[Opus 5.5] signature. A phone gives it its tokens, so a caller never holds one, and nothing else is in the way.」
resource "random_password" "phones" {
  length  = 48
  special = false
}

resource "aws_ssm_parameter" "phones" {
  name  = "/${var.name}/phones-secret"
  type  = "SecureString"
  value = random_password.phones.result
}

resource "aws_lambda_function" "phones" {
  function_name    = "${var.name}-phones"
  role             = aws_iam_role.service.arn
  runtime          = "provided.al2023"
  architectures    = ["arm64"]
  handler          = "bootstrap"
  filename         = local.zip
  source_code_hash = terraform_data.build.output
  memory_size      = var.memory
  timeout          = var.phones_timeout

  environment {
    variables = merge(local.both, {
      PHONE_SECRET_PARAMETER = aws_ssm_parameter.phones.name
    })
  }

  depends_on = [aws_cloudwatch_log_group.phones, aws_iam_role_policy.service]
}

resource "aws_cloudwatch_log_group" "phones" {
  name              = "/aws/lambda/${var.name}-phones"
  retention_in_days = var.log_days
}

resource "aws_lambda_function_url" "phones" {
  function_name      = aws_lambda_function.phones.function_name
  authorization_type = "NONE"
}

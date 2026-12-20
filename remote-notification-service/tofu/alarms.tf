# "and i want to receive an email if said lambda isnt doing what we want it to do. in certain bounds, like speed, execution time, memory and so on."
# "so the alarm doesnt need to be on the extreme end, but i do want to know when something is wrong"
# 「[Opus 5.5] The alarms are CloudWatch's recommended alarms for Lambda and Lambda Insights, each as that page sets」
# 「[Opus 5.5] it: https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/Best_Practice_Recommended_Alarms_AWS_Services.html」

locals {
  functions = {
    service = aws_lambda_function.service.function_name
    phones  = aws_lambda_function.phones.function_name
  }
  # 「[Opus 5.5] "about 90%" of the account's concurrency quota in the Region, as the page says.」
  concurrency = floor(data.aws_servicequotas_service_quota.concurrency.value * 0.9)
}

data "aws_servicequotas_service_quota" "concurrency" {
  service_code = "lambda"
  quota_code   = "L-B99A9384"
}

resource "aws_sns_topic" "alarms" {
  name = "${var.name}-alarms"
}

# 「[Opus 5.5] AWS mails the address once to confirm it; nothing reaches it until that is answered.」
resource "aws_sns_topic_subscription" "alarms" {
  topic_arn = aws_sns_topic.alarms.arn
  protocol  = "email"
  endpoint  = var.alarm_email
}

resource "aws_cloudwatch_metric_alarm" "errors" {
  for_each            = local.functions
  alarm_name          = "${each.value}-errors"
  alarm_description   = "The alarm helps detect high error counts in function invocations."
  namespace           = "AWS/Lambda"
  metric_name         = "Errors"
  dimensions          = { FunctionName = each.value }
  statistic           = "Sum"
  period              = 60
  datapoints_to_alarm = 3
  evaluation_periods  = 3
  comparison_operator = "GreaterThanThreshold"
  threshold           = 0
  treat_missing_data  = "notBreaching"
  alarm_actions       = [aws_sns_topic.alarms.arn]
  ok_actions          = [aws_sns_topic.alarms.arn]
}

resource "aws_cloudwatch_metric_alarm" "throttles" {
  for_each            = local.functions
  alarm_name          = "${each.value}-throttles"
  alarm_description   = "The alarm helps detect a high number of throttled invocation requests for a Lambda function."
  namespace           = "AWS/Lambda"
  metric_name         = "Throttles"
  dimensions          = { FunctionName = each.value }
  statistic           = "Sum"
  period              = 60
  datapoints_to_alarm = 5
  evaluation_periods  = 5
  comparison_operator = "GreaterThanOrEqualToThreshold"
  threshold           = 1
  treat_missing_data  = "notBreaching"
  alarm_actions       = [aws_sns_topic.alarms.arn]
  ok_actions          = [aws_sns_topic.alarms.arn]
}

# 「[Opus 5.5] Its bound is the one second a run has (main.tf), well under the timeout, as the page asks.」
resource "aws_cloudwatch_metric_alarm" "duration" {
  for_each            = local.functions
  alarm_name          = "${each.value}-duration"
  alarm_description   = "This alarm can detect a long running duration of a Lambda function."
  namespace           = "AWS/Lambda"
  metric_name         = "Duration"
  dimensions          = { FunctionName = each.value }
  extended_statistic  = "p90"
  period              = 60
  datapoints_to_alarm = 15
  evaluation_periods  = 15
  comparison_operator = "GreaterThanThreshold"
  threshold           = 1000
  treat_missing_data  = "notBreaching"
  alarm_actions       = [aws_sns_topic.alarms.arn]
  ok_actions          = [aws_sns_topic.alarms.arn]
}

resource "aws_cloudwatch_metric_alarm" "concurrency" {
  for_each            = local.functions
  alarm_name          = "${each.value}-concurrency"
  alarm_description   = "This alarm can proactively detect if the concurrency of the function is approaching the Region-level concurrency quota of your account."
  namespace           = "AWS/Lambda"
  metric_name         = "ConcurrentExecutions"
  dimensions          = { FunctionName = each.value }
  statistic           = "Maximum"
  period              = 60
  datapoints_to_alarm = 10
  evaluation_periods  = 10
  comparison_operator = "GreaterThanThreshold"
  threshold           = local.concurrency
  treat_missing_data  = "notBreaching"
  alarm_actions       = [aws_sns_topic.alarms.arn]
  ok_actions          = [aws_sns_topic.alarms.arn]
}

# 「[Opus 5.5] Memory is Lambda Insights' alone: its extension, a layer on each function (main.tf), says it.」
resource "aws_cloudwatch_metric_alarm" "memory" {
  for_each            = local.functions
  alarm_name          = "${each.value}-memory"
  alarm_description   = "This alarm is used to detect if the memory utilization for the Lambda function is approaching the configured limit."
  namespace           = "LambdaInsights"
  metric_name         = "memory_utilization"
  dimensions          = { function_name = each.value }
  statistic           = "Average"
  period              = 60
  datapoints_to_alarm = 10
  evaluation_periods  = 10
  comparison_operator = "GreaterThanThreshold"
  threshold           = 90
  treat_missing_data  = "notBreaching"
  alarm_actions       = [aws_sns_topic.alarms.arn]
  ok_actions          = [aws_sns_topic.alarms.arn]
}

resource "aws_iam_role_policy_attachment" "insights" {
  role       = aws_iam_role.service.name
  policy_arn = "arn:aws:iam::aws:policy/CloudWatchLambdaInsightsExecutionRolePolicy"
}

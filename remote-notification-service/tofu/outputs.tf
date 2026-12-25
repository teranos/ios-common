output "url" {
  value = aws_lambda_function_url.service.function_url
}

output "function" {
  value = aws_lambda_function.service.function_name
}

output "table" {
  value = aws_dynamodb_table.activities.name
}

output "phones_url" {
  value = aws_lambda_function_url.phones.function_url
}

output "phones_secret_parameter" {
  value = aws_ssm_parameter.phones.name
}

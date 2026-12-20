variable "name" {
  type    = string
  default = "remote-notification-service"
}

variable "bundle_id" {
  type        = string
  description = "The app's bundle id. Apple's topic is it with .push-type.liveactivity after it."
}

variable "apns_host" {
  type        = string
  default     = "production"
  description = "production for TestFlight and the App Store, development for an app built for development."
  validation {
    condition     = contains(["production", "development"], var.apns_host)
    error_message = "apns_host is production or development."
  }
}

variable "key_parameter" {
  type        = string
  description = "The SSM parameter, a standard SecureString, holding the Apple team's .p8 as Apple gave it."
}

variable "key_id" {
  type        = string
  description = "The id Apple gave the key."
}

variable "team_id" {
  type        = string
  description = "The Apple Developer team's id."
}

variable "callers" {
  type        = list(string)
  description = "The did:keys whose dq signature lets a request in."
}

variable "max_hours" {
  type    = number
  default = 5
}

variable "max_active" {
  type        = number
  default     = 3
  description = "The most Live Activities going on one phone at once."
}

variable "max_urgent_per_hour" {
  type        = number
  default     = 12
  description = "The most priority 10 sends to one Live Activity in an hour. Priority 5 is not counted."
}

variable "read_capacity" {
  type    = number
  default = 5
}

variable "write_capacity" {
  type    = number
  default = 5
}

# 「[Opus 5.5] Where the service's errors go: Q's node first, keeping every one, and this Sentry project when the node does」
# 「[Opus 5.5] not take it.」
variable "errors_node" {
  type        = string
  description = "The node's ix/sentry as a DSN, its key the name errors are kept under: https://<name>@<node>/ix/sentry/1."
}

variable "sentry_dsn" {
  type        = string
  description = "The service's own Sentry project, sent to when the node does not take an error."
}

variable "errors_per_day" {
  type        = number
  default     = 100
  description = "The most errors sent to Sentry in one UTC day. The node is sent every one."
}

variable "errors_flush" {
  type        = string
  default     = "2s"
  description = "How long an error may take to leave before the answer does."
}

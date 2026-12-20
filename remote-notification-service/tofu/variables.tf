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

# "you need to give it at least 6 seconds, before you decide to start the 1st feed"
# "and another 6 sec before you put something else on it,"
# "feed after approval is allowed to happen immediately after. and continues with 6s cadence"
variable "between" {
  type    = string
  default = "6s"
}

# "and a feed has a queue of 1"
variable "queue_lives" {
  type        = string
  default     = "20s"
  description = "How long a queued feed's place holds without it, and how long an update counts as on its way: a request lives no longer."
}

# "same rule for approval, but for an approval a feed needs to have been displayed first."
variable "queued_at_most" {
  type        = string
  default     = "8s"
  description = "How long an approval, or an end, waits for a feed queued or on its way before it is refused, to be asked again."
}

# "during the 5m after, there is an opportunity to break the 5m timer each time you get an approve,"
# "max 6x stall break"
variable "follow_ups" {
  type    = number
  default = 6
}

# "it would be way more interesting if it kept streaming for like 5 minutes, so you actually see what happened."
variable "stays" {
  type    = string
  default = "5m"
}

variable "changes" {
  type        = number
  default     = 20
  description = "How often one change is read again while other writes keep coming between its read and its write."
}

variable "untold" {
  type        = string
  default     = "30s"
  description = "How long a start holds its name before it is known to be sent: past Apple's time and the service's own."
}

variable "kept" {
  type        = string
  default     = "24h"
  description = "How long an activity's row is kept after it starts."
}

variable "phone_kept" {
  type        = string
  default     = "8760h"
  description = "How long a phone's token is kept from the last time it said it."
}

variable "poll" {
  type        = string
  default     = "200ms"
  description = "How long a request waits before it reads again what it waits on."
}

variable "service_timeout" {
  type        = number
  default     = 20
  description = "Seconds a request may run: its wait between, then Apple's, and the table's."
}

variable "phones_timeout" {
  type    = number
  default = 10
}

variable "log_days" {
  type    = number
  default = 14
}

variable "memory" {
  type        = number
  default     = 128
  description = "MB each Lambda runs with."
}

variable "attesting" {
  type        = string
  default     = "10m"
  description = "How long a challenge given a phone holds, and how long the key it attested waits to be vouched for."
}

variable "app_attest" {
  type        = string
  default     = "production"
  description = "The App Attest environment the phones' keys are made in: production for TestFlight and the App Store, development for builds from Xcode."
  validation {
    condition     = contains(["production", "development"], var.app_attest)
    error_message = "App Attest's environments are production and development."
  }
}

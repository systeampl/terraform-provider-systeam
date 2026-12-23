# Changelog

All notable changes to this provider are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/) and adheres to
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.5.5] - 2026-12-23

### Added
- The provider identifies itself to the SysChecks API: requests carry `User-Agent: terraform-provider-systeam/<version> syschecks-go/<sdk version>`.
- `shim.NewWithUserAgent(userAgent)` lets wrappers such as the Pulumi bridge send their own product token (for example `pulumi-systeam/0.5.3`) in place of `terraform-provider-systeam/<version>`.

### Fixed
- The release binary now knows its version: `main.version` (set by GoReleaser through `-X main.version`) was never declared, so the ldflag had no effect.

## [0.5.3] - 2026-12-14

### Changed
- **`systeam_check.http_headers` is write-only:** The SysChecks API now masks every custom header value as `"********"` in all check responses (backend pawel-cygal/healtchecks#417). The provider no longer refreshes `http_headers` from the API: the configured values stay in state, and drift is reported only when the set of header names on the server differs from the configuration (names compared case-insensitively). Without this, every `plan` against the updated backend would show a (sensitive) diff and every `apply` would resend the headers.
- `http_headers` is no longer `Computed`. Removing it from the configuration now clears all headers on the check (the provider sends `{}`; a JSON null would leave them unchanged). Checks whose headers were set outside Terraform while `http_headers` is not in the configuration will show a change on the first `plan`: add the headers to the configuration to keep them.
- `terraform import` cannot recover header values: the imported state holds the header names with masked values and the first `apply` sends the values from the configuration. Documented in `docs/resources/check.md` and the README.

## [0.5.2] - 2026-12-12

### Fixed
- **`systeam_check.escalation_policy_id` on create:** Bumped `github.com/systeampl/syschecks-go` to `v0.6.2` and wired `createReq.EscalationPolicyId` in `systeam_check` `Create` (`POST /api/checks/`). Creating a check with `escalation_policy_id` set now succeeds in a single apply without `Provider produced inconsistent result after apply`.

## [0.5.1] - 2026-12-11

### Fixed
- **`systeam_notification_channel` masked secret `config` handling:** The SysChecks API masks sensitive config keys (such as `webhook_url`, `url`, `api_key`, `bot_token`, `signing_secret`) as `"******"` in every response and auto-generates `signing_secret` on `webhook` channels. `Create`, `Read`, and `Update` now preserve prior non-masked config values when the API returns `"******"`, omit unmanaged server-generated masked keys from Terraform state, and retain unmanaged server-generated secrets on `PUT` updates -- fixing perpetual plan diffs and `Provider produced inconsistent result after apply` errors for Slack, Discord, Teams, webhook, and other secret-bearing channels.
- Documented `systeam_notification_channel.config` examples (including comma-separated `email` `recipients`, `slack`, and `webhook`).

## [0.5.0] - 2026-12-11

Aligned with SysChecks backend `092977b31a4501727e6a0468b49be86a3de856b4`
(`curated_sha256: 23378ac9c04f8eb9bdc664a21b3e1895aa75919660165f460d9b219628104c7a`)
and `github.com/systeampl/syschecks-go v0.6.0`.

### Breaking / Behavioral Changes
- **`systeam_check.geo_monitoring_enabled` server-side defaulting:** Unset `geo_monitoring_enabled` is no longer defaulted to `false` client-side. Existing resources in Terraform state preserve their recorded value (`UseStateForUnknown`) with zero plan diff; newly created checks that omit `geo_monitoring_enabled` now receive the server per-type default (geo enabled for network checks; off for heartbeat/mail/ping/database/private-agent checks), matching the web UI. Set `geo_monitoring_enabled = false` explicitly to force central-only execution.
- **`systeam_playbook.trigger_conditions` strict validation:** `trigger_conditions` JSON is now decoded strictly into `PlaybookConditions` (`{logic: "AND"|"OR", conditions: [{field, operator, value}]}`) with unknown keys rejected. Migrate legacy shapes like `jsonencode({ severity = "critical" })` to `jsonencode({ logic = "AND", conditions = [{ field = "severity", operator = "equals", value = "critical" }] })`.
- **`systeam_oncall_schedule.participant.user_id` nullable:** `user_id` is now `Optional` alongside `pending_membership_id` so schedules containing invited pending org members decode safely without panicking or dropping participants.

### Added
- **`systeam_check`:** `bot_ua_comparison_enabled`, `bot_ua_interval`, `geo_excluded_locations`, `owner_user_id`, `flap_detection_enabled`, `flap_threshold`, `flap_window_minutes`, `pagespeed_enabled`, `pagespeed_interval`, `pagespeed_budget_score`, `pagespeed_budget_load_ms`, `pagespeed_budget_size_kb`, `pagespeed_excluded_locations`, `dns_change_detection_enabled`, `dns_change_alert_channel_ids`, `dns_dnssec_enabled`.
- **`systeam_status_page`:** `organization_id` sent on create, plus `accent_color`, `theme`, `show_inbound_incidents`, `inbound_min_severity`.
- **`systeam_maintenance_window`:** `show_on_status_page`, `notify_before_minutes`, and UTC instant-equality preservation for `start_time`/`end_time` (no spurious diffs when configured with timezone offsets or naive UTC strings).
- **`systeam_escalation_policy`:** `reminder_interval_minutes`.
- **`systeam_oncall_schedule`:** `rotation_start`, `rotation_end`, `rotation_length`, `rotation_unit`, and `participant.pending_membership_id`.
- **`systeam_integration_key`:** `alert_timeout_seconds` with in-place `Update` via `PATCH` (no forced key rotation / secret token loss).
- **`systeam_playbook`:** `is_active` now configurable on create/update (default `true`) and `"wait"` step `action_type`.
- **`systeam_service`:** `slack_channel`, `metadata_json`.
- **Offline schema-parity contract test:** `.syschecks-contract.json` + `.syschecks-spec.json` + `TestSchemaParityAgainstPinnedContract` verifying 100% write-field parity against the pinned curated OpenAPI spec, plus GitHub Actions CI (`.github/workflows/ci.yml`).
- Adapted `systeam_contact_method` create to `syschecks-go v0.6.0` (`*models.ContactMethodCreatedResponse`).

## [0.4.1] - 2026-09-05
- Selector-scoped content match documentation polish and `content_match_text` clear fix.

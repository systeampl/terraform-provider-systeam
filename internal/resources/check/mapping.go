package check

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/systeampl/syschecks-go/models"
	"github.com/systeampl/terraform-provider-systeam/internal/sdkutil"
)

func mapCheckToState(ctx context.Context, check *models.CheckResponse, state *CheckModel) diag.Diagnostics {
	var diags diag.Diagnostics
	state.ID = types.Int64Value(int64(check.Id))
	state.Name = types.StringValue(check.Name)
	state.Type = strVal(check.Type)
	state.Description = strVal(check.Description)
	state.IsActive = boolVal(check.IsActive)
	state.ProjectID = intVal(check.ProjectId)
	state.Interval = intVal(check.Interval)
	state.GracePeriod = intVal(check.GracePeriod)
	state.Timeout = intVal(check.Timeout)
	state.URL = strVal(check.Url)
	state.Host = strVal(check.Host)
	state.Port = intVal(check.Port)
	state.PingCount = intVal(check.PingCount)
	state.SSLVerify = boolVal(check.SslVerify)
	state.AlertAfterFailures = intVal(check.AlertAfterFailures)
	state.GeoMonitoringEnabled = boolVal(check.GeoMonitoringEnabled)
	state.TracerouteOnTimeout = boolVal(check.TracerouteOnTimeout)
	state.DNSServer = strVal(check.DnsServer)
	state.DNSRecordType = strVal(check.DnsRecordType)
	state.DNSExpectedValue = strVal(check.DnsExpectedValue)
	state.HTTPMethod = strVal(check.HttpMethod)
	state.AuthMethod = authMethodVal(check.AuthMethod)
	state.ScheduleType = scheduleTypeVal(check.ScheduleType)
	state.CronExpression = strVal(check.CronExpression)
	state.CronTimezone = strVal(check.CronTimezone)
	state.MailDomain = strVal(check.MailDomain)
	state.RunbookURL = strVal(check.RunbookUrl)
	state.DBType = strVal(check.DbType)
	state.DBHost = strVal(check.DbHost)
	state.DBPort = intVal(check.DbPort)
	state.DBName = strVal(check.DbName)
	state.DBUsername = strVal(check.DbUsername)
	state.DBSSLEnabled = boolVal(check.DbSslEnabled)
	state.DBQuery = strVal(check.DbQuery)
	state.DBExpectedResult = strVal(check.DbExpectedResult)
	// Secrets (db_password, auth_password, auth_bearer_token, ftp_password) are
	// intentionally NOT refreshed -- write-only, not returned by the API; keep
	// whatever is already in state/plan. owner_user_id is also write-only in
	// CheckResponse and preserved from plan/state.
	state.AuthUsername = strVal(check.AuthUsername)
	state.HTTPBody = strVal(check.HttpBody)
	state.HTTPBodyType = strVal(check.HttpBodyType)
	state.HTTPFollowRedirects = boolVal(check.HttpFollowRedirects)
	state.ContentMatchEnabled = boolVal(check.ContentMatchEnabled)
	state.ContentMatchText = strVal(check.ContentMatchText)
	state.ContentMatchType = strVal(check.ContentMatchType)
	state.ContentMatchCaseSensitive = boolVal(check.ContentMatchCaseSensitive)
	state.ContentMatchSelector = strVal(check.ContentMatchSelector)
	state.ContentMatchExtract = strVal(check.ContentMatchExtract)
	state.ContentMatchAttribute = strVal(check.ContentMatchAttribute)
	state.ContentChangeEnabled = boolVal(check.ContentChangeEnabled)
	state.ContentChangeSeverity = strVal(check.ContentChangeSeverity)
	state.GeoContentConsistencyEnabled = boolVal(check.GeoContentConsistencyEnabled)
	state.BotUAComparisonEnabled = boolVal(check.BotUaComparisonEnabled)
	if check.BotUaInterval != nil && *check.BotUaInterval > 0 {
		state.BotUAInterval = types.Int64Value(int64(*check.BotUaInterval))
	} else {
		state.BotUAInterval = types.Int64Value(3600)
	}
	state.FlapDetectionEnabled = boolVal(check.FlapDetectionEnabled)
	if check.FlapThreshold != nil && *check.FlapThreshold > 0 {
		state.FlapThreshold = types.Int64Value(int64(*check.FlapThreshold))
	} else {
		state.FlapThreshold = types.Int64Value(5)
	}
	if check.FlapWindowMinutes != nil && *check.FlapWindowMinutes > 0 {
		state.FlapWindowMinutes = types.Int64Value(int64(*check.FlapWindowMinutes))
	} else {
		state.FlapWindowMinutes = types.Int64Value(10)
	}
	state.PagespeedEnabled = boolVal(check.PagespeedEnabled)
	if check.PagespeedInterval != nil && *check.PagespeedInterval > 0 {
		state.PagespeedInterval = types.Int64Value(int64(*check.PagespeedInterval))
	} else {
		state.PagespeedInterval = types.Int64Value(86400)
	}
	state.PagespeedBudgetScore = sdkutil.Int(check.PagespeedBudgetScore)
	state.PagespeedBudgetLoadMs = sdkutil.Int(check.PagespeedBudgetLoadMs)
	state.PagespeedBudgetSizeKb = sdkutil.Int(check.PagespeedBudgetSizeKb)
	state.HTTPFormLoginEnabled = boolVal(check.HttpFormLoginEnabled)
	state.HTTPFormLoginURL = strVal(check.HttpFormLoginUrl)
	state.HTTPFormLoginSuccessText = strVal(check.HttpFormLoginSuccessText)
	state.HTTPFormCheckAfterLoginURL = strVal(check.HttpFormCheckAfterLoginUrl)
	state.FTPUsername = strVal(check.FtpUsername)
	state.FTPProtocol = strVal(check.FtpProtocol)
	state.FTPPath = strVal(check.FtpPath)
	state.FTPPassive = boolVal(check.FtpPassive)
	state.DNSSOAAlertOnChange = boolVal(check.DnsSoaAlertOnChange)
	state.DNSHijackAlertEnabled = boolVal(check.DnsHijackAlertEnabled)
	state.DNSHijackAlertChannelIDs = strVal(check.DnsHijackAlertChannelIds)
	state.DNSChangeDetection = boolVal(check.DnsChangeDetectionEnabled)
	state.DNSChangeAlertChannelIDs = strVal(check.DnsChangeAlertChannelIds)
	state.DNSDNSSECEnabled = boolVal(check.DnsDnssecEnabled)
	state.DNSTXTMonitoringEnabled = boolVal(check.DnsTxtMonitoringEnabled)
	state.DNSDKIMSelector = strVal(check.DnsDkimSelector)
	state.DNSMultiRecordEnabled = boolVal(check.DnsMultiRecordEnabled)
	state.MailSMTPEnabled = boolVal(check.MailSmtpEnabled)
	state.MailSMTPPort = intVal(check.MailSmtpPort)
	state.MailSMTPStartTLS = boolVal(check.MailSmtpStarttls)
	state.MailSMTPOpenRelay = boolVal(check.MailSmtpOpenRelay)
	state.MailIMAPEnabled = boolVal(check.MailImapEnabled)
	state.MailIMAPPort = intVal(check.MailImapPort)
	state.MailIMAPSSL = boolVal(check.MailImapSsl)
	state.MailPOP3Enabled = boolVal(check.MailPop3Enabled)
	state.MailPOP3Port = intVal(check.MailPop3Port)
	state.MailPOP3SSL = boolVal(check.MailPop3Ssl)
	state.MailCheckSPF = boolVal(check.MailCheckSpf)
	state.MailCheckDKIM = boolVal(check.MailCheckDkim)
	state.MailDKIMSelectors = strVal(check.MailDkimSelectors)
	state.MailCheckDMARC = boolVal(check.MailCheckDmarc)
	state.MailCheckPTR = boolVal(check.MailCheckPtr)
	state.MailCheckBlacklist = boolVal(check.MailCheckBlacklist)
	state.MailBlacklistServers = strVal(check.MailBlacklistServers)

	state.AssignedAgentID = sdkutil.Int(check.AssignedAgentId)
	state.EscalationPolicyID = sdkutil.Int(check.EscalationPolicyId)

	escList, d := types.ListValueFrom(ctx, types.Int64Type, intsToInt64s(derefInts(check.ExpectedStatusCodes)))
	diags.Append(d...)
	state.ExpectedStatusCodes = escList
	ipList, d := types.ListValueFrom(ctx, types.StringType, derefStrs(check.DnsExpectedIps))
	diags.Append(d...)
	state.DNSExpectedIPs = ipList
	agentList, d := types.ListValueFrom(ctx, types.Int64Type, intsToInt64s(derefInts(check.AssignedAgentIds)))
	diags.Append(d...)
	state.AssignedAgentIDs = agentList
	ignoreList, d := types.ListValueFrom(ctx, types.StringType, derefStrs(check.ContentIgnorePatterns))
	diags.Append(d...)
	state.ContentIgnorePatterns = ignoreList
	geoExclList, d := types.ListValueFrom(ctx, types.Int64Type, intsToInt64s(derefInts(check.GeoExcludedLocations)))
	diags.Append(d...)
	state.GeoExcludedLocations = geoExclList
	psExclList, d := types.ListValueFrom(ctx, types.Int64Type, intsToInt64s(derefInts(check.PagespeedExcludedLocations)))
	diags.Append(d...)
	state.PagespeedExcludedLocations = psExclList

	// http_headers values are write-only: the API masks every value as "********".
	// Keep the prior plan/state value; only the set of header names is compared.
	state.HTTPHeaders = headersFromAPI(state.HTTPHeaders, check.HttpHeaders)
	state.APIScenarioSteps = mapToNormalized(check.ApiScenarioSteps)
	state.OIDCConfig = mapToNormalized(check.OidcConfig)
	state.DNSRecordsConfig = mapToNormalized(check.DnsRecordsConfig)
	state.CheckSourceCritical = mapToNormalized(check.CheckSourceCritical)
	state.ResponseAssertions = sliceToNormalized(check.ResponseAssertions)
	// http_form_login_data and api_scenario_secrets are write-only secrets -- the API no
	// longer returns them on read (they hold credentials), so they are never refreshed
	// from the API; the prior plan/state value is preserved to keep `plan` a no-op.

	return diags
}

// strVal / intVal / boolVal deref an SDK response pointer into a concrete framework
// value (zero value when nil), keeping Computed attributes known rather than null.
func strVal(p *string) types.String {
	if p == nil {
		return types.StringValue("")
	}
	return types.StringValue(*p)
}

func intVal(p *int) types.Int64 {
	if p == nil {
		return types.Int64Value(0)
	}
	return types.Int64Value(int64(*p))
}

func boolVal(p *bool) types.Bool {
	if p == nil {
		return types.BoolValue(false)
	}
	return types.BoolValue(*p)
}

func authMethodVal(p *models.AuthMethod) types.String {
	if p == nil {
		return types.StringValue("")
	}
	return types.StringValue(string(*p))
}

func scheduleTypeVal(p *models.ScheduleType) types.String {
	if p == nil {
		return types.StringValue("")
	}
	return types.StringValue(string(*p))
}

func authMethodPtr(s string) *models.AuthMethod {
	if s == "" {
		return nil
	}
	m := models.AuthMethod(s)
	return &m
}

func scheduleTypePtr(s string) *models.ScheduleType {
	if s == "" {
		return nil
	}
	t := models.ScheduleType(s)
	return &t
}

// normToMap converts a plan/config JSON-object Normalized into the SDK's
// *map[string]interface{} (nil when null/unknown so omitempty drops it).
func normToMap(n jsontypes.Normalized) (*map[string]interface{}, diag.Diagnostics) {
	var diags diag.Diagnostics
	if n.IsNull() || n.IsUnknown() {
		return nil, diags
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(n.ValueString()), &m); err != nil {
		diags.AddError("Invalid JSON object", err.Error())
		return nil, diags
	}
	return &m, diags
}

// normToSlice converts a plan/config JSON-array Normalized into the SDK's
// *[]interface{} (nil when null/unknown so omitempty drops it).
func normToSlice(n jsontypes.Normalized) (*[]interface{}, diag.Diagnostics) {
	var diags diag.Diagnostics
	if n.IsNull() || n.IsUnknown() {
		return nil, diags
	}
	var s []interface{}
	if err := json.Unmarshal([]byte(n.ValueString()), &s); err != nil {
		diags.AddError("Invalid JSON array", err.Error())
		return nil, diags
	}
	return &s, diags
}

// mapToNormalized / sliceToNormalized marshal an SDK response blob back into a
// semantic-equality Normalized value (null when the pointer is nil).
func mapToNormalized(m *map[string]interface{}) jsontypes.Normalized {
	if m == nil {
		return jsontypes.NewNormalizedNull()
	}
	b, err := json.Marshal(*m)
	if err != nil || string(b) == "null" {
		return jsontypes.NewNormalizedNull()
	}
	return jsontypes.NewNormalizedValue(string(b))
}

func sliceToNormalized(s *[]interface{}) jsontypes.Normalized {
	if s == nil {
		return jsontypes.NewNormalizedNull()
	}
	b, err := json.Marshal(*s)
	if err != nil || string(b) == "null" {
		return jsontypes.NewNormalizedNull()
	}
	return jsontypes.NewNormalizedValue(string(b))
}

// headerValueMask is what the API returns in place of every custom header value.
const headerValueMask = "********"

// headersFromAPI reconciles http_headers after a read. The API never returns
// header values (each one is masked), so the prior plan/state value is kept when
// the API reports the same set of header names (compared case-insensitively, as
// the backend matches them). When the names differ (headers added or removed
// outside Terraform, or after import), the API names are written with masked
// values so `plan` shows the drift and the next apply sends the configured values.
func headersFromAPI(prior jsontypes.Normalized, api *map[string]interface{}) jsontypes.Normalized {
	apiNames := map[string]bool{}
	if api != nil {
		for name := range *api {
			apiNames[strings.ToLower(name)] = true
		}
	}
	priorNames := map[string]bool{}
	priorOK := !prior.IsUnknown()
	if priorOK && !prior.IsNull() {
		var m map[string]interface{}
		if err := json.Unmarshal([]byte(prior.ValueString()), &m); err != nil {
			priorOK = false
		}
		for name := range m {
			priorNames[strings.ToLower(name)] = true
		}
	}
	if priorOK && len(priorNames) == len(apiNames) {
		same := true
		for name := range priorNames {
			if !apiNames[name] {
				same = false
				break
			}
		}
		if same {
			return prior
		}
	}
	if len(apiNames) == 0 {
		return jsontypes.NewNormalizedNull()
	}
	masked := make(map[string]interface{}, len(*api))
	for name := range *api {
		masked[name] = headerValueMask
	}
	return mapToNormalized(&masked)
}

// secretMapUpdate is the write-only-secret analogue for a JSON-object secret:
// send the new value if set, send an empty object {} to CLEAR it when it was set
// before and removed now, or nil (omit -- untouched) when it was never set.
// NOTE: clear must be {} not null -- the backend's update is `if value is not None`,
// so a JSON null would be skipped and the encrypted secret would linger.
func secretMapUpdate(plan, prior jsontypes.Normalized) (*map[string]interface{}, diag.Diagnostics) {
	var diags diag.Diagnostics
	if !plan.IsNull() && !plan.IsUnknown() {
		return normToMap(plan)
	}
	if !prior.IsNull() && !prior.IsUnknown() {
		empty := map[string]interface{}{}
		return &empty, diags
	}
	return nil, diags
}

// secretUpdate decides what to send for a write-only secret on update:
// new value if set, "" to clear it when it was previously set but now removed,
// or nil (omit -- leave untouched) when it was never set.
func secretUpdate(planVal, priorVal string) *string {
	if planVal != "" {
		return &planVal
	}
	if priorVal != "" {
		empty := ""
		return &empty
	}
	return nil
}

// setContentMatchExtract writes content_match_extract into a request payload.
// The API is asymmetric here: CheckCreate's validator accepts only "text" or
// "attribute", so an unset extract must be omitted from a create, while
// update treats "" as "clear back to NULL" and must send it.
func setContentMatchExtract(dst **string, v types.String, isUpdate bool) {
	s := v.ValueString()
	if s == "" && !isUpdate {
		*dst = nil
		return
	}
	*dst = &s
}

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }
func intPtr(i int) *int       { return &i }

func intsToInt64s(in []int) []int64 {
	out := make([]int64, len(in))
	for i, v := range in {
		out[i] = int64(v)
	}
	return out
}

func derefInts(p *[]int) []int {
	if p == nil {
		return nil
	}
	return *p
}

func derefStrs(p *[]string) []string {
	if p == nil {
		return nil
	}
	return *p
}

// listToInts / listToStrs convert a plan/config types.List into a Go slice.
func listToInts(ctx context.Context, l types.List) ([]int, diag.Diagnostics) {
	if l.IsNull() || l.IsUnknown() {
		return nil, nil
	}
	var v64 []int64
	diags := l.ElementsAs(ctx, &v64, false)
	out := make([]int, len(v64))
	for i, x := range v64 {
		out[i] = int(x)
	}
	return out, diags
}

func listToStrs(ctx context.Context, l types.List) ([]string, diag.Diagnostics) {
	if l.IsNull() || l.IsUnknown() {
		return nil, nil
	}
	var v []string
	diags := l.ElementsAs(ctx, &v, false)
	return v, diags
}

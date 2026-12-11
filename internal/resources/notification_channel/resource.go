package notification_channel

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	syschecks "github.com/systeampl/syschecks-go"
	"github.com/systeampl/syschecks-go/models"
	"github.com/systeampl/terraform-provider-systeam/internal/sdkutil"
)

const maskedConfigSentinel = "******"

var (
	_ resource.Resource                = &notificationChannelResource{}
	_ resource.ResourceWithConfigure   = &notificationChannelResource{}
	_ resource.ResourceWithImportState = &notificationChannelResource{}
)

type notificationChannelResource struct {
	sdk *syschecks.Client
}

func NewResource() resource.Resource {
	return &notificationChannelResource{}
}

func (r *notificationChannelResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_notification_channel"
}

func (r *notificationChannelResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a notification channel.",
		Attributes: map[string]schema.Attribute{
			"id": schema.Int64Attribute{
				Computed:    true,
				Description: "Notification channel ID.",
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Notification channel name.",
			},
			"channel_type": schema.StringAttribute{
				Required:    true,
				Description: "Channel type.",
				Validators: []validator.String{
					stringvalidator.OneOf(
						"email", "slack", "discord", "webhook", "telegram",
						"pagerduty", "msteams", "opsgenie", "jira", "whatsapp", "sms",
					),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"config": schema.MapAttribute{
				Required: true,
				Description: "Channel configuration as key-value string pairs. Keys depend on channel_type, e.g. " +
					"email: { recipients = \"ops@example.com,oncall@example.com\" } (comma-separated string); " +
					"slack/discord/msteams: { webhook_url = \"https://...\" }; " +
					"webhook: { url = \"https://...\" }.",
				ElementType: types.StringType,
			},
			"is_active": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Whether the channel is active.",
			},
			"organization_id": schema.Int64Attribute{
				Optional:    true,
				Description: "Organization ID that owns this channel.",
			},
		},
	}
}

func (r *notificationChannelResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	sdk, ok := req.ProviderData.(*syschecks.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *syschecks.Client, got: %T", req.ProviderData),
		)
		return
	}
	r.sdk = sdk
}

func (r *notificationChannelResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan NotificationChannelModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configMap := make(map[string]string)
	resp.Diagnostics.Append(plan.Config.ElementsAs(ctx, &configMap, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiConfig := make(map[string]any, len(configMap))
	for k, v := range configMap {
		apiConfig[k] = v
	}

	isActive := plan.IsActive.ValueBool()
	createReq := models.CreateChannelJSONRequestBody{
		Name:        plan.Name.ValueString(),
		ChannelType: models.ChannelType(plan.ChannelType.ValueString()),
		Config:      apiConfig,
		IsActive:    &isActive,
	}

	if !plan.OrganizationID.IsNull() && !plan.OrganizationID.IsUnknown() {
		v := int(plan.OrganizationID.ValueInt64())
		createReq.OrganizationId = &v
	}

	channel, err := r.sdk.NotificationChannels.CreateChannel(ctx, createReq)
	if err != nil {
		resp.Diagnostics.AddError("Error creating notification channel", err.Error())
		return
	}

	resp.Diagnostics.Append(mapChannelToState(ctx, channel, &plan, configMap)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *notificationChannelResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state NotificationChannelModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var priorConfig map[string]string
	if !state.Config.IsNull() && !state.Config.IsUnknown() {
		priorConfig = make(map[string]string)
		resp.Diagnostics.Append(state.Config.ElementsAs(ctx, &priorConfig, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	channel, err := r.sdk.NotificationChannels.GetChannel(ctx, int(state.ID.ValueInt64()))
	if err != nil {
		if sdkutil.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading notification channel", err.Error())
		return
	}

	resp.Diagnostics.Append(mapChannelToState(ctx, channel, &state, priorConfig)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *notificationChannelResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan NotificationChannelModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	var priorState NotificationChannelModel
	resp.Diagnostics.Append(req.State.Get(ctx, &priorState)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configMap := make(map[string]string)
	resp.Diagnostics.Append(plan.Config.ElementsAs(ctx, &configMap, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var priorConfig map[string]string
	if !priorState.Config.IsNull() && !priorState.Config.IsUnknown() {
		priorConfig = make(map[string]string)
		resp.Diagnostics.Append(priorState.Config.ElementsAs(ctx, &priorConfig, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	apiConfig := make(map[string]any, len(configMap))
	for k, v := range configMap {
		apiConfig[k] = v
	}

	// Preserve server-generated masked secrets (such as webhook signing_secret) that are
	// not managed in HCL so PUT's full config replacement does not wipe them. A key that
	// previously held a non-masked value in state and was removed from plan is intentionally
	// dropped rather than preserved.
	existing, err := r.sdk.NotificationChannels.GetChannel(ctx, int(plan.ID.ValueInt64()))
	if err != nil {
		resp.Diagnostics.AddError("Error reading notification channel before update", err.Error())
		return
	}
	if existing != nil && existing.Config != nil {
		for k, v := range *existing.Config {
			if fmt.Sprintf("%v", v) != maskedConfigSentinel {
				continue
			}
			if _, inPlan := configMap[k]; inPlan {
				continue
			}
			if prev, inPrior := priorConfig[k]; inPrior && prev != "" && prev != maskedConfigSentinel {
				continue
			}
			apiConfig[k] = maskedConfigSentinel
		}
	}

	name := plan.Name.ValueString()
	isActive := plan.IsActive.ValueBool()

	updateReq := models.UpdateChannelJSONRequestBody{
		Name:     &name,
		Config:   &apiConfig,
		IsActive: &isActive,
	}

	channel, err := r.sdk.NotificationChannels.UpdateChannel(ctx, int(plan.ID.ValueInt64()), updateReq)
	if err != nil {
		resp.Diagnostics.AddError("Error updating notification channel", err.Error())
		return
	}

	resp.Diagnostics.Append(mapChannelToState(ctx, channel, &plan, configMap)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *notificationChannelResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state NotificationChannelModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if _, err := r.sdk.NotificationChannels.DeleteChannel(ctx, int(state.ID.ValueInt64())); err != nil {
		if sdkutil.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error deleting notification channel", err.Error())
	}
}

func (r *notificationChannelResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := strconv.ParseInt(req.ID, 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("Expected integer notification channel ID, got: %s", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
}

func mapChannelToState(ctx context.Context, channel *models.NotificationChannelResponse, state *NotificationChannelModel, priorConfig map[string]string) diag.Diagnostics {
	var diags diag.Diagnostics

	state.ID = types.Int64Value(int64(channel.Id))
	state.Name = types.StringValue(channel.Name)
	state.ChannelType = types.StringValue(string(channel.ChannelType))
	state.IsActive = types.BoolValue(channel.IsActive)

	if channel.OrganizationId != nil {
		state.OrganizationID = types.Int64Value(int64(*channel.OrganizationId))
	} else {
		state.OrganizationID = types.Int64Null()
	}

	configMap := make(map[string]string)
	if channel.Config != nil {
		for k, v := range *channel.Config {
			sv := fmt.Sprintf("%v", v)
			if sv == maskedConfigSentinel && priorConfig != nil {
				prev, ok := priorConfig[k]
				if !ok {
					// Server-generated masked key (e.g. webhook signing_secret) not configured in HCL.
					continue
				}
				if prev != "" && prev != maskedConfigSentinel {
					configMap[k] = prev
					continue
				}
			}
			configMap[k] = sv
		}
	}
	tfMap, d := types.MapValueFrom(ctx, types.StringType, configMap)
	diags.Append(d...)
	state.Config = tfMap

	return diags
}

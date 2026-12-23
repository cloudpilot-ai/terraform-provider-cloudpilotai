package workloadautoscaler

import (
	"context"

	"github.com/cloudpilot-ai/terraform-provider-cloudpilotai/pkg/cloudpilot-ai/api"
	commonvalidators "github.com/cloudpilot-ai/terraform-provider-cloudpilotai/pkg/resources/common/validators"
	"github.com/cloudpilot-ai/terraform-provider-cloudpilotai/third_party/cloudflare/customfield"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

func heapBoundAttribute(description string) schema.StringAttribute {
	return schema.StringAttribute{Description: description, Optional: true}
}

func deprecatedStartupMultiplier() schema.StringAttribute {
	return schema.StringAttribute{
		Optional:           true,
		Description:        "Deprecated. Retained for existing configurations and state. Ignored on writes.",
		DeprecationMessage: "Use startup_boost_recommendation_policy_name instead. Startup multipliers are ignored.",
	}
}

func hpaStateFilter(resource string) schema.ListAttribute {
	return schema.ListAttribute{
		Description: "Filter workloads by " + resource + " HPA state. Use paused, compatible, none or unknown.",
		Optional:    true,
		ElementType: types.StringType,
		Validators:  append(commonvalidators.StringListOneOf("paused", "compatible", "none", "unknown"), listvalidator.SizeBetween(1, 4), listvalidator.UniqueValues()),
	}
}

func recommendationSchedulesAttribute(ctx context.Context) schema.ListNestedAttribute {
	return schema.ListNestedAttribute{
		Description: "Ordered time windows for choosing a RecommendationPolicy. Later matches win. Omit to preserve existing rules or set [] to remove them. Requires scheduled VPA support.",
		Optional:    true,
		CustomType:  customfield.NewNestedObjectListType[api.RecommendationScheduleModel](ctx),
		NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
			"name":                       schema.StringAttribute{Required: true, Description: "Unique rule name."},
			"schedule":                   schema.StringAttribute{Required: true, Description: "Five cron fields with an explicit IANA time zone, for example `TZ=UTC 0 9 * * 1-5`."},
			"duration":                   schema.StringAttribute{Required: true, Description: "Positive duration of the window, for example `8h`."},
			"recommendation_policy_name": schema.StringAttribute{Optional: true, Description: "RecommendationPolicy used during the window. Omit to preserve the existing rule or use the default policy for a new rule. An empty string resets to the default."},
			"use_relative_history_data":  schema.BoolAttribute{Optional: true, Description: "Use history from periods where this rule won. Omit to preserve the current setting. Defaults to false for new rules."},
		}},
	}
}

type policyValidator struct{}

func (policyValidator) Description(context.Context) string {
	return "Validate startup and scheduled recommendation policies before applying them."
}

func (v policyValidator) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (policyValidator) ValidateObject(ctx context.Context, req validator.ObjectRequest, resp *validator.ObjectResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value, err := req.ConfigValue.ToTerraformValue(ctx)
	if err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Cannot inspect autoscaling policy", err.Error())
		return
	}
	if !value.IsFullyKnown() {
		return
	}
	var model api.AutoscalingPolicyModel
	resp.Diagnostics.Append(req.ConfigValue.As(ctx, &model, basetypes.ObjectAsOptions{})...)
	if resp.Diagnostics.HasError() {
		return
	}
	// An omitted reference may inherit the existing server policy. Legacy
	// inputs alone cannot supply a startup target. Recheck after GET and merge.
	if model.StartupBoostRecommendationPolicyName.IsNull() &&
		model.StartupBoostMultiplierCPU.ValueString() == "" && model.StartupBoostMultiplierMemory.ValueString() == "" {
		model.StartupBoostEnabled = types.BoolNull()
	}
	if _, err := model.ToResource(ctx); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid autoscaling policy", err.Error())
	}
}

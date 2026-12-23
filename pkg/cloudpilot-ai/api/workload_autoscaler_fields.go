package api

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/cloudpilot-ai/terraform-provider-cloudpilotai/third_party/cloudflare/customfield"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/robfig/cron/v3"
	"k8s.io/apimachinery/pkg/util/validation"
)

func populateStartupBoostFilter(filter *WAWorkloadListFilter, startup types.Bool) {
	if !startup.IsNull() && !startup.IsUnknown() {
		value := startup.ValueBool()
		filter.StartupBoostEnabled = &value
	}
}

func stringSliceValues(values *[]types.String) []string {
	if values == nil {
		return nil
	}
	result := make([]string, len(*values))
	for i, value := range *values {
		result[i] = value.ValueString()
	}
	return result
}

func stringSliceModels(values []string) *[]types.String {
	if values == nil {
		return nil
	}
	result := make([]types.String, len(values))
	for i, value := range values {
		result[i] = types.StringValue(value)
	}
	return &result
}

func applyOptionalString(target **string, value types.String) {
	if value.IsNull() || value.IsUnknown() {
		return
	}
	*target = nil
	if value.ValueString() != "" {
		text := value.ValueString()
		*target = &text
	}
}

func optionalStringValue(value *string) types.String {
	if value == nil {
		return types.StringNull()
	}
	return types.StringValue(*value)
}

func (m *AutoscalingPolicyModel) applyStartupBoost(ap *AutoscalingPolicyResource) {
	managed := !m.StartupBoostEnabled.IsNull() && !m.StartupBoostEnabled.IsUnknown()
	managed = managed || !m.StartupBoostRecommendationPolicyName.IsNull() && !m.StartupBoostRecommendationPolicyName.IsUnknown()
	managed = managed || m.StartupBoostUpdateResources != nil
	managed = managed || !m.StartupBoostMinBoostDuration.IsNull() && !m.StartupBoostMinBoostDuration.IsUnknown()
	managed = managed || !m.StartupBoostMinReadyDuration.IsNull() && !m.StartupBoostMinReadyDuration.IsUnknown()
	if !managed {
		return
	}
	boost := &WorkloadStartupResourceBoost{}
	if ap.Spec.ResourceStartupBoost != nil {
		*boost = *ap.Spec.ResourceStartupBoost
	}
	if !m.StartupBoostEnabled.IsNull() && !m.StartupBoostEnabled.IsUnknown() {
		boost.Enabled = m.StartupBoostEnabled.ValueBool()
	}
	if !m.StartupBoostRecommendationPolicyName.IsNull() && !m.StartupBoostRecommendationPolicyName.IsUnknown() {
		boost.RecommendationPolicyName = m.StartupBoostRecommendationPolicyName.ValueString()
	}
	if m.StartupBoostUpdateResources != nil {
		boost.UpdateResources = stringSliceValues(m.StartupBoostUpdateResources)
	}
	if !m.StartupBoostMinBoostDuration.IsNull() && !m.StartupBoostMinBoostDuration.IsUnknown() {
		boost.MinBoostDuration = m.StartupBoostMinBoostDuration.ValueString()
	}
	if !m.StartupBoostMinReadyDuration.IsNull() && !m.StartupBoostMinReadyDuration.IsUnknown() {
		boost.MinReadyDuration = m.StartupBoostMinReadyDuration.ValueString()
	}
	ap.Spec.ResourceStartupBoost = boost
}

func applyMapString(target map[string]string, key string, value types.String) {
	if value.IsNull() || value.IsUnknown() {
		return
	}
	if value.ValueString() == "" {
		delete(target, key)
	} else {
		target[key] = value.ValueString()
	}
}

func populateStartupBoostModel(model *AutoscalingPolicyModel, boost *WorkloadStartupResourceBoost) {
	if boost == nil {
		return
	}
	model.StartupBoostEnabled = types.BoolValue(boost.Enabled)
	model.StartupBoostRecommendationPolicyName = stringOrNull(boost.RecommendationPolicyName)
	model.StartupBoostUpdateResources = stringSliceModels(boost.UpdateResources)
	model.StartupBoostMinBoostDuration = stringOrNull(boost.MinBoostDuration)
	model.StartupBoostMinReadyDuration = stringOrNull(boost.MinReadyDuration)
}

type RecommendationScheduleModel struct {
	Name                     types.String `tfsdk:"name"`
	Schedule                 types.String `tfsdk:"schedule"`
	Duration                 types.String `tfsdk:"duration"`
	RecommendationPolicyName types.String `tfsdk:"recommendation_policy_name"`
	UseRelativeHistoryData   types.Bool   `tfsdk:"use_relative_history_data"`
}

func (m *AutoscalingPolicyModel) applyRecommendationSchedules(ctx context.Context, ap *AutoscalingPolicyResource) error {
	if m.RecommendationSchedules.IsNullOrUnknown() {
		return nil
	}
	rules, diags := m.RecommendationSchedules.AsStructSliceT(ctx)
	if diags.HasError() {
		return fmt.Errorf("recommendation_schedules: %v", diags)
	}
	if len(rules) == 0 {
		ap.Spec.RecommendationSchedule = nil
		return nil
	}
	previous := make(map[string]RecommendationScheduleRule)
	if current := ap.Spec.RecommendationSchedule; current != nil {
		for _, rule := range current.Rules {
			previous[rule.Name] = rule
		}
	}
	// Rule order determines precedence. Only omitted attributes of the
	// same named rule carry over when the list is reordered.
	schedule := &RecommendationSchedule{}
	for _, model := range rules {
		rule := previous[model.Name.ValueString()]
		rule.Name = model.Name.ValueString()
		rule.Schedule = model.Schedule.ValueString()
		rule.Duration = model.Duration.ValueString()
		applyStringValue(&rule.RecommendationPolicyName, model.RecommendationPolicyName)
		if relative := model.UseRelativeHistoryData; !relative.IsNull() && !relative.IsUnknown() {
			rule.UseRelativeHistoryData = relative.ValueBool()
		}
		schedule.Rules = append(schedule.Rules, rule)
	}
	ap.Spec.RecommendationSchedule = schedule
	return nil
}

func recommendationScheduleModels(ctx context.Context, schedule *RecommendationSchedule) customfield.NestedObjectList[RecommendationScheduleModel] {
	if schedule == nil || len(schedule.Rules) == 0 {
		return customfield.NullObjectList[RecommendationScheduleModel](ctx)
	}
	rules := make([]RecommendationScheduleModel, 0, len(schedule.Rules))
	for _, rule := range schedule.Rules {
		rules = append(rules, RecommendationScheduleModel{
			Name: types.StringValue(rule.Name), Schedule: types.StringValue(rule.Schedule),
			Duration:                 types.StringValue(rule.Duration),
			RecommendationPolicyName: stringOrNull(rule.RecommendationPolicyName),
			UseRelativeHistoryData:   types.BoolValue(rule.UseRelativeHistoryData),
		})
	}
	return customfield.NewObjectListMust(ctx, rules)
}

// SameRules compares rules in selection order. The API normalizes duration
// strings, so an unchanged "2h" can be returned as "2h0m0s".
func (s *RecommendationSchedule) SameRules(other *RecommendationSchedule) bool {
	if s == nil || other == nil {
		return s == other
	}
	return slices.EqualFunc(s.Rules, other.Rules, func(a, b RecommendationScheduleRule) bool {
		left, errLeft := time.ParseDuration(a.Duration)
		right, errRight := time.ParseDuration(b.Duration)
		a.Duration, b.Duration = "", ""
		return a == b && errLeft == nil && errRight == nil && left == right
	})
}

func (s AutoscalingPolicySpec) validateRecommendationPolicies() error {
	boost := s.ResourceStartupBoost
	if boost != nil && boost.Enabled {
		name := boost.RecommendationPolicyName
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("set startup_boost_recommendation_policy_name to a dedicated policy or disable Startup Boost. Deprecated multipliers cannot enable it")
		}
		if len(validation.IsDNS1123Subdomain(name)) > 0 || name == s.RecommendationPolicyName {
			return fmt.Errorf("startup_boost_recommendation_policy_name must be a valid DNS subdomain distinct from recommendation_policy_name")
		}
		if !startupScopesOverlap(s.UpdateResources, boost.UpdateResources) {
			return fmt.Errorf("startup_boost_update_resources must overlap update_resources when Startup Boost is enabled")
		}
	}
	if s.RecommendationSchedule == nil {
		return nil
	}
	seen := make(map[string]bool)
	for i, rule := range s.RecommendationSchedule.Rules {
		if strings.TrimSpace(rule.Name) == "" || seen[rule.Name] {
			return fmt.Errorf("recommendation_schedules[%d].name must be nonempty and unique", i)
		}
		seen[rule.Name] = true
		if boost != nil && boost.Enabled && rule.RecommendationPolicyName == boost.RecommendationPolicyName {
			return fmt.Errorf("recommendation_schedules[%d] cannot use the startup policy", i)
		}
		if err := rule.validateWindow(); err != nil {
			return fmt.Errorf("recommendation_schedules[%d]: %w", i, err)
		}
	}
	return nil
}

func startupScopesOverlap(managed, selected []string) bool {
	for _, axis := range []string{"cpu", "memory"} {
		if (managed == nil || slices.Contains(managed, axis)) && (selected == nil || slices.Contains(selected, axis)) {
			return true
		}
	}
	return false
}

func (r RecommendationScheduleRule) validateWindow() error {
	if duration, err := time.ParseDuration(r.Duration); err != nil || duration <= 0 {
		return fmt.Errorf("duration must be a positive Go duration")
	}
	fields := strings.Fields(r.Schedule)
	if len(fields) != 6 || (!strings.HasPrefix(fields[0], "TZ=") && !strings.HasPrefix(fields[0], "CRON_TZ=")) {
		return fmt.Errorf("schedule requires an explicit IANA time zone and five cron fields")
	}
	_, zone, _ := strings.Cut(fields[0], "=")
	if zone == "" || zone == "Local" || !strings.HasPrefix(r.Schedule, fields[0]+" ") {
		return fmt.Errorf("schedule requires an explicit IANA time zone")
	}
	if _, err := cron.ParseStandard(r.Schedule); err != nil {
		return fmt.Errorf("invalid schedule: %w", err)
	}
	return nil
}

package workloadautoscaler

import (
	"context"
	"testing"

	"github.com/cloudpilot-ai/terraform-provider-cloudpilotai/pkg/cloudpilot-ai/api"
	"github.com/cloudpilot-ai/terraform-provider-cloudpilotai/third_party/cloudflare/customfield"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestSyncPoliciesNullAndUnknownListsLeaveTrackedPoliciesRemote(t *testing.T) {
	ctx := context.Background()
	for _, test := range []struct {
		name        string
		data        WorkloadAutoscalerModel
		wantDeletes int
	}{
		{name: "null", data: WorkloadAutoscalerModel{
			RecommendationPolicies: customfield.NullObjectList[api.RecommendationPolicyModel](ctx),
			AutoscalingPolicies:    customfield.NullObjectList[api.AutoscalingPolicyModel](ctx),
		}},
		{name: "unknown", data: WorkloadAutoscalerModel{
			RecommendationPolicies: customfield.UnknownObjectList[api.RecommendationPolicyModel](ctx),
			AutoscalingPolicies:    customfield.UnknownObjectList[api.AutoscalingPolicyModel](ctx),
		}},
		{name: "empty", data: WorkloadAutoscalerModel{
			RecommendationPolicies: customfield.NewObjectListMust(ctx, []api.RecommendationPolicyModel{}),
			AutoscalingPolicies:    customfield.NewObjectListMust(ctx, []api.AutoscalingPolicyModel{}),
		}, wantDeletes: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &fakeWorkloadAutoscalerClient{}
			w := WorkloadAutoscaler{client: client}
			if err := w.syncPolicies(ctx, &test.data, "cluster", nil, map[string]struct{}{"rp": {}}, map[string]struct{}{"ap": {}}); err != nil {
				t.Fatal(err)
			}
			if len(client.deletedRPs) != test.wantDeletes || len(client.deletedAPs) != test.wantDeletes {
				t.Fatalf("deleted RPs=%v APs=%v, want %d each", client.deletedRPs, client.deletedAPs, test.wantDeletes)
			}
		})
	}
}

func TestTargetReferenceRefreshPreservesNullAndShowsEmptySelectorDrift(t *testing.T) {
	ctx := context.Background()
	for _, selector := range []customfield.NestedObject[api.LabelSelectorModel]{
		customfield.NullObject[api.LabelSelectorModel](ctx),
		customfield.NewObjectMust(ctx, &api.LabelSelectorModel{}),
	} {
		state := customfield.NewObjectListMust(ctx, []api.TargetRefModel{{
			APIVersion: types.StringValue("apps/v1"), Kind: types.StringValue("Deployment"), LabelSelector: selector,
		}})
		remote := customfield.NewObjectListMust(ctx, []api.TargetRefModel{{
			APIVersion: types.StringValue("apps/v1"), Kind: types.StringValue("Deployment"),
			Name: types.StringValue("api"), Namespace: types.StringValue("production"),
			LabelSelector: customfield.NewObjectMust(ctx, &api.LabelSelectorModel{
				MatchLabels: customfield.NewMapMust[types.String](ctx, map[string]types.String{"app": types.StringValue("api")}),
			}),
		}})
		got := preserveTargetRefsStateRepresentation(ctx, state, remote)
		items, diags := got.AsStructSliceT(ctx)
		if diags.HasError() || len(items) != 1 {
			t.Fatalf("refresh items=%#v diagnostics=%v", items, diags)
		}
		if !items[0].Name.IsNull() || !items[0].Namespace.IsNull() {
			t.Fatalf("unmanaged target identity imported: %#v", items[0])
		}
		if selector.IsNull() {
			if !items[0].LabelSelector.IsNull() {
				t.Fatal("unmanaged selector imported")
			}
		} else {
			value, diags := items[0].LabelSelector.Value(ctx)
			if diags.HasError() || value == nil || value.MatchLabels.IsNull() {
				t.Fatalf("remote drift from a cleared selector was hidden: %#v, %v", value, diags)
			}
		}
	}
}

func TestWAProactiveFiltersAndTargetUID(t *testing.T) {
	ctx := context.Background()
	attrs := Schema(ctx).Attributes
	for _, name := range []string{"enable_proactive", "disable_proactive"} {
		filter := attrs[name].(schema.ListNestedAttribute).NestedObject.Attributes
		for _, field := range []string{"cpu_hpa_states", "memory_hpa_states"} {
			if _, ok := filter[field]; !ok {
				t.Fatalf("%s.%s is missing", name, field)
			}
		}
		if _, ok := filter["startup_boost_enabled"]; !ok {
			t.Fatalf("released startup filter missing from %s", name)
		}
	}
	policies := attrs["autoscaling_policies"].(schema.ListNestedAttribute).NestedObject.Attributes
	refs := policies["target_refs"].(schema.ListNestedAttribute).NestedObject.Attributes
	if _, ok := refs["uid"]; !ok {
		t.Fatal("target_refs.uid is missing")
	}
}

type policyCompatibilityClient struct {
	fakeWorkloadAutoscalerClient
	config *api.WAConfiguration
	base   *api.AutoscalingPolicyResource
}

func (c *policyCompatibilityClient) GetAutoscalingPolicy(string, string) (*api.AutoscalingPolicyResource, error) {
	return c.base, nil
}

func (c *policyCompatibilityClient) GetWAConfiguration(string) (*api.WAConfiguration, error) {
	return c.config, nil
}

func TestOlderAPICannotSilentlyBroadenWorkloadSelection(t *testing.T) {
	ctx := t.Context()
	refs := customfield.NewObjectListMust(ctx, []api.TargetRefModel{{UID: types.StringValue("example-uid")}})
	rules := customfield.NewObjectListMust(ctx, []api.RecommendationScheduleModel{{Name: types.StringValue("morning"), Schedule: types.StringValue("TZ=UTC 0 9 * * 1-5"), Duration: types.StringValue("2h")}})
	aps := func(model api.AutoscalingPolicyModel) WorkloadAutoscalerModel {
		return WorkloadAutoscalerModel{AutoscalingPolicies: customfield.NewObjectListMust(ctx, []api.AutoscalingPolicyModel{model})}
	}
	for name, data := range map[string]WorkloadAutoscalerModel{
		"UID":         aps(api.AutoscalingPolicyModel{TargetRefs: refs}),
		"schedule":    aps(api.AutoscalingPolicyModel{RecommendationSchedules: rules}),
		"CPU":         {EnableProactive: customfield.NewObjectListMust(ctx, []api.EnableProactiveModel{{CPUHPAStates: &[]types.String{types.StringValue("none")}}})},
		"memory":      {DisableProactive: customfield.NewObjectListMust(ctx, []api.DisableProactiveModel{{MemoryHPAStates: &[]types.String{types.StringValue("paused")}}})},
		"concurrency": {MaxRecommendationConcurrency: types.Int64Value(5)},
		"grace":       {RecommendationFailureGraceHours: types.Int64Value(0)},
	} {
		t.Run(name, func(t *testing.T) {
			client := &policyCompatibilityClient{config: &api.WAConfiguration{}}
			wa := WorkloadAutoscaler{client: client}
			if _, err := wa.preparePolicies(ctx, &data); err == nil || len(client.updatedWAConfigs) != 0 {
				t.Fatal("wrote unsupported configuration")
			}
			reported := false
			concurrency := 5
			client.config = &api.WAConfiguration{SupportsHPA: &reported, SupportsScheduledVPA: &reported, MaxRecommendationConcurrency: &concurrency}
			if _, err := wa.preparePolicies(ctx, &data); (err != nil) != (name == "UID" || name == "schedule") {
				t.Fatalf("older controller: %v", err)
			}
			reported = true
			if _, err := wa.preparePolicies(ctx, &data); err != nil {
				t.Fatalf("API support missing: %v", err)
			}
		})
	}
}

func TestPolicyPreflightUsesInheritedFields(t *testing.T) {
	ctx := t.Context()
	reported := false
	client := &policyCompatibilityClient{
		config: &api.WAConfiguration{SupportsScheduledVPA: &reported},
		base: &api.AutoscalingPolicyResource{Spec: api.AutoscalingPolicySpec{
			TargetRefs: []api.TypedObjectReference{{APIVersion: "apps/v1", Kind: "Deployment", Name: "app", UID: "example-uid"}},
		}},
	}
	wa := WorkloadAutoscaler{client: client}
	policy := api.AutoscalingPolicyModel{Name: types.StringValue("app"), Enable: types.BoolValue(true)}
	prepare := func() error {
		_, err := wa.preparePolicies(ctx, &WorkloadAutoscalerModel{
			AutoscalingPolicies: customfield.NewObjectListMust(ctx, []api.AutoscalingPolicyModel{policy}),
		})
		return err
	}
	if prepare() == nil {
		t.Fatal("an old controller could ignore the stored UID")
	}
	policy.Enable = types.BoolValue(false)
	if err := prepare(); err != nil {
		t.Fatalf("disable policy: %v", err)
	}
	policy.Enable = types.BoolValue(true)
	policy.TargetRefs = customfield.NewObjectListMust(ctx, []api.TargetRefModel{{
		APIVersion: types.StringValue("apps/v1"), Kind: types.StringValue("Deployment"), Name: types.StringValue("app"), UID: types.StringValue(""),
	}})
	if err := prepare(); err != nil {
		t.Fatalf("remove UID: %v", err)
	}
	policy.StartupBoostEnabled = types.BoolValue(true)
	if prepare() == nil {
		t.Fatal("enabled boost without an inherited reference passed preflight")
	}
	if len(client.updatedWAConfigs) > 0 {
		t.Fatal("preflight wrote cluster settings")
	}
}

func TestUnsupportedScheduleAllowsOnlyDisableOrClear(t *testing.T) {
	ctx := t.Context()
	reported := false
	client := &policyCompatibilityClient{config: &api.WAConfiguration{SupportsScheduledVPA: &reported}}
	wa := WorkloadAutoscaler{client: client}
	rule := api.RecommendationScheduleModel{Name: types.StringValue("morning"), Schedule: types.StringValue("TZ=UTC 0 9 * * 1-5"), Duration: types.StringValue("2h")}
	prepare := func(rules ...api.RecommendationScheduleModel) error {
		model := api.AutoscalingPolicyModel{
			Name: types.StringValue("app"), Enable: types.BoolValue(false),
			RecommendationSchedules: customfield.NewObjectListMust(ctx, rules),
		}
		_, err := wa.preparePolicies(ctx, &WorkloadAutoscalerModel{
			AutoscalingPolicies: customfield.NewObjectListMust(ctx, []api.AutoscalingPolicyModel{model}),
		})
		return err
	}
	if prepare(rule) == nil {
		t.Error("the API rejects a new disabled schedule before the controller upgrade")
	}
	client.base = &api.AutoscalingPolicyResource{Enable: true, Spec: api.AutoscalingPolicySpec{
		RecommendationSchedule: &api.RecommendationSchedule{Rules: []api.RecommendationScheduleRule{{
			Name: "morning", Schedule: rule.Schedule.ValueString(), Duration: "2h0m0s",
		}}},
	}}
	if err := prepare(rule); err != nil {
		t.Errorf("disabling an unchanged schedule: %v", err)
	}
	client.base.Enable = false
	if prepare(rule) == nil {
		t.Error("rewrote a schedule that was already disabled")
	}
	client.base.Enable = true
	rule.Duration = types.StringValue("1h")
	if prepare(rule) == nil {
		t.Error("edited a schedule while disabling the policy")
	}
	if err := prepare(); err != nil {
		t.Errorf("clearing schedule: %v", err)
	}
}

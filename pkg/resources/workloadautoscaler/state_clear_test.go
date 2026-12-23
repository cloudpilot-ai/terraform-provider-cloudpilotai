package workloadautoscaler

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/cloudpilot-ai/terraform-provider-cloudpilotai/pkg/cloudpilot-ai/api"
	"github.com/cloudpilot-ai/terraform-provider-cloudpilotai/third_party/cloudflare/customfield"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestRecommendationPolicyClearsSurviveWriteReadAndReapply(t *testing.T) {
	ctx := context.Background()
	var base api.RecommendationPolicyResource
	if err := json.Unmarshal([]byte(`{"name":"java","spec":{"strategyType":"percentile","historyWindowDuration":{"cpu":"24h","memory":"24h"},"evaluationPeriod":"1m","buffer":{"cpu":"10%","memory":"20%"},"limits":{"requestMin":{"cpu":"100m","memory":"128Mi"},"requestMax":{"cpu":"2","memory":"1Gi"}},"jvm":{"heapBuffer":"25%","minHeapXms":"128Mi","maxHeapXms":"1Gi","minHeapXmx":"256Mi","maxHeapXmx":"2Gi","minHeapXmsRatioOfMemory":"0.2","recentNonHeapWindow":"2h"}}}`), &base); err != nil {
		t.Fatal(err)
	}
	clear := types.StringValue("")
	configured := api.RecommendationPolicyModel{
		Name: types.StringValue("java"), HistoryWindowCPU: types.StringValue("24h"),
		HistoryWindowMemory: types.StringValue("24h"), EvaluationPeriod: types.StringValue("1m"),
		BufferCPU: clear, BufferMemory: clear,
		RequestMinCPU: clear, RequestMinMemory: clear, RequestMaxCPU: clear, RequestMaxMemory: clear,
		JVMHeapBuffer: clear, JVMMinHeapXms: clear, JVMMaxHeapXms: clear, JVMMinHeapXmx: clear, JVMMaxHeapXmx: clear,
		JVMMinHeapXmsRatioOfMemory: clear, JVMRecentNonHeapWindow: clear,
	}
	updated := configured.ToResourceFromBase(&base)
	var remote api.RecommendationPolicyResource
	payload := policyJSON(t, updated)
	if err := json.Unmarshal(payload, &remote); err != nil {
		t.Fatal(err)
	}
	data := WorkloadAutoscalerModel{RecommendationPolicies: customfield.NewObjectListMust(ctx, []api.RecommendationPolicyModel{configured})}
	if err := hydratePostWriteState(ctx, &fakePostWriteStateHydratorClient{recommendationPolicies: []api.RecommendationPolicyResource{remote}}, "cluster", &data); err != nil {
		t.Fatal(err)
	}
	policies, diags := data.RecommendationPolicies.AsStructSliceT(ctx)
	if diags.HasError() || len(policies) != 1 {
		t.Fatalf("recommendation policies=%#v diagnostics=%v", policies, diags)
	}
	got := policies[0]
	for name, value := range map[string]types.String{
		"buffer CPU": got.BufferCPU, "buffer memory": got.BufferMemory,
		"request min CPU": got.RequestMinCPU, "request min memory": got.RequestMinMemory,
		"request max CPU": got.RequestMaxCPU, "request max memory": got.RequestMaxMemory,
		"heap buffer": got.JVMHeapBuffer, "min Xms": got.JVMMinHeapXms, "max Xms": got.JVMMaxHeapXms,
		"min Xmx": got.JVMMinHeapXmx, "max Xmx": got.JVMMaxHeapXmx,
		"heap ratio": got.JVMMinHeapXmsRatioOfMemory, "non-heap window": got.JVMRecentNonHeapWindow,
	} {
		if !value.Equal(clear) {
			t.Errorf("%s=%v, want explicit empty string", name, value)
		}
	}
	reapplied := got.ToResourceFromBase(&remote)
	if reapplied.Spec.Buffer != nil || reapplied.Spec.Limits.RequestMin != nil || reapplied.Spec.Limits.RequestMax != nil {
		t.Fatalf("reapply resurrected a resource bound: %s", policyJSON(t, reapplied))
	}
	jvm := reapplied.Spec.JVM
	if jvm == nil || jvm.HeapBuffer != nil || jvm.MinHeapXms != nil || jvm.MaxHeapXms != nil || jvm.MinHeapXmx != nil || jvm.MaxHeapXmx != nil || jvm.MinHeapXmsRatioOfMemory != nil || jvm.RecentNonHeapWindow != nil {
		t.Fatalf("reapply resurrected a JVM setting: %s", policyJSON(t, reapplied))
	}
}

func TestAutoscalingPolicyClearsAndFalseValuesSurviveWriteReadAndReapply(t *testing.T) {
	ctx := context.Background()
	var base api.AutoscalingPolicyResource
	if err := json.Unmarshal([]byte(`{"name":"app","enable":true,"spec":{"recommendationPolicyName":"steady","priority":9,"disableRuntimeOptimization":true,"updateResources":["cpu","memory"],"driftThresholds":{"cpu":"10%","memory":"20%"},"targetRefs":[{"apiVersion":"apps/v1","kind":"Deployment","name":"api","labelSelector":{"matchLabels":{"app":"api"}}}],"updateSchedule":[{"name":"window","schedule":"0 9 * * *","duration":"8h","mode":"inplace"}],"limitPolicies":{"cpu":{"removeLimit":true}},"resourceStartupBoost":{"enabled":true,"recommendationPolicyName":"startup","minBoostDuration":"3m","minReadyDuration":"1m","resourceMultipliers":{"cpu":"2","memory":"2"}},"inPlaceFallback":{"defaultPolicy":"recreate","reasonPolicies":{"JVMHeapDrift":"hold"}}}}`), &base); err != nil {
		t.Fatal(err)
	}
	clear := types.StringValue("")
	configured := api.AutoscalingPolicyModel{
		Name: types.StringValue("app"), RecommendationPolicyName: types.StringValue("steady"),
		Enable: types.BoolValue(false), Priority: types.Int64Value(0), DisableRuntimeOptimization: types.BoolValue(false),
		UpdateResources: &[]types.String{}, DriftThresholdCPU: clear, DriftThresholdMemory: clear,
		TargetRefs: customfield.NewObjectListMust(ctx, []api.TargetRefModel{{
			APIVersion: types.StringValue("apps/v1"), Kind: types.StringValue("Deployment"), Name: types.StringValue("api"),
			LabelSelector: customfield.NewObjectMust(ctx, &api.LabelSelectorModel{}),
		}}),
		UpdateSchedules: customfield.NewObjectListMust(ctx, []api.UpdateScheduleModel{{
			Name: types.StringValue("window"), Schedule: clear, Duration: clear, Mode: types.StringValue("inplace"),
		}}),
		LimitPolicies: customfield.NewObjectListMust(ctx, []api.LimitPolicyModel{{
			Resource: types.StringValue("cpu"), RemoveLimit: types.BoolValue(false), KeepLimit: types.BoolValue(false),
		}}),
		StartupBoostEnabled: types.BoolValue(false), StartupBoostRecommendationPolicyName: clear,
		StartupBoostMinBoostDuration: clear, StartupBoostMinReadyDuration: clear,
		StartupBoostMultiplierCPU: clear, StartupBoostMultiplierMemory: clear,
		InPlaceFallbackReasonPolicies: customfield.NewMapMust[types.String](ctx, map[string]types.String{}),
	}
	updated, err := configured.ToResourceFromBase(ctx, &base)
	if err != nil {
		t.Fatal(err)
	}
	payload := policyJSON(t, updated)
	var remote api.AutoscalingPolicyResource
	if err := json.Unmarshal(payload, &remote); err != nil {
		t.Fatal(err)
	}
	// The server uses metav1.Duration and materializes omitted durations as 0s.
	remote.Spec.ResourceStartupBoost.MinBoostDuration = "0s"
	remote.Spec.ResourceStartupBoost.MinReadyDuration = "0s"
	remote.Spec.UpdateSchedule[0].Duration = "0s"
	data := WorkloadAutoscalerModel{AutoscalingPolicies: customfield.NewObjectListMust(ctx, []api.AutoscalingPolicyModel{configured})}
	if err := hydratePostWriteState(ctx, &fakePostWriteStateHydratorClient{autoscalingPolicies: []api.AutoscalingPolicyResource{remote}}, "cluster", &data); err != nil {
		t.Fatal(err)
	}
	policies, diags := data.AutoscalingPolicies.AsStructSliceT(ctx)
	if diags.HasError() || len(policies) != 1 {
		t.Fatalf("autoscaling policies=%#v diagnostics=%v", policies, diags)
	}
	got := policies[0]
	for name, value := range map[string]types.String{
		"CPU drift": got.DriftThresholdCPU, "memory drift": got.DriftThresholdMemory,
		"startup RP":         got.StartupBoostRecommendationPolicyName,
		"min boost duration": got.StartupBoostMinBoostDuration, "min ready duration": got.StartupBoostMinReadyDuration,
		"CPU multiplier": got.StartupBoostMultiplierCPU, "memory multiplier": got.StartupBoostMultiplierMemory,
	} {
		if !value.Equal(clear) {
			t.Errorf("%s=%v, want explicit empty string", name, value)
		}
	}
	if got.UpdateResources == nil || len(*got.UpdateResources) != 0 || !got.Priority.Equal(types.Int64Value(0)) || !got.Enable.Equal(types.BoolValue(false)) || !got.DisableRuntimeOptimization.Equal(types.BoolValue(false)) || !got.StartupBoostEnabled.Equal(types.BoolValue(false)) {
		t.Fatalf("empty scope, zero or false was lost: %#v", got)
	}
	schedules, diags := got.UpdateSchedules.AsStructSliceT(ctx)
	if diags.HasError() || len(schedules) != 1 || !schedules[0].Schedule.Equal(clear) || !schedules[0].Duration.Equal(clear) {
		t.Fatalf("schedule clear lost: %#v diagnostics=%v", schedules, diags)
	}
	limits, diags := got.LimitPolicies.AsStructSliceT(ctx)
	if diags.HasError() || len(limits) != 1 || !limits[0].RemoveLimit.Equal(types.BoolValue(false)) || !limits[0].KeepLimit.Equal(types.BoolValue(false)) {
		t.Fatalf("explicit false action state lost: %#v diagnostics=%v", limits, diags)
	}
	refs, diags := got.TargetRefs.AsStructSliceT(ctx)
	if diags.HasError() || len(refs) != 1 || refs[0].LabelSelector.IsNull() {
		t.Fatalf("explicit empty selector lost: %#v diagnostics=%v", refs, diags)
	}
	reapplied, err := got.ToResourceFromBase(ctx, &remote)
	if err != nil {
		t.Fatal(err)
	}
	if reapplied.Spec.UpdateResources == nil || len(reapplied.Spec.UpdateResources) != 0 || reapplied.Spec.TargetRefs[0].LabelSelector != nil || len(reapplied.Spec.InPlaceFallback.ReasonPolicies) != 0 || len(reapplied.Spec.DriftThresholds) != 0 || len(reapplied.Spec.ResourceStartupBoost.ResourceMultipliers) != 0 {
		t.Fatalf("reapply resurrected cleared fields: %s", policyJSON(t, reapplied))
	}
	policy := reapplied.Spec.LimitPolicies["cpu"]
	if policy.RemoveLimit != nil || policy.KeepLimit != nil {
		t.Fatalf("explicit false actions must stay omitted for the server CRD: %s", policyJSON(t, reapplied))
	}
}

func TestStartupResourceScopeRejectsEmptyWhileManagedScopeAllowsIt(t *testing.T) {
	ctx := context.Background()
	attrs := autoscalingPolicyAttributes(ctx)
	for _, tc := range []struct {
		name      string
		wantError bool
	}{
		{name: "update_resources"},
		{name: "startup_boost_update_resources", wantError: true},
	} {
		attribute := attrs[tc.name]
		var response validator.ListResponse
		for _, check := range attribute.(interface{ ListValidators() []validator.List }).ListValidators() {
			check.ValidateList(ctx, validator.ListRequest{ConfigValue: types.ListValueMust(types.StringType, nil)}, &response)
		}
		if response.Diagnostics.HasError() != tc.wantError {
			t.Errorf("%s empty-list diagnostics=%v want error=%v", tc.name, response.Diagnostics, tc.wantError)
		}
	}
}

func TestNullMapValuesRemainUnmanagedThroughPolicyHydration(t *testing.T) {
	ctx := context.Background()
	configured := api.AutoscalingPolicyModel{
		Name: types.StringValue("app"),
		TargetRefs: customfield.NewObjectListMust(ctx, []api.TargetRefModel{{
			APIVersion: types.StringValue("apps/v1"), Kind: types.StringValue("Deployment"), Name: types.StringValue("api"),
			LabelSelector: customfield.NewObjectMust(ctx, &api.LabelSelectorModel{
				MatchLabels: customfield.NewMapMust[types.String](ctx, map[string]types.String{
					"app": types.StringNull(), "absent": types.StringNull(), "team": types.StringValue("platform"),
				}),
			}),
		}}),
		InPlaceFallbackReasonPolicies: customfield.NewMapMust[types.String](ctx, map[string]types.String{
			"JVMHeapDrift": types.StringNull(), "QoSChangeForbidden": types.StringNull(), "PodResizePending": types.StringValue("recreate"),
		}),
	}
	base := api.AutoscalingPolicyResource{Name: "app", Spec: api.AutoscalingPolicySpec{
		TargetRefs: []api.TypedObjectReference{{APIVersion: "apps/v1", Kind: "Deployment", Name: "api", LabelSelector: &api.LabelSelector{
			MatchLabels: map[string]string{"app": "api"},
		}}},
		InPlaceFallback: &api.InPlaceFallback{DefaultPolicy: "recreate", ReasonPolicies: map[string]string{"JVMHeapDrift": "hold"}},
	}}
	remote, err := configured.ToResourceFromBase(ctx, &base)
	if err != nil {
		t.Fatal(err)
	}
	data := WorkloadAutoscalerModel{AutoscalingPolicies: customfield.NewObjectListMust(ctx, []api.AutoscalingPolicyModel{configured})}
	if err := hydratePostWriteState(ctx, &fakePostWriteStateHydratorClient{autoscalingPolicies: []api.AutoscalingPolicyResource{*remote}}, "cluster", &data); err != nil {
		t.Fatal(err)
	}
	policies, diags := data.AutoscalingPolicies.AsStructSliceT(ctx)
	if diags.HasError() || len(policies) != 1 {
		t.Fatalf("policies=%#v diagnostics=%v", policies, diags)
	}
	refs, diags := policies[0].TargetRefs.AsStructSliceT(ctx)
	if diags.HasError() || len(refs) != 1 {
		t.Fatalf("refs=%#v diagnostics=%v", refs, diags)
	}
	selector, diags := refs[0].LabelSelector.Value(ctx)
	if diags.HasError() || selector == nil {
		t.Fatalf("selector=%#v diagnostics=%v", selector, diags)
	}
	labels, diags := selector.MatchLabels.Value(ctx)
	if diags.HasError() || !labels["app"].IsNull() || !labels["absent"].IsNull() || labels["team"].ValueString() != "platform" {
		t.Fatalf("label map=%#v diagnostics=%v", labels, diags)
	}
	reasons, diags := policies[0].InPlaceFallbackReasonPolicies.Value(ctx)
	if diags.HasError() || !reasons["JVMHeapDrift"].IsNull() || !reasons["QoSChangeForbidden"].IsNull() || reasons["PodResizePending"].ValueString() != "recreate" {
		t.Fatalf("reason map=%#v diagnostics=%v", reasons, diags)
	}
	reapplied, err := policies[0].ToResourceFromBase(ctx, remote)
	if err != nil {
		t.Fatal(err)
	}
	if reapplied.Spec.TargetRefs[0].LabelSelector.MatchLabels["app"] != "api" || reapplied.Spec.InPlaceFallback.ReasonPolicies["JVMHeapDrift"] != "hold" {
		t.Fatalf("unmanaged existing map value changed: %s", policyJSON(t, reapplied))
	}
	if _, present := reapplied.Spec.TargetRefs[0].LabelSelector.MatchLabels["absent"]; present {
		t.Fatal("an unmanaged absent label was created")
	}
	if _, present := reapplied.Spec.InPlaceFallback.ReasonPolicies["QoSChangeForbidden"]; present {
		t.Fatal("an unmanaged absent reason policy was created")
	}
}

func policyJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestStartupMultiplierInputsAreDeprecatedAndStateOnly(t *testing.T) {
	ctx := t.Context()
	attrs := autoscalingPolicyAttributes(ctx)
	for _, name := range []string{"startup_boost_multiplier_cpu", "startup_boost_multiplier_memory"} {
		if attrs[name].GetDeprecationMessage() == "" {
			t.Fatalf("missing deprecation warning for %s", name)
		}
	}
	for _, v := range []types.String{types.StringNull(), types.StringValue(""), types.StringValue("2.0")} {
		state := api.AutoscalingPolicyModel{StartupBoostMultiplierCPU: v, StartupBoostMultiplierMemory: v}
		got := preserveAutoscalingPolicyStateRepresentation(ctx, api.AutoscalingPolicyModel{}, state)
		if !got.StartupBoostMultiplierCPU.Equal(v) || !got.StartupBoostMultiplierMemory.Equal(v) {
			t.Fatalf("drift for %v", v)
		}
		ap, err := got.ToResource(ctx)
		if err != nil || ap.Spec.ResourceStartupBoost != nil {
			t.Fatalf("deprecated values created startup block: %v, %v", ap, err)
		}
	}
}

func TestStartupConfigValidationDefersUnknownAndInheritedValues(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []struct {
		name            string
		enabled         bool
		startup, legacy types.String
		wantError       bool
	}{
		{"legacy only", true, types.StringNull(), types.StringValue("2"), true},
		{"mixed", true, types.StringValue("warm"), types.StringValue("2"), false},
		{"disabled", false, types.StringNull(), types.StringValue("2"), false},
		{"inherit from API", true, types.StringNull(), types.StringNull(), false},
		{"unknown", true, types.StringUnknown(), types.StringValue("2"), false},
		{"empty", true, types.StringValue(""), types.StringNull(), true},
		{"same name", true, types.StringValue("steady"), types.StringNull(), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			policy := api.AutoscalingPolicyModel{RecommendationPolicyName: types.StringValue("steady"), StartupBoostEnabled: types.BoolValue(tc.enabled), StartupBoostRecommendationPolicyName: tc.startup, StartupBoostMultiplierCPU: tc.legacy}
			value := customfield.NewObjectMust(ctx, &policy)
			var response validator.ObjectResponse
			policyValidator{}.ValidateObject(ctx, validator.ObjectRequest{ConfigValue: value.ObjectValue}, &response)
			if response.Diagnostics.HasError() != tc.wantError {
				t.Fatalf("diagnostics: %v", response.Diagnostics)
			}
		})
	}
}

func TestWARecommendationSettingsRoundTrip(t *testing.T) {
	ctx := t.Context()
	settings := waConfigurationAttributes(ctx)
	for _, tc := range []struct {
		key      string
		min, max int64
	}{
		{"max_recommendation_concurrency", 1, 25},
		{"recommendation_failure_grace_hours", 0, 72},
	} {
		for _, v := range []int64{tc.min - 1, tc.min, tc.max, tc.max + 1} {
			var response validator.Int64Response
			attr, ok := settings[tc.key].(interface{ Int64Validators() []validator.Int64 })
			if !ok {
				t.Fatalf("missing validators on %s", tc.key)
			}
			for _, check := range attr.Int64Validators() {
				check.ValidateInt64(ctx, validator.Int64Request{ConfigValue: types.Int64Value(v)}, &response)
			}
			if response.Diagnostics.HasError() != (v < tc.min || v > tc.max) {
				t.Fatalf("%s=%d, diagnostics=%v", tc.key, v, response.Diagnostics)
			}
		}
	}
	config := WorkloadAutoscalerModel{MaxRecommendationConcurrency: types.Int64Value(25), RecommendationFailureGraceHours: types.Int64Value(0)}.ToWAConfiguration()
	supported := true
	config.SupportsHPA = &supported
	config.SupportsScheduledVPA = &supported
	encoded, err := json.Marshal(config)
	if err != nil || string(encoded) != `{"maxRecommendationConcurrency":25,"recommendationFailureGraceHours":0}` {
		t.Fatalf("wire config=%s err=%v", encoded, err)
	}
	var data WorkloadAutoscalerModel
	mergeWAConfigurationFromAPI(&data, config, false)
	if !data.MaxRecommendationConcurrency.IsNull() || !data.RecommendationFailureGraceHours.IsNull() {
		t.Fatal("unmanaged settings appeared in state")
	}
	mergeWAConfigurationFromAPI(&data, config, true)
	if data.MaxRecommendationConcurrency.ValueInt64() != 25 || !data.RecommendationFailureGraceHours.Equal(types.Int64Value(0)) {
		t.Fatal("import lost explicit zero")
	}
	data.MaxRecommendationConcurrency = types.Int64Unknown()
	data.RecommendationFailureGraceHours = types.Int64Null()
	if out := data.ToWAConfiguration(); out.MaxRecommendationConcurrency != nil || out.RecommendationFailureGraceHours != nil {
		t.Fatal("unknown or omitted setting sent to API")
	}
}

func TestRecommendationScheduleReadbackPreservesPrecedenceAndRepresentation(t *testing.T) {
	ctx := t.Context()
	a, b := api.RecommendationScheduleModel{Name: types.StringValue("a"), Duration: types.StringValue("1h")}, api.RecommendationScheduleModel{Name: types.StringValue("b"), RecommendationPolicyName: types.StringValue(""), UseRelativeHistoryData: types.BoolValue(false)}
	prior := customfield.NewObjectListMust(ctx, []api.RecommendationScheduleModel{a, b})
	a.Duration = types.StringValue("1h0m0s")
	a.UseRelativeHistoryData = types.BoolValue(true)
	b.RecommendationPolicyName = types.StringNull()
	remote := customfield.NewObjectListMust(ctx, []api.RecommendationScheduleModel{b, a})
	got := preserveRecommendationSchedules(ctx, prior, remote)
	items, diags := got.AsStructSliceT(ctx)
	if diags.HasError() || len(items) != 2 || items[0].Name.ValueString() != "b" || !items[0].RecommendationPolicyName.Equal(types.StringValue("")) || !items[0].UseRelativeHistoryData.Equal(types.BoolValue(false)) || items[1].Duration.ValueString() != "1h" || !items[1].UseRelativeHistoryData.IsNull() {
		t.Fatalf("unexpected managed schedule state: %v %v", items, diags)
	}
	empty := customfield.NewObjectListMust(ctx, []api.RecommendationScheduleModel{})
	omitted := customfield.NullObjectList[api.RecommendationScheduleModel](ctx)
	if !preserveRecommendationSchedules(ctx, empty, omitted).Equal(empty) || !preserveRecommendationSchedules(ctx, omitted, remote).IsNull() {
		t.Fatal("empty and unmanaged schedules were conflated")
	}
}

func TestTargetUIDRefreshReservesManagedBindings(t *testing.T) {
	ctx := t.Context()
	ref := func(uid types.String) api.TargetRefModel {
		return api.TargetRefModel{APIVersion: types.StringValue("apps/v1"), Kind: types.StringValue("Deployment"), Name: types.StringValue("app"), UID: uid}
	}
	for _, tc := range []struct {
		uid    string
		remote types.String
	}{
		{"bound", types.StringValue("bound")},
		{"", types.StringNull()},
	} {
		wanted := customfield.NewObjectListMust(ctx, []api.TargetRefModel{ref(types.StringNull()), ref(types.StringValue(tc.uid))})
		refresh := func(first types.String) customfield.NestedObjectList[api.TargetRefModel] {
			bound, other := ref(first), ref(types.StringValue("other"))
			bound.Namespace, other.Namespace = types.StringValue("blue"), types.StringValue("green")
			remote := customfield.NewObjectListMust(ctx, []api.TargetRefModel{bound, other})
			return preserveTargetRefsStateRepresentation(ctx, wanted, remote)
		}
		got := refresh(tc.remote)
		if !wanted.Equal(got) {
			t.Errorf("an unmanaged target consumed the binding for %q: %v", tc.uid, got)
		}
		changed, diags := refresh(types.StringValue("changed")).AsStructSliceT(ctx)
		if diags.HasError() || len(changed) != 2 || changed[0].UID.ValueString() != "changed" || changed[0].Namespace.ValueString() != "blue" {
			t.Errorf("external change to binding %q was hidden: %v", tc.uid, changed)
		}
	}
}

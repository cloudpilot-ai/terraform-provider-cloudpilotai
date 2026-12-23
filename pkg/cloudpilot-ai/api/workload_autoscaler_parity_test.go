package api

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/cloudpilot-ai/terraform-provider-cloudpilotai/third_party/cloudflare/customfield"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestRecommendationPolicyUpdatesPreserveModernAndUnknownFields(t *testing.T) {
	raw := `{"name":"java","spec":{"strategyType":"percentile","historyWindowDuration":{"cpu":"24h","memory":"24h"},"evaluationPeriod":"1m","jvm":{"minHeapXms":"25%","maxHeapXms":"1Gi","minHeapXmx":"512Mi","maxHeapXmx":"4Gi","futureFloor":{"enabled":false,"count":0}},"futurePolicy":null}}`
	var base RecommendationPolicyResource
	if err := json.Unmarshal([]byte(raw), &base); err != nil {
		t.Fatal(err)
	}
	model := RecommendationPolicyModelFromResource(&base)
	if model.JVMMaxHeapXms.ValueString() != "1Gi" || model.JVMMinHeapXmx.ValueString() != "512Mi" || model.JVMMaxHeapXmx.ValueString() != "4Gi" {
		t.Fatalf("heap fields missing in read: %#v", model)
	}
	model.BufferCPU = types.StringValue("10%")
	model.JVMMinHeapXmx = types.StringValue("")
	updated := model.ToResourceFromBase(&base)
	encoded, err := json.Marshal(updated)
	if err != nil {
		t.Fatal(err)
	}
	spec := decodePolicySpec(t, encoded)
	jvm := spec["jvm"].(map[string]any)
	if jvm["maxHeapXms"] != "1Gi" || jvm["maxHeapXmx"] != "4Gi" || jvm["minHeapXms"] != "25%" {
		t.Fatalf("modern heap fields lost: %s", encoded)
	}
	if _, ok := jvm["minHeapXmx"]; ok {
		t.Fatalf("cleared known field restored: %s", encoded)
	}
	if !reflect.DeepEqual(jvm["futureFloor"], map[string]any{"enabled": false, "count": float64(0)}) {
		t.Fatalf("future JVM fields lost: %s", encoded)
	}
	if value, ok := spec["futurePolicy"]; !ok || value != nil {
		t.Fatalf("unknown null lost: %s", encoded)
	}
	if base.Spec.JVM.MinHeapXmx == nil {
		t.Fatal("update mutated base policy")
	}
}

func TestAutoscalingPolicyUpdatesPreserveStartupPolicyAndTargetFields(t *testing.T) {
	ctx := context.Background()
	raw := `{"name":"application","enable":true,"spec":{"recommendationPolicyName":"steady","priority":9,"disableRuntimeOptimization":true,"targetRefs":[{"apiVersion":"apps/v1","kind":"Deployment","name":"app","namespace":"test","futureTarget":true}],"resourceStartupBoost":{"enabled":true,"recommendationPolicyName":"startup","updateResources":["memory"],"minBoostDuration":"3m","futureBoost":false},"futureSpec":0}}`
	var base AutoscalingPolicyResource
	if err := json.Unmarshal([]byte(raw), &base); err != nil {
		t.Fatal(err)
	}
	model := AutoscalingPolicyModelFromResource(ctx, &base)
	if model.StartupBoostRecommendationPolicyName.ValueString() != "startup" || model.StartupBoostUpdateResources == nil {
		t.Fatal("startup fields missing in read")
	}
	model.Priority = types.Int64Value(0)
	model.DisableRuntimeOptimization = types.BoolValue(false)
	refs, diags := model.TargetRefs.AsStructSliceT(ctx)
	if diags.HasError() {
		t.Fatal(diags)
	}
	model.TargetRefs = customfield.NewObjectListMust(ctx, refs)
	updated, err := model.ToResourceFromBase(ctx, &base)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(updated)
	if err != nil {
		t.Fatal(err)
	}
	spec := decodePolicySpec(t, encoded)
	boost := spec["resourceStartupBoost"].(map[string]any)
	if boost["recommendationPolicyName"] != "startup" || !reflect.DeepEqual(boost["updateResources"], []any{"memory"}) || boost["futureBoost"] != false {
		t.Fatalf("startup behavior lost: %s", encoded)
	}
	ref := spec["targetRefs"].([]any)[0].(map[string]any)
	if ref["futureTarget"] != true {
		t.Fatalf("target fields lost: %s", encoded)
	}
	if _, ok := spec["priority"]; ok {
		t.Fatalf("zero priority resurrected: %s", encoded)
	}
	if _, ok := spec["disableRuntimeOptimization"]; ok {
		t.Fatalf("false flag resurrected: %s", encoded)
	}
	if spec["futureSpec"] != float64(0) {
		t.Fatalf("future zero lost: %s", encoded)
	}
}

func TestStartupBoostCanBeUpdatedWithoutEnablingOrResettingOtherFields(t *testing.T) {
	ctx := context.Background()
	base := &AutoscalingPolicyResource{Name: "app", Spec: AutoscalingPolicySpec{ResourceStartupBoost: &WorkloadStartupResourceBoost{Enabled: true, RecommendationPolicyName: "startup", UpdateResources: []string{"memory"}, MinBoostDuration: "3m"}}}
	model := AutoscalingPolicyModel{Name: types.StringValue("app"), RecommendationPolicyName: types.StringValue("steady"), StartupBoostMinReadyDuration: types.StringValue("30s")}
	updated, err := model.ToResourceFromBase(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	boost := updated.Spec.ResourceStartupBoost
	if !boost.Enabled || boost.RecommendationPolicyName != "startup" || boost.MinBoostDuration != "3m" || boost.MinReadyDuration != "30s" {
		t.Fatalf("partial startup update reset fields: %#v", boost)
	}
	model.StartupBoostEnabled = types.BoolValue(false)
	updated, err = model.ToResourceFromBase(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Spec.ResourceStartupBoost.Enabled || updated.Spec.ResourceStartupBoost.RecommendationPolicyName != "startup" {
		t.Fatalf("disable lost configuration: %#v", updated.Spec.ResourceStartupBoost)
	}
	if !base.Spec.ResourceStartupBoost.Enabled {
		t.Fatal("update mutated base startup config")
	}
}

func TestProactiveStartupBoostFilterIncludesExplicitFalse(t *testing.T) {
	model := EnableProactiveModel{StartupBoostEnabled: types.BoolValue(false)}
	request := model.ToRequest()
	if request.ListFilter.StartupBoostEnabled == nil || *request.ListFilter.StartupBoostEnabled {
		t.Fatal("explicit false startup filter was dropped")
	}
	disabled := DisableProactiveModel{StartupBoostEnabled: model.StartupBoostEnabled}
	if !reflect.DeepEqual(request.ListFilter, disabled.ToRequest().ListFilter) {
		t.Fatal("enable/disable filter mappings differ")
	}
}

func decodePolicySpec(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil {
		t.Fatal(err)
	}
	return object["spec"].(map[string]any)
}

func TestRecommendationPolicyRetainsUnknownOnlyJVMConfiguration(t *testing.T) {
	var base RecommendationPolicyResource
	if err := json.Unmarshal([]byte(`{"name":"java","spec":{"jvm":{"futureKnob":false}}}`), &base); err != nil {
		t.Fatal(err)
	}
	model := RecommendationPolicyModel{Name: types.StringValue("java")}
	encoded, err := json.Marshal(model.ToResourceFromBase(&base))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decodePolicySpec(t, encoded)["jvm"], map[string]any{"futureKnob": false}) {
		t.Fatalf("unknown-only JVM configuration was erased: %s", encoded)
	}
}

func TestAutoscalingPolicyRawJSONRetainsUnknownFieldsAcrossSelectorReordering(t *testing.T) {
	ctx := context.Background()
	raw := `{"name":"application","enable":true,"spec":{"recommendationPolicyName":"steady","targetRefs":[{"apiVersion":"apps/v1","kind":"Deployment","labelSelector":{"matchLabels":{"app":"a"}},"futureTarget":"a"},{"apiVersion":"apps/v1","kind":"Deployment","labelSelector":{"matchLabels":{"app":"b"}},"futureTarget":"b"}]}}`
	var base AutoscalingPolicyResource
	if err := json.Unmarshal([]byte(raw), &base); err != nil {
		t.Fatal(err)
	}
	model := AutoscalingPolicyModelFromResource(ctx, &base)
	refs, diags := model.TargetRefs.AsStructSliceT(ctx)
	if diags.HasError() {
		t.Fatal(diags)
	}
	model.TargetRefs = customfield.NewObjectListMust(ctx, []TargetRefModel{refs[1], refs[0]})
	updated, err := model.ToResourceFromBase(ctx, &base)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(updated)
	if err != nil {
		t.Fatal(err)
	}
	targets := decodePolicySpec(t, encoded)["targetRefs"].([]any)
	if targets[0].(map[string]any)["futureTarget"] != "b" || targets[1].(map[string]any)["futureTarget"] != "a" {
		t.Fatalf("target fields attached to the wrong selector: %s", encoded)
	}
}

func requirePolicyField[T any](t *testing.T, value any) T {
	t.Helper()
	field, ok := value.(T)
	if !ok {
		t.Fatalf("unexpected field type %T, want %T", value, field)
	}
	return field
}

func TestStartupMultipliersNeverReturnInPolicyWrites(t *testing.T) {
	ctx := t.Context()
	raw := []byte(`{"name":"app","spec":{"recommendationPolicyName":"steady","resourceStartupBoost":{"enabled":true,
		"recommendationPolicyName":"warm","resourceMultipliers":{"cpu":"2","memory":"3"},
		"updateResources":["cpu"],"minBoostDuration":"3m","minReadyDuration":"30s","futureBoost":false}}}`)
	var base AutoscalingPolicyResource
	if err := json.Unmarshal(raw, &base); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		model AutoscalingPolicyModel
	}{
		{"unmanaged startup", AutoscalingPolicyModel{Priority: types.Int64Value(2)}},
		{"mixed inputs", AutoscalingPolicyModel{StartupBoostEnabled: types.BoolValue(true),
			StartupBoostRecommendationPolicyName: types.StringValue("warm"),
			StartupBoostMultiplierCPU:            types.StringValue("4"), StartupBoostMultiplierMemory: types.StringValue("2")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			updated, err := tc.model.ToResourceFromBase(ctx, &base)
			if err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(updated)
			if err != nil {
				t.Fatal(err)
			}
			boost := requirePolicyField[map[string]any](t, decodePolicySpec(t, data)["resourceStartupBoost"])
			want := map[string]any{"enabled": true, "recommendationPolicyName": "warm", "updateResources": []any{"cpu"},
				"minBoostDuration": "3m", "minReadyDuration": "30s", "futureBoost": false}
			if !reflect.DeepEqual(boost, want) {
				t.Fatalf("unexpected startup payload: %s", data)
			}
		})
	}
	imported := AutoscalingPolicyModelFromResource(ctx, &base)
	if !imported.StartupBoostMultiplierCPU.IsNull() || !imported.StartupBoostMultiplierMemory.IsNull() {
		t.Error("import resurrected retired multipliers")
	}
}

func TestStartupPolicyRejectsLegacyOnlyBeforeWrite(t *testing.T) {
	model := AutoscalingPolicyModel{StartupBoostEnabled: types.BoolValue(true), StartupBoostMultiplierCPU: types.StringValue("2")}
	if _, err := model.ToResource(t.Context()); err == nil {
		t.Error("enabled startup without a policy was accepted")
	}
	base := &AutoscalingPolicyResource{Spec: AutoscalingPolicySpec{ResourceStartupBoost: &WorkloadStartupResourceBoost{Enabled: true, RecommendationPolicyName: "warm"}}}
	if _, err := model.ToResourceFromBase(t.Context(), base); err == nil {
		t.Error("legacy-only config bypassed the migration check at apply")
	}
	model.StartupBoostMultiplierCPU = types.StringNull()
	if _, err := model.ToResourceFromBase(t.Context(), base); err != nil {
		t.Fatalf("unable to inherit a dedicated policy after migration: %v", err)
	}
}

func TestStartupPolicyChecksMergedReferencesAndScope(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []struct {
		name, startup     string
		managed, selected []string
		ok                bool
	}{
		{"valid", "warm-up", nil, nil, true},
		{"overlap", "warm-up", []string{"memory"}, []string{"memory", "cpu"}, true},
		{"blank", "  ", nil, nil, false},
		{"malformed", "Bad.Name", nil, nil, false},
		{"steady", "steady", nil, nil, false},
		{"scheduled", "peak", nil, nil, false},
		{"disabled resources", "warm-up", []string{}, nil, false},
		{"disjoint", "warm-up", []string{"cpu"}, []string{"memory"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := AutoscalingPolicyResource{Spec: AutoscalingPolicySpec{
				RecommendationPolicyName: "steady", UpdateResources: tc.managed,
				ResourceStartupBoost: &WorkloadStartupResourceBoost{Enabled: true, RecommendationPolicyName: "prior", UpdateResources: tc.selected},
				RecommendationSchedule: &RecommendationSchedule{Rules: []RecommendationScheduleRule{{
					Name: "am", Schedule: "TZ=UTC 0 9 * * *", Duration: "1h", RecommendationPolicyName: "peak",
				}}},
			}}
			// Only the reference is set in the plan. The remaining constraints come from GET.
			model := AutoscalingPolicyModel{StartupBoostRecommendationPolicyName: types.StringValue(tc.startup)}
			_, err := model.ToResourceFromBase(ctx, &base)
			if (err == nil) != tc.ok {
				t.Fatalf("wanted valid=%v, got %v", tc.ok, err)
			}
			if base.Spec.ResourceStartupBoost.RecommendationPolicyName != "prior" {
				t.Fatal("modified GET result")
			}
			model.StartupBoostEnabled = types.BoolValue(false)
			if _, err = model.ToResourceFromBase(ctx, &base); err != nil {
				t.Fatalf("disable: %v", err)
			}
		})
	}
}

func TestRecommendationScheduleContract(t *testing.T) {
	ctx := t.Context()
	rule := RecommendationScheduleModel{Name: types.StringValue("peak"), Schedule: types.StringValue("CRON_TZ=UTC 0 9 * * 1-5"), Duration: types.StringValue("30m")}
	for _, tc := range []struct {
		name, expr, duration string
		valid                bool
	}{
		{"valid", "TZ=UTC 0 9 * * 1-5", "30m", true},
		{"zone", "CRON_TZ=Asia/Tokyo 0 */4 * * *", "15m", true},
		{"implicit zone", "0 9 * * 1-5", "30m", false},
		{"local time", "TZ=Local 0 9 * * *", "1m", false},
		{"invalid zone", "TZ=Atlas/Fictional 0 9 * * *", "10s", false},
		{"invalid cron", "TZ=UTC 0 55 * * *", "10s", false},
		{"tabs", "TZ=UTC\t0\t9\t*\t*\t*", "10s", false},
		{"empty duration", "TZ=UTC 0 9 * * *", "", false},
		{"zero duration", "TZ=UTC 0 9 * * *", "0s", false},
		{"negative duration", "TZ=UTC 0 9 * * *", "-2m", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := rule
			item.Schedule = types.StringValue(tc.expr)
			item.Duration = types.StringValue(tc.duration)
			model := AutoscalingPolicyModel{RecommendationSchedules: customfield.NewObjectListMust(ctx, []RecommendationScheduleModel{item})}
			if _, err := model.ToResource(ctx); (err == nil) != tc.valid {
				t.Fatalf("valid=%v, err=%v", tc.valid, err)
			}
		})
	}
	empty := rule
	empty.Name = types.StringValue(" ")
	for _, rules := range [][]RecommendationScheduleModel{{rule, rule}, {empty}} {
		model := AutoscalingPolicyModel{RecommendationSchedules: customfield.NewObjectListMust(ctx, rules)}
		if _, err := model.ToResource(ctx); err == nil {
			t.Error("expected non-empty unique names")
		}
	}
}

func TestRecommendationSchedulePreservesFieldsByNameAndCanClear(t *testing.T) {
	ctx := t.Context()
	raw := []byte(`{"name":"example","spec":{"recommendationPolicyName":"steady","recommendationSchedule":{"future":0,"rules":[
		{"name":"first","schedule":"TZ=UTC 0 9 * * *","duration":"1h","recommendationPolicyName":"peak","useRelativeHistoryData":true,"futureRule":false},
		{"name":"second","schedule":"TZ=UTC 0 9 * * *","duration":"2h","recommendationPolicyName":"late","useRelativeHistoryData":true,"futureRule":true}]}}}`)
	var base AutoscalingPolicyResource
	if err := json.Unmarshal(raw, &base); err != nil {
		t.Fatal(err)
	}
	m := AutoscalingPolicyModelFromResource(ctx, &base)
	rules, diags := m.RecommendationSchedules.AsStructSliceT(ctx)
	if diags.HasError() || len(rules) != 2 {
		t.Fatalf("read: %v %v", diags, rules)
	}
	rules[0].UseRelativeHistoryData = types.BoolNull()
	rules[0].RecommendationPolicyName = types.StringNull()
	rules[1].UseRelativeHistoryData = types.BoolValue(false)
	rules[1].RecommendationPolicyName = types.StringValue("")
	m.RecommendationSchedules = customfield.NewObjectListMust(ctx, []RecommendationScheduleModel{rules[1], rules[0]})
	write := func() map[string]any {
		t.Helper()
		ap, err := m.ToResourceFromBase(ctx, &base)
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(ap)
		if err != nil {
			t.Fatal(err)
		}
		return decodePolicySpec(t, data)
	}
	got := requirePolicyField[map[string]any](t, write()["recommendationSchedule"])
	items := requirePolicyField[[]any](t, got["rules"])
	if len(items) != 2 {
		t.Fatalf("rules=%v", items)
	}
	first := requirePolicyField[map[string]any](t, items[0])
	second := requirePolicyField[map[string]any](t, items[1])
	if got["future"] != float64(0) || first["name"] != "second" || first["futureRule"] != true || first["recommendationPolicyName"] != nil || first["useRelativeHistoryData"] != nil ||
		second["name"] != "first" || second["futureRule"] != false || second["recommendationPolicyName"] != "peak" || second["useRelativeHistoryData"] != true {
		t.Fatalf("reordered rules=%v", got)
	}
	m.RecommendationSchedules = customfield.NullObjectList[RecommendationScheduleModel](ctx)
	if !reflect.DeepEqual(write()["recommendationSchedule"], decodePolicySpec(t, raw)["recommendationSchedule"]) {
		t.Fatal("omission changed policy")
	}
	m.RecommendationSchedules = customfield.NewObjectListMust(ctx, []RecommendationScheduleModel{})
	if _, ok := write()["recommendationSchedule"]; ok {
		t.Fatal("schedule restored after explicit clear")
	}
}

func TestAutoscalingPolicyTargetUIDMatchesReorderedObjects(t *testing.T) {
	ctx := t.Context()
	var base AutoscalingPolicyResource
	if err := json.Unmarshal([]byte(`{"name":"demo","spec":{"targetRefs":[
		{"apiVersion":"apps/v1","kind":"Deployment","name":"app","uid":"old","namespace":"blue","future":"first"},
		{"apiVersion":"apps/v1","kind":"Deployment","name":"app","uid":"new","namespace":"green","future":"second"}]}}`), &base); err != nil {
		t.Fatal(err)
	}
	m := AutoscalingPolicyModelFromResource(ctx, &base)
	refs, diags := m.TargetRefs.AsStructSliceT(ctx)
	if diags.HasError() || len(refs) != 2 || refs[1].UID.ValueString() != "new" {
		t.Fatal("missing UID on read")
	}
	refs[1].Namespace = types.StringNull()
	refs[0].Namespace = types.StringNull()
	m.TargetRefs = customfield.NewObjectListMust(ctx, []TargetRefModel{refs[1], refs[0]})
	updated, err := m.ToResourceFromBase(ctx, &base)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(updated)
	if err != nil {
		t.Fatal(err)
	}
	targets := requirePolicyField[[]any](t, decodePolicySpec(t, encoded)["targetRefs"])
	if len(targets) != 2 {
		t.Fatalf("targets=%v", targets)
	}
	target := requirePolicyField[map[string]any](t, targets[0])
	if target["uid"] != "new" || target["namespace"] != "green" || target["future"] != "second" {
		t.Fatalf("wrong UID or inherited fields: %v", target)
	}
}

func TestWorkloadAutoscalerFilterWireNames(t *testing.T) {
	base := EnableProactiveModel{CPUHPAStates: &[]types.String{types.StringValue("compatible")}, MemoryHPAStates: &[]types.String{types.StringValue("paused"), types.StringValue("unknown")}, StartupBoostEnabled: types.BoolValue(false)}
	for disable, request := range map[bool]WAProactiveUpdateRequest{false: base.ToRequest(), true: DisableProactiveModel(base).ToRequest()} {
		data, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		var payload map[string]any
		if err = json.Unmarshal(data, &payload); err != nil {
			t.Fatal(err)
		}
		want := map[string]any{"cpuHpaStates": []any{"compatible"}, "memoryHpaStates": []any{"paused", "unknown"}, "startupBoostEnabled": false}
		if !reflect.DeepEqual(payload["listFilter"], want) || payload["disableProactiveUpdate"] != disable {
			t.Fatalf("payload=%s", data)
		}
	}
}

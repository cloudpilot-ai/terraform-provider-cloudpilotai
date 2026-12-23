package workloadautoscaler

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	cloudpilotaiclient "github.com/cloudpilot-ai/terraform-provider-cloudpilotai/pkg/cloudpilot-ai/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestReadWASettingsAndCapabilities(t *testing.T) {
	ctx := t.Context()
	schema := Schema(ctx)
	input := tfsdk.State{Schema: schema}
	if d := input.Set(ctx, &WorkloadAutoscalerDataSourceModel{ClusterID: types.StringValue("test")}); d.HasError() {
		t.Fatal(d)
	}
	req := datasource.ReadRequest{Config: tfsdk.Config{Schema: schema, Raw: input.Raw}}
	for _, tc := range []struct {
		name, body         string
		schedule, hpa      types.Bool
		concurrency, grace types.Int64
	}{
		{"current", `{"supportsScheduledVPA":true,"supportsHPA":false,"maxRecommendationConcurrency":7,"recommendationFailureGraceHours":0}`, types.BoolValue(true), types.BoolValue(false), types.Int64Value(7), types.Int64Value(0)},
		{"older API", `{}`, types.BoolNull(), types.BoolNull(), types.Int64Null(), types.Int64Null()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/v1/workloadautoscaler/clusters/test/configuration" {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				if _, err := io.WriteString(w, `{"data":`+tc.body+`}`); err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			ds := WorkloadAutoscalerDataSource{client: cloudpilotaiclient.NewCloudPilotClient(server.URL, "example-key")}
			resp := datasource.ReadResponse{State: tfsdk.State{Schema: schema}}
			ds.Read(ctx, req, &resp)
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			var got WorkloadAutoscalerDataSourceModel
			if d := resp.State.Get(ctx, &got); d.HasError() {
				t.Fatal(d)
			}
			if !got.SupportsScheduledVPA.Equal(tc.schedule) || !got.SupportsHPA.Equal(tc.hpa) ||
				!got.MaxRecommendationConcurrency.Equal(tc.concurrency) || !got.RecommendationFailureGraceHours.Equal(tc.grace) {
				t.Fatalf("unexpected WA state: %+v", got)
			}
		})
	}
}

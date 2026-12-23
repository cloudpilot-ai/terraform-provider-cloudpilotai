package workloadautoscaler

import "github.com/hashicorp/terraform-plugin-framework/types"

type WorkloadAutoscalerDataSourceModel struct {
	ClusterID types.String `tfsdk:"cluster_id"`

	SupportsScheduledVPA            types.Bool  `tfsdk:"supports_scheduled_vpa"`
	SupportsHPA                     types.Bool  `tfsdk:"supports_hpa"`
	MaxRecommendationConcurrency    types.Int64 `tfsdk:"max_recommendation_concurrency"`
	RecommendationFailureGraceHours types.Int64 `tfsdk:"recommendation_failure_grace_hours"`
	Enabled                         types.Bool  `tfsdk:"enabled"`
	Installed                       types.Bool  `tfsdk:"installed"`
}

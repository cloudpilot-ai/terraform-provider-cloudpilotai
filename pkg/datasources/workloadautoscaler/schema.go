package workloadautoscaler

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
)

func Schema(_ context.Context) schema.Schema {
	return schema.Schema{
		Description: "Retrieves the Workload Autoscaler configuration for a given cluster.",
		Attributes: map[string]schema.Attribute{
			"cluster_id": schema.StringAttribute{
				Description: "The CloudPilot AI cluster ID.",
				Required:    true,
			},
			"supports_scheduled_vpa": schema.BoolAttribute{
				Description: "Whether the installed controller and CRDs support scheduled recommendations. Null when the server does not report this capability.",
				Computed:    true,
			},
			"supports_hpa": schema.BoolAttribute{
				Description: "Whether the installed controller and CRDs support HPA optimization. Null when the server does not report this capability.",
				Computed:    true,
			},
			"max_recommendation_concurrency": schema.Int64Attribute{
				Description: "Maximum concurrent recommendations reported by the server.",
				Computed:    true,
			},
			"recommendation_failure_grace_hours": schema.Int64Attribute{
				Description: "Configured retention after a required query fails, in hours. Null means unset. Zero disables retention.",
				Computed:    true,
			},
			"enabled": schema.BoolAttribute{
				Description: "Whether the Workload Autoscaler is enabled on this cluster.",
				Computed:    true,
			},
			"installed": schema.BoolAttribute{
				Description: "Whether the Workload Autoscaler is installed on this cluster.",
				Computed:    true,
			},
		},
	}
}

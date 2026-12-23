---
page_title: "cloudpilotai_workload_autoscaler Resource - cloudpilotai"
subcategory: "Workload Autoscaler"
description: |-
  Manages the CloudPilot AI Workload Autoscaler with recommendation and autoscaling policies.
---

# cloudpilotai_workload_autoscaler (Resource)

Manages the CloudPilot AI Workload Autoscaler on a Kubernetes cluster. This resource installs the autoscaler components, configures recommendation policies, and sets up autoscaling policies for workload right-sizing.

## Example Usage

```terraform
resource "cloudpilotai_workload_autoscaler" "example" {
  cluster_id = cloudpilotai_eks_cluster.my_cluster.cluster_id

  aws_profile     = cloudpilotai_eks_cluster.my_cluster.aws_profile
  aws_assume_role = cloudpilotai_eks_cluster.my_cluster.aws_assume_role

  recommendation_policies = [
    {
      name                  = "balanced"
      strategy_type         = "percentile"
      percentile_cpu        = 95
      percentile_memory     = 99
      history_window_cpu    = "24h"
      history_window_memory = "48h"
      evaluation_period     = "1m"
      buffer_cpu            = "10%"
      buffer_memory         = "20%"
    }
  ]

  autoscaling_policies = [
    {
      name                       = "default-ap"
      enable                     = true
      recommendation_policy_name = "balanced"

      target_refs = [
        {
          api_version = "apps/v1"
          kind        = "Deployment"
        }
      ]

      update_schedules = [
        {
          name = "default"
          mode = "inplace"
        }
      ]
    }
  ]

  enable_proactive = [
    {
      namespaces = ["my-namespace"]
    }
  ]

  disable_proactive = [
    {
      namespaces = ["kube-system"]
    }
  ]
}
```

### Advanced Workload Autoscaler Config

```terraform
enable_new_workloads_proactive_update          = false
max_recommendation_concurrency                = 5
recommendation_failure_grace_hours            = 12
limiter_quota_per_window                      = 5
limiter_burst                                 = 10
limiter_window_seconds                        = 30
enable_preempted_pod_gc                       = true
preempted_pod_gc_ttl                          = "30m"
enable_initial_optimization_data_window_check = true

recommendation_policies = [
  {
    name                             = "java"
    history_window_cpu               = "24h"
    history_window_memory            = "48h"
    evaluation_period                = "1m"
    jvm_heap_buffer                  = "300Mi"
    jvm_min_heap_xms_ratio_of_memory = "0.25"
    jvm_recent_non_heap_window       = "2h"
    jvm_heap_used_percentile         = 20
    request_max_memory               = "2Gi"
  },
  {
    name                  = "startup"
    history_window_cpu    = "24h"
    history_window_memory = "48h"
    evaluation_period     = "1m"
    buffer_cpu            = "50%"
  }
]

autoscaling_policies = [
  {
    name                                     = "default-ap"
    recommendation_policy_name               = "java"
    disable_runtime_optimization             = false
    startup_boost_enabled                    = true
    startup_boost_recommendation_policy_name = "startup"
    startup_boost_update_resources           = ["cpu"]
    startup_boost_min_boost_duration         = "5m"
    startup_boost_min_ready_duration         = "30s"
    recommendation_schedules = [
      {
        name                      = "weekday"
        schedule                  = "TZ=UTC 0 9 * * 1-5"
        duration                  = "8h"
        use_relative_history_data = true
      }
    ]
    in_place_fallback_reason_policies = {
      JVMHeapDrift = "hold"
    }
    target_refs = [
      {
        api_version = "apps/v1"
        kind        = "Deployment"
        label_selector = {
          match_labels = { app = "api" }
          match_expressions = [
            { key = "tier", operator = "In", values = ["backend"] }
          ]
        }
      }
    ]
  }
]
```

An explicitly configured `kubeconfig` must contain working auth for the target cluster. When `kubeconfig` is omitted, the provider generates an execution-local path without storing it in Terraform state. GKE access uses `gcp_project_id` and `gcp_cluster_location` when set, then falls back to cluster metadata and local gcloud credentials. EKS access uses `aws_profile`, `aws_assume_role`, or the ambient AWS credential chain.

## Upgrading Workload Autoscaler policies

1. Migrate enabled Startup Boost policies to a dedicated RecommendationPolicy. Set `startup_boost_recommendation_policy_name` to a name distinct from the default and every scheduled policy. The selected startup resources must overlap the managed resources.
2. Remove `startup_boost_multiplier_cpu` and `startup_boost_multiplier_memory` from configuration. Both are deprecated. Existing values remain readable in Terraform state until removed. The provider ignores them and never sends them to the API. A plan with only the old multipliers cannot enable Startup Boost.
3. Update the Workload Autoscaler CRDs and controller before using schedules. Check `supports_scheduled_vpa` on the data source. The API checks policy existence and cluster support. An older server that could drop a UID or HPA filter must be upgraded before using those fields.

Before enabling UID-bound targets or writing recommendation schedules, verify that the cluster reports `supports_scheduled_vpa = true`. Older Agents may drop UID restrictions. The provider uses scheduled VPA support as a conservative check because the API has no separate UID capability. Install or upgrade the components first, then enable the policies in a subsequent apply. A cluster reporting false can still clear schedules or disable an enabled policy without changing its schedule.

Set the namespace or label selector when changing the UID of one of several same-named targets. The provider rejects ambiguous changes to avoid copying a different target's settings.

Back up policies before changing versions. Older providers can drop UID restrictions or write obsolete multipliers again. Remove unsupported settings and prepare compatible policies before rolling back.

A refresh does not rewrite remote policies. When enabling a boost with deprecated inputs still present, specify the dedicated policy name explicitly. After removing deprecated inputs, you can omit the name to preserve an existing reference on update. To clear it, disable Startup Boost and set the name to an empty string.

`recommendation_schedules` selects the steady policy independently of `update_schedules`. Later matching rules win. An omitted list preserves the server configuration. An empty list removes all rules. Leave the recommendation settings null to preserve the server values. Setting `recommendation_failure_grace_hours` to zero disables retention.

An absolute `request_max_cpu` or `request_max_memory` caps the Pod total for that resource. A controller supporting shared RequestMax can redistribute unused shares to eligible containers without increasing a request that already meets demand. Percentage limits retain their per-container behavior. The controller owns the allocation and activity evidence.

<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `cluster_id` (String) The CloudPilot AI cluster ID to deploy Workload Autoscaler on.

### Optional

- `autoscaling_policies` (Attributes List) AutoscalingPolicy resources managed by Terraform. Omit to leave policies unmanaged; use an empty list to delete policies previously managed by this resource. (see [below for nested schema](#nestedatt--autoscaling_policies))
- `aws_assume_role` (Attributes) Optional IAM role to assume when an execution-local EKS kubeconfig must be generated. (see [below for nested schema](#nestedatt--aws_assume_role))
- `aws_profile` (String) Optional AWS CLI named profile used when an execution-local EKS kubeconfig must be generated.
- `disable_proactive` (Attributes List) Workload filters for disabling proactive optimization. Each filter is applied as an operation during create and update; it is not a persistent managed policy list. (see [below for nested schema](#nestedatt--disable_proactive))
- `enable_initial_optimization_data_window_check` (Boolean) Require the initial optimization data window before enabling mutation and update paths for new workloads.
- `enable_new_workloads_proactive_update` (Boolean) Enable proactive update automatically for new workloads once recommendations are ready.
- `enable_node_agent` (Boolean) Whether to install the Node Agent DaemonSet for per-node metrics collection. When omitted during creation, the install script defaults to true. Changing a managed value reinstalls the Workload Autoscaler components.
- `enable_preempted_pod_gc` (Boolean) Enable garbage collection for preempted pods.
- `enable_proactive` (Attributes List) Workload filters for enabling proactive optimization. Each filter is applied as an operation during create and update; it is not a persistent managed policy list. (see [below for nested schema](#nestedatt--enable_proactive))
- `gcp_cluster_location` (String) Optional GKE region or zone used when an execution-local kubeconfig must be generated.
- `gcp_project_id` (String) Optional GCP project ID used when an execution-local GKE kubeconfig must be generated.
- `kubeconfig` (String) Optional path to a kubeconfig file for the target Kubernetes cluster. If not set, the provider generates an execution-local kubeconfig for supported EKS and GKE clusters without storing its path in Terraform state.
- `limiter_burst` (Number) Maximum burst size for the Workload Autoscaler limiter. Must be greater than zero. When omitted, Terraform does not manage the server value.
- `limiter_quota_per_window` (Number) Maximum Workload Autoscaler operations permitted per limiter window. Must be greater than zero. When omitted, Terraform does not manage the server value.
- `limiter_window_seconds` (Number) Workload Autoscaler limiter window in seconds. Must be greater than zero. When omitted, Terraform does not manage the server value.
- `max_recommendation_concurrency` (Number) Maximum concurrent recommendations (1 to 25). The server default is 5. Omit to leave unmanaged.
- `preempted_pod_gc_ttl` (String) Go-style duration before a preempted pod is garbage-collected, for example `30m` or `1h30m`. When omitted, Terraform does not manage the server value.
- `recommendation_failure_grace_hours` (Number) Hours to retain a valid recommendation after a required query fails (0 to 72). Zero disables retention. The server default is 12. Omit to leave unmanaged.
- `recommendation_policies` (Attributes List) RecommendationPolicy resources managed by Terraform. Omit to leave policies unmanaged; use an empty list to delete policies previously managed by this resource when no managed AutoscalingPolicy still references them. (see [below for nested schema](#nestedatt--recommendation_policies))
- `storage_class` (String) StorageClass name for the VictoriaMetrics persistent volume. An empty string uses the cluster default. Changing a managed value reinstalls the Workload Autoscaler components.

<a id="nestedatt--autoscaling_policies"></a>
### Nested Schema for `autoscaling_policies`

Required:

- `name` (String) AutoscalingPolicy name.
- `recommendation_policy_name` (String) Name of the RecommendationPolicy to use.

Optional:

- `disable_runtime_optimization` (Boolean) Disable runtime-based optimization for workloads matched by this AutoscalingPolicy.
- `drift_threshold_cpu` (String) CPU drift threshold as a quantity or percent (e.g. '10%'). Omit to preserve; an empty string clears the override.
- `drift_threshold_memory` (String) Memory drift threshold as a quantity or percent (e.g. '10%'). Omit to preserve; an empty string clears the override.
- `enable` (Boolean) Whether this AutoscalingPolicy is enabled.
- `in_place_fallback_default_policy` (String) Default action when in-place update cannot continue. Allowed values: `recreate`, `hold`. When omitted, CloudPilot defaults DaemonSet targets to `hold` and other supported targets to `recreate`.
- `in_place_fallback_reason_policies` (Map of String) Fallback overrides keyed by failure reason. Allowed keys: `PodResizePending`, `QoSChangeForbidden`, `MemoryLimitsAddForbidden`, `ResourceLimitsRemoveForbidden`, `ResourceRequestsRemoveForbidden`, `ResourceMemoryLimitCannotBeDecreased`, `JVMHeapDrift`. Allowed values: `recreate`, `hold`.
- `limit_policies` (Attributes List) Per-resource limit policies. Null action fields preserve the current mode unless another action is explicitly selected. Selecting a new action replaces the previous mode. (see [below for nested schema](#nestedatt--autoscaling_policies--limit_policies))
- `on_policy_removal` (String) How EVPA restores Pods toward baseline resources when the generated policy configuration is removed. Allowed values: `off`, `recreate`, `inplace`. New policies default to `off`.
- `priority` (Number) Signed 32-bit priority used when multiple policies match the same workload. Higher values take precedence; ties use the oldest policy. New policies default to 0.
- `recommendation_schedules` (Attributes List) Ordered time windows for choosing a RecommendationPolicy. Later matches win. Omit to preserve existing rules or set [] to remove them. Requires scheduled VPA support. (see [below for nested schema](#nestedatt--autoscaling_policies--recommendation_schedules))
- `startup_boost_enabled` (Boolean) Enable startup resource boost for newly created pods.
- `startup_boost_min_boost_duration` (String) Minimum duration for the startup boost (e.g. '5m'). Omit to preserve; an empty string resets the duration to zero.
- `startup_boost_min_ready_duration` (String) Minimum ready duration before removing the boost (e.g. '3m'). Omit to preserve; an empty string resets the duration to zero.
- `startup_boost_multiplier_cpu` (String, Deprecated) Deprecated. Retained for existing configurations and state. Ignored on writes.
- `startup_boost_multiplier_memory` (String, Deprecated) Deprecated. Retained for existing configurations and state. Ignored on writes.
- `startup_boost_recommendation_policy_name` (String) Dedicated RecommendationPolicy for startup resources. Required when enabled and must differ from the default and scheduled policies. Omit to preserve an existing reference. An empty string clears the reference when disabled.
- `startup_boost_update_resources` (List of String) Resources eligible for startup boost: cpu and/or memory. Must contain at least one resource and overlap update_resources when boost is enabled. Omit to preserve the server value; new policies default to both resources.
- `target_refs` (Attributes List) Target workload references. (see [below for nested schema](#nestedatt--autoscaling_policies--target_refs))
- `update_resources` (List of String) Resources to optimize. Allowed values: `cpu`, `memory`. Omit to preserve the server value; new policies default to both resources. An empty list disables resource management.
- `update_schedules` (Attributes List) Update schedule items controlling when and how updates are applied. (see [below for nested schema](#nestedatt--autoscaling_policies--update_schedules))

<a id="nestedatt--autoscaling_policies--limit_policies"></a>
### Nested Schema for `autoscaling_policies.limit_policies`

Required:

- `resource` (String) Resource governed by this limit policy. Allowed values: `cpu`, `memory`.

Optional:

- `auto_headroom` (String) Numeric string headroom factor in the range 1.0 to 5.0. Existing limits are only increased, never decreased. An empty string disables this action. At most one limit-policy action may be selected.
- `keep_limit` (Boolean) Set to true to keep the baseline resource limit unchanged, or false to disable this action. At most one limit-policy action may be selected.
- `multiplier` (String) Numeric string multiplier applied to the recommended request to compute the limit. Allowed range: 1.0 to 5.0. An empty string disables this action. At most one limit-policy action may be selected.
- `remove_limit` (Boolean) Set to true to remove the resource limit, or false to disable this action. At most one of `remove_limit = true`, `keep_limit = true`, a non-empty `multiplier`, or a non-empty `auto_headroom` may be selected.


<a id="nestedatt--autoscaling_policies--recommendation_schedules"></a>
### Nested Schema for `autoscaling_policies.recommendation_schedules`

Required:

- `duration` (String) Positive duration of the window, for example `8h`.
- `name` (String) Unique rule name.
- `schedule` (String) Five cron fields with an explicit IANA time zone, for example `TZ=UTC 0 9 * * 1-5`.

Optional:

- `recommendation_policy_name` (String) RecommendationPolicy used during the window. Omit to preserve the existing rule or use the default policy for a new rule. An empty string resets to the default.
- `use_relative_history_data` (Boolean) Use history from periods where this rule won. Omit to preserve the current setting. Defaults to false for new rules.


<a id="nestedatt--autoscaling_policies--target_refs"></a>
### Nested Schema for `autoscaling_policies.target_refs`

Required:

- `api_version` (String) API version (e.g. 'apps/v1').
- `kind` (String) Supported workload kind. Allowed values: `Deployment`, `StatefulSet`, `DaemonSet`.

Optional:

- `label_selector` (Attributes) Kubernetes label selector for matching workloads. Omit to preserve the server value; an empty object clears the selector. Within a nonempty object, omitted children are preserved. (see [below for nested schema](#nestedatt--autoscaling_policies--target_refs--label_selector))
- `name` (String) Workload name. Leave empty to match all workloads of this kind.
- `namespace` (String) Namespace. Leave empty to match all namespaces.
- `uid` (String) Bind the policy to one workload UID. Enabling a bound policy requires a cluster reporting supports_scheduled_vpa. Omit to preserve a binding. An empty string removes it.

<a id="nestedatt--autoscaling_policies--target_refs--label_selector"></a>
### Nested Schema for `autoscaling_policies.target_refs.label_selector`

Optional:

- `match_expressions` (Attributes List) Label selector match expressions. (see [below for nested schema](#nestedatt--autoscaling_policies--target_refs--label_selector--match_expressions))
- `match_labels` (Map of String) Label key/value pairs that selected workloads must match.

<a id="nestedatt--autoscaling_policies--target_refs--label_selector--match_expressions"></a>
### Nested Schema for `autoscaling_policies.target_refs.label_selector.match_expressions`

Required:

- `key` (String) Label key.
- `operator` (String) Label selector operator. Allowed values: `In`, `NotIn`, `Exists`, `DoesNotExist`.

Optional:

- `values` (List of String) Selector values used by the operator.




<a id="nestedatt--autoscaling_policies--update_schedules"></a>
### Nested Schema for `autoscaling_policies.update_schedules`

Required:

- `mode` (String) Update mode active during this item. Allowed values: `oncreate`, `recreate`, `inplace`, `off`.
- `name` (String) Schedule name.

Optional:

- `duration` (String) Go-style duration for the update window, for example `1h`. If either `schedule` or `duration` is empty or omitted, the item is always active.
- `schedule` (String) Standard cron expression for the start of the update window. If either `schedule` or `duration` is empty or omitted, the item is always active.



<a id="nestedatt--aws_assume_role"></a>
### Nested Schema for `aws_assume_role`

Required:

- `role_arn` (String) IAM role ARN to assume for AWS CLI and EKS kubeconfig operations.

Optional:

- `session_name` (String) Optional STS session name. Defaults to cloudpilotai-terraform when omitted.


<a id="nestedatt--disable_proactive"></a>
### Nested Schema for `disable_proactive`

Optional:

- `autoscaling_policy_names` (List of String) Filter by autoscaling policy names.
- `cpu_hpa_states` (List of String) Filter workloads by CPU HPA state. Use paused, compatible, none or unknown.
- `disable_proactive_update` (Boolean) Filter by whether proactive update is disabled on the workload.
- `memory_hpa_states` (List of String) Filter workloads by memory HPA state. Use paused, compatible, none or unknown.
- `namespaces` (List of String) Namespaces to filter workloads. Leave empty to match all namespaces.
- `optimization_states` (List of String) Filter by optimization states.
- `optimized` (Boolean) Filter by whether the workload is optimized.
- `recommendation_policy_names` (List of String) Filter by recommendation policy names.
- `runtime_languages` (List of String) Filter by container runtime languages.
- `startup_boost_enabled` (Boolean) Filter workloads by whether startup boost is enabled.
- `workload_kinds` (List of String) Workload kinds to filter. Allowed values: `Deployment`, `StatefulSet`, `DaemonSet`. Leave empty or omit to match all supported kinds.
- `workload_name` (String) Filter by workload name (substring match).
- `workload_state` (String) Filter by workload state.


<a id="nestedatt--enable_proactive"></a>
### Nested Schema for `enable_proactive`

Optional:

- `autoscaling_policy_names` (List of String) Filter by autoscaling policy names.
- `cpu_hpa_states` (List of String) Filter workloads by CPU HPA state. Use paused, compatible, none or unknown.
- `disable_proactive_update` (Boolean) Filter by whether proactive update is disabled on the workload.
- `memory_hpa_states` (List of String) Filter workloads by memory HPA state. Use paused, compatible, none or unknown.
- `namespaces` (List of String) Namespaces to filter workloads. Leave empty to match all namespaces.
- `optimization_states` (List of String) Filter by optimization states.
- `optimized` (Boolean) Filter by whether the workload is optimized.
- `recommendation_policy_names` (List of String) Filter by recommendation policy names.
- `runtime_languages` (List of String) Filter by container runtime languages.
- `startup_boost_enabled` (Boolean) Filter workloads by whether startup boost is enabled.
- `workload_kinds` (List of String) Workload kinds to filter. Allowed values: `Deployment`, `StatefulSet`, `DaemonSet`. Leave empty or omit to match all supported kinds.
- `workload_name` (String) Filter by workload name (substring match).
- `workload_state` (String) Filter by workload state.


<a id="nestedatt--recommendation_policies"></a>
### Nested Schema for `recommendation_policies`

Required:

- `evaluation_period` (String) Go-style duration between recommendation evaluations, for example `1h`.
- `history_window_cpu` (String) Go-style duration of CPU history used for recommendations, for example `168h`.
- `history_window_memory` (String) Go-style duration of memory history used for recommendations, for example `168h`.
- `name` (String) RecommendationPolicy name.

Optional:

- `buffer_cpu` (String) CPU buffer as a quantity or percent (e.g. '10%' or '100m'). Omit to preserve; an empty string clears the override.
- `buffer_memory` (String) Memory buffer as a quantity or percent (e.g. '10%' or '128Mi'). Omit to preserve; an empty string clears the override.
- `jvm_heap_buffer` (String) JVM heap buffer for HeapXmx, for example '25%' or '300Mi'. Omit to preserve; an empty string restores the controller default.
- `jvm_heap_used_percentile` (Number) JVM heap-used percentile. Allowed range: 20 to 100. When omitted, the controller defaults to 20.
- `jvm_max_heap_xms` (String) Maximum JVM initial heap (Xms). Supports a Kubernetes quantity or percentage of the original initial heap; an empty string clears the bound.
- `jvm_max_heap_xmx` (String) Maximum JVM maximum heap (Xmx). Supports a Kubernetes quantity or percentage of the original maximum heap; an empty string clears the bound.
- `jvm_min_heap_xms` (String) Minimum JVM initial heap (Xms), as a Kubernetes quantity or percentage of the original initial heap. Omit to preserve; an empty string clears the bound.
- `jvm_min_heap_xms_ratio_of_memory` (String) Minimum HeapXms ratio relative to the JVM memory recommendation. Use a numeric string in the range `[0, 1)`, for example `0.25`; `0` disables the ratio floor. Omit to preserve; an empty string clears the override.
- `jvm_min_heap_xmx` (String) Minimum JVM maximum heap (Xmx). Supports a Kubernetes quantity or percentage of the original maximum heap; an empty string clears the bound.
- `jvm_recent_non_heap_window` (String) Recent non-heap protection window, for example '2h'. Omit to preserve; an empty string restores the controller default.
- `percentile_cpu` (Number) Target CPU usage percentile. Allowed range: 50 to 100. Configure together with `percentile_memory`; new policies default both values to 95 when both are omitted.
- `percentile_memory` (Number) Target memory usage percentile. Allowed range: 50 to 100. Configure together with `percentile_cpu`; new policies default both values to 95 when both are omitted.
- `request_max_cpu` (String) Maximum CPU request recommendation (e.g. '8'). Omit to preserve; an empty string clears the bound.
- `request_max_memory` (String) Maximum Memory request recommendation (e.g. '16Gi'). Omit to preserve; an empty string clears the bound.
- `request_min_cpu` (String) Minimum CPU request recommendation (e.g. '10m'). Omit to preserve; an empty string clears the bound.
- `request_min_memory` (String) Minimum Memory request recommendation (e.g. '32Mi'). Omit to preserve; an empty string clears the bound.
- `strategy_type` (String) Recommendation strategy. Allowed value: `percentile`. When omitted for a new policy, CloudPilot uses `percentile`.

## Upgrading from Generated Kubeconfig State

Older provider versions could store an automatically generated kubeconfig path in this resource. If `kubeconfig` is not configured, the first plan with the fixed provider will change that legacy value to `null`. Apply the in-place update; no state edit, re-import, or replacement is required. EKS users who omit `kubeconfig` should configure `aws_profile` and/or `aws_assume_role` when ambient AWS credentials are not sufficient.

When upgrading legacy Workload Autoscaler state that requires non-ambient AWS credentials or non-default GCP project/location settings, run one normal apply with this resource still enabled before destroying it or setting its module count to zero. Terraform does not send resource configuration to providers for a legacy delete, so the upgrade apply is what records the new access fields and removes the stale path.

## Import

Import only requires a valid CloudPilot AI API key — no AWS credentials or kubeconfig needed. All configuration (including recommendation and autoscaling policies) is fetched from the CloudPilot AI API.

```shell
terraform import cloudpilotai_workload_autoscaler.example <cluster-id>
```

After importing, the resource state will contain all recommendation and autoscaling policies fetched from the server. You can then manage them via `terraform apply`.

~> **Note:** Create, update, and delete operations require live cluster access. Configure `kubeconfig`, or provide the local GCP/AWS credentials needed for execution-local kubeconfig generation. EKS assume-role users should also configure `aws_profile` and/or `aws_assume_role` on this resource.

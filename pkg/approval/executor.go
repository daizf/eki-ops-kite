package approval

import (
	"context"
	"fmt"
	"time"

	"github.com/zxh326/kite/pkg/cluster"
	"github.com/zxh326/kite/pkg/common"
	"github.com/zxh326/kite/pkg/model"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"
	"k8s.io/klog/v2"
)

type Executor struct{}

func NewExecutor() *Executor {
	return &Executor{}
}

func (e *Executor) ExecuteOne(ctx context.Context, req *model.ApprovalRequest) error {
	cs, err := getClusterClientSet(req.ClusterID)
	if err != nil {
		return fmt.Errorf("failed to get cluster client: %v", err)
	}

	if ok, reason := e.CanExecute(ctx, cs, req); !ok {
		now := time.Now()
		model.DB.Model(req).Updates(map[string]interface{}{
			"status":      string(model.ApprovalSkipped),
			"skip_reason": reason,
			"executed_at": now,
			"updated_at":  now,
		})
		WriteExecAuditEntry(req, cs.ClusterID, cs.Name, false, "Skipped: "+reason, req.Body, "")
		klog.Infof("Approval #%d skipped: %s", req.ID, reason)
		return nil
	}

	now := time.Now()
	model.DB.Model(req).Updates(map[string]interface{}{
		"status":     string(model.ApprovalExecuting),
		"updated_at": now,
	})

	prevYAML, currYAML, err := e.executeK8sOp(ctx, cs, req)

	execNow := time.Now()
	updates := map[string]interface{}{
		"executed_at": execNow,
		"updated_at":  execNow,
	}

	if err != nil {
		updates["exec_error"] = err.Error()
		if isRetryable(err) && req.RetryCount < req.MaxRetries {
			req.RetryCount++
			nextRetry := execNow.Add(time.Duration(req.RetryCount*2) * time.Minute)
			updates["status"] = string(model.ApprovalApproved)
			updates["retry_count"] = req.RetryCount
			updates["next_retry_at"] = nextRetry
			klog.Infof("Approval #%d execution failed (retry %d/%d), will retry at %v: %v",
				req.ID, req.RetryCount, req.MaxRetries, nextRetry, err)
		} else {
			updates["status"] = string(model.ApprovalFailed)
			if !isRetryable(err) {
				updates["retry_count"] = req.RetryCount
				klog.Errorf("Approval #%d execution failed (non-retryable): %v", req.ID, err)
			} else {
				req.RetryCount++
				updates["retry_count"] = req.RetryCount
				klog.Errorf("Approval #%d execution failed (max retries exceeded): %v", req.ID, err)
			}
		}
		WriteExecAuditEntry(req, cs.ClusterID, cs.Name, false, err.Error(), currYAML, prevYAML)
	} else {
		updates["status"] = string(model.ApprovalExecuted)
		updates["exec_result"] = "success"
		updates["exec_error"] = ""
		updates["retry_count"] = 0
		updates["next_retry_at"] = nil
		klog.Infof("Approval #%d executed successfully", req.ID)
		WriteExecAuditEntry(req, cs.ClusterID, cs.Name, true, "", currYAML, prevYAML)
	}

	model.DB.Model(req).Updates(updates)
	return err
}

// isRetryable returns false for permanent errors that will never succeed
// on retry (e.g. invalid spec, already exists, forbidden). Transient errors
// (timeouts, rate limits, server errors, network errors) are retryable.
func isRetryable(err error) bool {
	if err == nil {
		return false
	}
	if apierrors.IsInvalid(err) ||
		apierrors.IsAlreadyExists(err) ||
		apierrors.IsNotFound(err) ||
		apierrors.IsForbidden(err) ||
		apierrors.IsBadRequest(err) ||
		apierrors.IsMethodNotSupported(err) {
		return false
	}
	return true
}

func (e *Executor) CanExecute(ctx context.Context, cs *cluster.ClientSet, req *model.ApprovalRequest) (bool, string) {
	curVersion, curExists := snapshotResource(ctx, cs, req.Namespace, resolveResourceKind(req), req.Name)

	switch req.Verb {
	case "create":
		if curExists {
			return false, fmt.Sprintf("resource already exists (revision %s)", curVersion)
		}
	case "update", "patch":
		if !curExists {
			return false, "resource no longer exists"
		}
		if curVersion != req.ResourceVersion {
			return false, fmt.Sprintf("version drift: approved=%s, current=%s", req.ResourceVersion, curVersion)
		}
	case "delete":
		if !curExists {
			return false, "resource already deleted"
		}
		if curVersion != req.ResourceVersion {
			return false, fmt.Sprintf("version drift for delete: approved=%s, current=%s", req.ResourceVersion, curVersion)
		}
	}
	return true, ""
}

// objectToYAML serializes an unstructured object to YAML, stripping
// managedFields for cleaner diffs. Returns "" on error or nil input.
func objectToYAML(obj *unstructured.Unstructured) string {
	if obj == nil {
		return ""
	}
	obj.SetManagedFields(nil)
	stripNullFromMetadata(obj.Object)
	yamlBytes, err := yaml.Marshal(obj)
	if err != nil {
		return ""
	}
	return string(yamlBytes)
}

func (e *Executor) executeK8sOp(ctx context.Context, cs *cluster.ClientSet, req *model.ApprovalRequest) (string, string, error) {
	kind := resolveResourceKind(req)
	if kind == "" {
		return "", "", fmt.Errorf("cannot determine resource kind for %s", req.Resource)
	}
	gvk, err := guessGVK(cs, kind)
	if err != nil {
		return "", "", fmt.Errorf("failed to determine GVK for kind %s: %v", kind, err)
	}

	isClusterScoped := false
	if meta := common.LookupResource(req.Resource); meta != nil {
		isClusterScoped = meta.ClusterScoped
	}

	namespace := req.Namespace
	if !isClusterScoped && (namespace == "" || namespace == "_all") {
		namespace = "default"
	}

	var prevYAML string

	// For non-create verbs, fetch the live object first to:
	//   1. Capture previousYAML for audit diff
	//   2. Get resourceVersion for update (optimistic concurrency)
	if req.Verb != "create" {
		live := &unstructured.Unstructured{}
		live.SetGroupVersionKind(gvk)
		key := client.ObjectKey{Name: req.Name}
		if !isClusterScoped {
			key.Namespace = namespace
		}
		if err := cs.K8sClient.Get(ctx, key, live); err != nil {
			if apierrors.IsNotFound(err) {
				return "", "", fmt.Errorf("resource %s/%s no longer exists", namespace, req.Name)
			}
			return "", "", fmt.Errorf("failed to get live resource: %v", err)
		}
		prevYAML = objectToYAML(live)

		switch req.Verb {
		case "delete":
			return prevYAML, "", cs.K8sClient.Delete(ctx, live)
		case "patch":
			if err := cs.K8sClient.Patch(ctx, live, client.RawPatch(types.MergePatchType, []byte(req.Body))); err != nil {
				return prevYAML, "", err
			}
			// Re-fetch the patched object to capture the complete after-state
			// for audit diff. req.Body is a partial patch (e.g. {"spec":{"replicas":2}})
			// and would produce a meaningless diff on its own.
			after := &unstructured.Unstructured{}
			after.SetGroupVersionKind(gvk)
			if err := cs.K8sClient.Get(ctx, key, after); err != nil {
				return prevYAML, req.Body, nil
			}
			return prevYAML, objectToYAML(after), nil
		case "update":
			obj := &unstructured.Unstructured{}
			if err := obj.UnmarshalJSON([]byte(req.Body)); err != nil {
				return prevYAML, "", fmt.Errorf("failed to parse body: %v", err)
			}
			obj.SetResourceVersion(live.GetResourceVersion())
			return prevYAML, req.Body, cs.K8sClient.Update(ctx, obj)
		default:
			return prevYAML, "", fmt.Errorf("unsupported verb: %s", req.Verb)
		}
	}

	// create
	obj := &unstructured.Unstructured{}
	if err := obj.UnmarshalJSON([]byte(req.Body)); err != nil {
		return "", "", fmt.Errorf("failed to parse body: %v", err)
	}
	return "", req.Body, cs.K8sClient.Create(ctx, obj)
}

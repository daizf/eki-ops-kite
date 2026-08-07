package approval

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/zxh326/kite/pkg/cluster"
	"github.com/zxh326/kite/pkg/common"
	"github.com/zxh326/kite/pkg/model"
	"github.com/zxh326/kite/pkg/rbac"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"
	"sigs.k8s.io/yaml"
)

var clusterMgr *cluster.ClusterManager

func Initialize(cm *cluster.ClusterManager) {
	clusterMgr = cm
}

func getClusterClientSet(clusterName string) (*cluster.ClientSet, error) {
	if clusterMgr == nil {
		return nil, fmt.Errorf("cluster manager not initialized")
	}
	return clusterMgr.GetClientSet(clusterName)
}

type CreateApprovalInput struct {
	ClusterID    string `json:"clusterId" binding:"required"`
	Namespace    string `json:"namespace"`
	Resource     string `json:"resource" binding:"required"`
	ResourceKind string `json:"resourceKind"`
	Name         string `json:"name" binding:"required"`
	Verb         string `json:"verb" binding:"required"`
	Method       string `json:"method" binding:"required"`
	URL          string `json:"url" binding:"required"`
	Body         string `json:"body"`
	Reason       string `json:"reason" binding:"required"`
	AssigneeID   uint   `json:"assigneeId" binding:"required"`
}

func Create(c *gin.Context, user model.User, input CreateApprovalInput) (*model.ApprovalRequest, error) {
	if input.AssigneeID == user.ID {
		return nil, fmt.Errorf("cannot assign approval to yourself")
	}

	var assignee model.User
	if err := model.DB.First(&assignee, input.AssigneeID).Error; err != nil {
		return nil, fmt.Errorf("assignee not found")
	}
	if !assignee.Enabled {
		return nil, fmt.Errorf("assignee is disabled")
	}
	if !userIsApprover(assignee) {
		return nil, fmt.Errorf("selected user does not have approver role")
	}

	cs, err := getClusterClientSet(input.ClusterID)
	if err != nil {
		return nil, fmt.Errorf("failed to get cluster client: %v", err)
	}

	kind := input.ResourceKind
	if kind == "" {
		if meta := common.LookupResource(input.Resource); meta != nil {
			kind = meta.Kind
		}
	}

	resourceVersion, resourceExists := snapshotResource(c.Request.Context(), cs, input.Namespace, kind, input.Name)

	summary := buildSummary(input.Verb, input.Resource, input.Name, input.Namespace)

	req := &model.ApprovalRequest{
		RequesterID:     user.ID,
		AssigneeID:      &input.AssigneeID,
		ClusterID:       input.ClusterID,
		ClusterName:     cs.Name,
		Method:          input.Method,
		URL:             input.URL,
		Namespace:       input.Namespace,
		Resource:        input.Resource,
		ResourceKind:    kind,
		Name:            input.Name,
		Verb:            input.Verb,
		Body:            input.Body,
		Reason:          input.Reason,
		ResourceVersion: resourceVersion,
		ResourceExists:  resourceExists,
		Summary:         summary,
		Status:          model.ApprovalPending,
		MaxRetries:      3,
	}

	if err := model.DB.Create(req).Error; err != nil {
		return nil, fmt.Errorf("failed to create approval request: %v", err)
	}

	klog.Infof("Approval request #%d created by user %s for %s %s/%s on cluster %s, assigned to user %d",
		req.ID, user.Username, input.Verb, input.Namespace, input.Name, cs.Name, input.AssigneeID)

	return req, nil
}

func snapshotResource(ctx context.Context, cs *cluster.ClientSet, namespace, kind, name string) (string, bool) {
	if kind == "" || name == "" {
		return "", false
	}

	gvk, err := guessGVK(cs, kind)
	if err != nil {
		klog.V(2).Infof("snapshotResource: failed to guess GVK for kind %s: %v", kind, err)
		return "", false
	}

	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(gvk)

	nn := types.NamespacedName{Name: name}
	if namespace != "" && namespace != "_all" {
		nn.Namespace = namespace
	}

	if err := cs.K8sClient.Get(ctx, nn, obj); err != nil {
		if errors.IsNotFound(err) {
			return "", false
		}
		klog.V(2).Infof("snapshotResource: failed to get %s/%s: %v", kind, name, err)
		return "", false
	}

	return obj.GetResourceVersion(), true
}

func guessGVK(cs *cluster.ClientSet, kind string) (schema.GroupVersionKind, error) {
	// ServerPreferredResources may return a partial list together with an
	// error (e.g. "stale GroupVersion discovery: metrics.k8s.io/v1beta1").
	// We use whatever was returned and only surface the error if no match
	// is found in the partial list.
	resources, discErr := cs.K8sClient.ClientSet.Discovery().ServerPreferredResources()

	kindLower := strings.ToLower(kind)
	// First pass: match by Kind name (highest priority).
	for _, list := range resources {
		for _, r := range list.APIResources {
			if strings.ToLower(r.Kind) == kindLower {
				gv, err := schema.ParseGroupVersion(list.GroupVersion)
				if err != nil {
					continue
				}
				return gv.WithKind(r.Kind), nil
			}
		}
	}
	// Second pass: match by plural (r.Name) or singular (r.SingularName) —
	// supports callers that only have the URL resource name (e.g. "pods",
	// "deployments") and CRDs not present in the static Registry.
	for _, list := range resources {
		for _, r := range list.APIResources {
			if strings.ToLower(r.Name) == kindLower || strings.ToLower(r.SingularName) == kindLower {
				gv, err := schema.ParseGroupVersion(list.GroupVersion)
				if err != nil {
					continue
				}
				return gv.WithKind(r.Kind), nil
			}
		}
	}

	if discErr != nil {
		return schema.GroupVersionKind{}, discErr
	}
	return schema.GroupVersionKind{}, fmt.Errorf("resource kind %s not found", kind)
}

// resolveResourceKind returns the best-known Kind name for an approval
// request. It returns req.ResourceKind when set, otherwise falls back to
// the Kind registered for the request's plural resource name. Returns ""
// when no kind can be determined.
func resolveResourceKind(req *model.ApprovalRequest) string {
	if req.ResourceKind != "" {
		return req.ResourceKind
	}
	if meta := common.LookupResource(req.Resource); meta != nil {
		return meta.Kind
	}
	return ""
}

func buildSummary(verb, resource, name, namespace string) string {
	parts := []string{verb, resource}
	if name != "" {
		parts = append(parts, name)
	}
	if namespace != "" && namespace != "_all" {
		parts = append(parts, "in namespace", namespace)
	}
	return strings.Join(parts, " ")
}

func GetByID(id uint) (*model.ApprovalRequest, error) {
	var req model.ApprovalRequest
	if err := model.DB.
		Preload("Requester").
		Preload("Assignee").
		Preload("Approver").
		Preload("Actions.Operator").
		First(&req, id).Error; err != nil {
		return nil, err
	}
	return &req, nil
}

type ListFilter struct {
	Page     int
	Size     int
	Status   string
	Search   string
	Cluster  string
	UserID   uint
	IsAdmin  bool
	IsApprover bool
}

type ListResult struct {
	Data       []model.ApprovalRequest `json:"data"`
	Total      int64                   `json:"total"`
	Page       int                     `json:"page"`
	Size       int                     `json:"size"`
}

func List(user model.User, filter ListFilter) (*ListResult, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.Size < 1 {
		filter.Size = 20
	}

	query := model.DB.Model(&model.ApprovalRequest{})

		isAdmin := userIsAdmin(user)
		isApprover := userIsApprover(user)

	if isAdmin {
		// admin sees all
	} else if isApprover {
		query = query.Where("assignee_id = ? OR requester_id = ?", user.ID, user.ID)
	} else {
		query = query.Where("requester_id = ?", user.ID)
	}

	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if filter.Cluster != "" {
		query = query.Where("cluster_id = ?", filter.Cluster)
	}
	if filter.Search != "" {
		like := "%" + filter.Search + "%"
		query = query.Where("name LIKE ? OR resource LIKE ? OR namespace LIKE ?", like, like, like)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []model.ApprovalRequest
	if err := query.
		Preload("Requester").
		Preload("Assignee").
		Preload("Approver").
		Order("created_at DESC").
		Offset((filter.Page - 1) * filter.Size).
		Limit(filter.Size).
		Find(&items).Error; err != nil {
		return nil, err
	}

	return &ListResult{
		Data:  items,
		Total: total,
		Page:  filter.Page,
		Size:  filter.Size,
	}, nil
}

func Cancel(user model.User, id uint) error {
	req, err := GetByID(id)
	if err != nil {
		return err
	}

	if req.RequesterID != user.ID && !userIsAdmin(user) {
		return fmt.Errorf("no permission to cancel this request")
	}
	if req.Status != model.ApprovalPending {
		return fmt.Errorf("can only cancel pending requests")
	}

	now := time.Now()
	if err := model.DB.Model(req).Updates(map[string]interface{}{
		"status":     string(model.ApprovalCancelled),
		"updated_at": now,
	}).Error; err != nil {
		return err
	}

	action := &model.ApprovalAction{
		ApprovalID: req.ID,
		ActionType: model.ApprovalActionCancel,
		OperatorID: user.ID,
	}
	model.DB.Create(action)

	return nil
}

type ApproveInput struct {
	Reason       string     `json:"reason"`
	ScheduledAt  *time.Time `json:"scheduledAt"`
	ConfirmDrift bool       `json:"confirmDrift"`
}

// VersionDriftError is returned by Approve when the live resource version
// no longer matches the snapshot captured at ticket creation, and the caller
// did not set ConfirmDrift. Callers should surface the embedded VersionStatus
// to the user and re-issue the call with ConfirmDrift=true upon confirmation.
type VersionDriftError struct {
	Status *VersionStatus
}

func (e *VersionDriftError) Error() string {
	if e.Status == nil {
		return "version drift"
	}
	return fmt.Sprintf("version drift: %s", e.Status.Reason)
}

func Approve(user model.User, id uint, input ApproveInput) error {
	req, err := GetByID(id)
	if err != nil {
		return err
	}

	if !canApproveRequest(user, req.AssigneeID) {
		return fmt.Errorf("no permission to approve this request")
	}
	if req.Status != model.ApprovalPending {
		return fmt.Errorf("can only approve pending requests")
	}

	if !input.ConfirmDrift {
		vs, vsErr := CheckVersionStatus(id)
		if vsErr != nil {
			return fmt.Errorf("failed to check version status: %v", vsErr)
		}
		if vs.Status != "matched" {
			return &VersionDriftError{Status: vs}
		}
	}

	now := time.Now()
	updates := map[string]interface{}{
		"status":      string(model.ApprovalApproved),
		"approver_id": user.ID,
		"updated_at":  now,
	}

	if input.ScheduledAt != nil {
		updates["scheduled_at"] = input.ScheduledAt
	} else {
		updates["scheduled_at"] = now
	}

	if err := model.DB.Model(req).Updates(updates).Error; err != nil {
		return err
	}

	action := &model.ApprovalAction{
		ApprovalID: req.ID,
		ActionType: model.ApprovalActionApprove,
		OperatorID: user.ID,
		Reason:     input.Reason,
	}
	model.DB.Create(action)

	klog.Infof("Approval request #%d approved by user %s, scheduled at %v", req.ID, user.Username, input.ScheduledAt)

	return nil
}

func Reject(user model.User, id uint, reason string) error {
	req, err := GetByID(id)
	if err != nil {
		return err
	}

	if !canApproveRequest(user, req.AssigneeID) {
		return fmt.Errorf("no permission to reject this request")
	}
	if req.Status != model.ApprovalPending {
		return fmt.Errorf("can only reject pending requests")
	}

	now := time.Now()
	if err := model.DB.Model(req).Updates(map[string]interface{}{
		"status":        string(model.ApprovalRejected),
		"approver_id":   user.ID,
		"reject_reason": reason,
		"updated_at":    now,
	}).Error; err != nil {
		return err
	}

	action := &model.ApprovalAction{
		ApprovalID: req.ID,
		ActionType: model.ApprovalActionReject,
		OperatorID: user.ID,
		Reason:     reason,
	}
	model.DB.Create(action)

	return nil
}

func ForceExecute(user model.User, id uint) error {
	if !userIsAdmin(user) {
		return fmt.Errorf("only admin can force execute")
	}

	req, err := GetByID(id)
	if err != nil {
		return err
	}
	if req.Status != model.ApprovalApproved && req.Status != model.ApprovalFailed && req.Status != model.ApprovalSkipped {
		return fmt.Errorf("can only force execute approved/failed/skipped requests")
	}

	action := &model.ApprovalAction{
		ApprovalID: req.ID,
		ActionType: model.ApprovalActionForceExec,
		OperatorID: user.ID,
	}
	model.DB.Create(action)

	now := time.Now()
	model.DB.Model(req).Updates(map[string]interface{}{
		"status":        string(model.ApprovalApproved),
		"scheduled_at":  now,
		"next_retry_at": nil,
		"skip_reason":   "",
		"updated_at":    now,
	})

	return nil
}

type VersionStatus struct {
	Status          string `json:"status"`
	ApprovedVersion string `json:"approvedVersion"`
	CurrentVersion  string `json:"currentVersion"`
	ResourceExists  bool   `json:"resourceExists"`
	CanExecute      bool   `json:"canExecute"`
	Reason          string `json:"reason"`
}

func CheckVersionStatus(id uint) (*VersionStatus, error) {
	req, err := GetByID(id)
	if err != nil {
		return nil, err
	}

	// For executed approvals, the resource was already modified by execution.
	// Live cluster state would show a different version than the snapshot,
	// falsely indicating "drift" — so return a static "executed" status.
	if req.Status == model.ApprovalExecuted {
		return &VersionStatus{
			ApprovedVersion: req.ResourceVersion,
			Status:          "executed",
			CanExecute:      false,
			Reason:          "approval has been executed successfully",
		}, nil
	}

	cs, err := getClusterClientSet(req.ClusterID)
	if err != nil {
		return nil, err
	}

	curVersion, curExists := snapshotResource(context.Background(), cs, req.Namespace, resolveResourceKind(req), req.Name)

	vs := &VersionStatus{
		ApprovedVersion: req.ResourceVersion,
		CurrentVersion:  curVersion,
		ResourceExists:  curExists,
	}

	switch req.Verb {
	case "create":
		if curExists {
			vs.Status = "created"
			vs.CanExecute = false
			vs.Reason = fmt.Sprintf("resource already exists (revision %s)", curVersion)
		} else {
			vs.Status = "matched"
			vs.CanExecute = true
		}
	case "update", "patch":
		if !curExists {
			vs.Status = "missing"
			vs.CanExecute = false
			vs.Reason = "resource no longer exists"
		} else if curVersion != req.ResourceVersion {
			vs.Status = "drifted"
			vs.CanExecute = false
			vs.Reason = fmt.Sprintf("version drift: approved=%s, current=%s", req.ResourceVersion, curVersion)
		} else {
			vs.Status = "matched"
			vs.CanExecute = true
		}
	case "delete":
		if !curExists {
			vs.Status = "missing"
			vs.CanExecute = false
			vs.Reason = "resource already deleted"
		} else if curVersion != req.ResourceVersion {
			vs.Status = "drifted"
			vs.CanExecute = false
			vs.Reason = fmt.Sprintf("version drift for delete: approved=%s, current=%s", req.ResourceVersion, curVersion)
		} else {
			vs.Status = "matched"
			vs.CanExecute = true
		}
	default:
		vs.Status = "matched"
		vs.CanExecute = true
	}

	return vs, nil
}

type DiffResult struct {
	OperationType   string `json:"operationType"`
	PreviousYAML    string `json:"previousYaml"`
	ProposedYAML    string `json:"proposedYaml"`
	CurrentVersion  string `json:"currentVersion"`
	SnapshotVersion string `json:"snapshotVersion"`
	ResourceExists  bool   `json:"resourceExists"`
}

func GetDiff(id uint) (*DiffResult, error) {
	req, err := GetByID(id)
	if err != nil {
		return nil, err
	}

	// For executed approvals, use the before/after YAML captured at execution
	// time (stored in resource_histories). Live cluster state after execution
	// would equal the proposed change, making the diff meaningless.
	if req.Status == model.ApprovalExecuted {
		var history model.ResourceHistory
		if err := model.DB.Where("approval_id = ? AND success = ?", req.ID, true).
			Order("created_at DESC").First(&history).Error; err == nil {
			return &DiffResult{
				OperationType:   req.Verb,
				PreviousYAML:    history.PreviousYAML,
				ProposedYAML:    history.ResourceYAML,
				SnapshotVersion: req.ResourceVersion,
			}, nil
		}
		// No successful audit entry (e.g. old data) — fall through to live query
	}

	cs, err := getClusterClientSet(req.ClusterID)
	if err != nil {
		return nil, err
	}

	result := &DiffResult{
		OperationType:   req.Verb,
		SnapshotVersion: req.ResourceVersion,
	}

	if req.Verb != "create" {
		curVersion, curExists := snapshotResource(context.Background(), cs, req.Namespace, resolveResourceKind(req), req.Name)
		result.CurrentVersion = curVersion
		result.ResourceExists = curExists

		if curExists {
			currentYAML, err := getResourceYAML(context.Background(), cs, req.Namespace, req.ResourceKind, req.Name)
			if err == nil {
				result.PreviousYAML = currentYAML
			}
		}
	}

	if req.Verb != "delete" && req.Body != "" {
		proposedYAML, err := jsonBodyToYAML(req.Body)
		if err == nil {
			result.ProposedYAML = proposedYAML
		}
	}

	if req.Verb == "delete" {
		result.ProposedYAML = ""
	}

	return result, nil
}

func getResourceYAML(ctx context.Context, cs *cluster.ClientSet, namespace, kind, name string) (string, error) {
	gvk, err := guessGVK(cs, kind)
	if err != nil {
		return "", err
	}

	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(gvk)

	nn := types.NamespacedName{Name: name}
	if namespace != "" && namespace != "_all" {
		nn.Namespace = namespace
	}

	if err := cs.K8sClient.Get(ctx, nn, obj); err != nil {
		return "", err
	}

	obj.SetManagedFields(nil)
	annotations := obj.GetAnnotations()
	if annotations != nil {
		delete(annotations, "kubectl.kubernetes.io/last-applied-configuration")
		obj.SetAnnotations(annotations)
	}
	stripNullFromMetadata(obj.Object)

	yamlBytes, err := yaml.Marshal(obj)
	if err != nil {
		return "", err
	}
	return string(yamlBytes), nil
}

func jsonBodyToYAML(body string) (string, error) {
	obj := &unstructured.Unstructured{}
	if err := obj.UnmarshalJSON([]byte(body)); err != nil {
		// Partial body (e.g. patch body without kind/apiVersion) —
		// fall back to generic JSON→YAML conversion
		var data interface{}
		if err := json.Unmarshal([]byte(body), &data); err != nil {
			return "", err
		}
		if md, ok := data.(map[string]interface{}); ok {
			stripNullFromMetadata(md)
		}
		yamlBytes, err := yaml.Marshal(data)
		if err != nil {
			return "", err
		}
		return string(yamlBytes), nil
	}
	stripNullFromMetadata(obj.Object)
	yamlBytes, err := yaml.Marshal(obj)
	if err != nil {
		return "", err
	}
	return string(yamlBytes), nil
}

// stripNullFromMetadata recursively walks the object tree and removes
// null-valued keys from any map keyed "metadata". This cleans
// creationTimestamp: null and similar server-populated fields that
// appear in manifests copied from `kubectl get -o yaml`, which would
// otherwise create noise in diffs. Only "metadata" maps are touched —
// null values in spec/status preserve their semantic meaning
// (e.g. spec.tolerations: null vs []).
func stripNullFromMetadata(obj map[string]interface{}) {
	for k, v := range obj {
		if k == "metadata" {
			if md, ok := v.(map[string]interface{}); ok {
				for mk, mv := range md {
					if mv == nil {
						delete(md, mk)
					}
				}
			}
		}
		if nested, ok := v.(map[string]interface{}); ok {
			stripNullFromMetadata(nested)
		}
	}
}

func ListAssignees() ([]map[string]interface{}, error) {
	var users []model.User
	if err := model.DB.Find(&users).Error; err != nil {
		return nil, err
	}

	assignees := make([]map[string]interface{}, 0)
	for _, u := range users {
		if !u.Enabled {
			continue
		}
		isAdmin := userIsAdmin(u)
		isApprover := userIsApprover(u)
		if isAdmin || isApprover {
			assignees = append(assignees, map[string]interface{}{
				"id":         u.ID,
				"username":   u.Username,
				"isAdmin":    isAdmin,
				"isApprover": isApprover,
			})
		}
	}
	return assignees, nil
}

func userIsApprover(user model.User) bool {
	if rbac.IsApprover(user) {
		return true
	}
	var count int64
	model.DB.Table("role_assignments").
		Joins("JOIN roles ON roles.id = role_assignments.role_id").
		Where("role_assignments.subject_type = ? AND role_assignments.subject = ? AND roles.name IN ?",
			model.SubjectTypeUser, user.Username, []string{model.DefaultAdminRole.Name, model.DefaultApproverRole.Name}).
		Count(&count)
	return count > 0
}

func userIsAdmin(user model.User) bool {
	if rbac.UserHasRole(user, model.DefaultAdminRole.Name) {
		return true
	}
	var count int64
	model.DB.Table("role_assignments").
		Joins("JOIN roles ON roles.id = role_assignments.role_id").
		Where("role_assignments.subject_type = ? AND role_assignments.subject = ? AND roles.name = ?",
			model.SubjectTypeUser, user.Username, model.DefaultAdminRole.Name).
		Count(&count)
	return count > 0
}

func canApproveRequest(user model.User, assigneeID *uint) bool {
	if userIsAdmin(user) {
		return true
	}
	if !userIsApprover(user) {
		return false
	}
	if assigneeID == nil {
		return false
	}
	return *assigneeID == user.ID
}

func canAccessApproval(user model.User, req *model.ApprovalRequest) bool {
	if userIsAdmin(user) {
		return true
	}
	if req.RequesterID == user.ID {
		return true
	}
	if userIsApprover(user) && req.AssigneeID != nil && *req.AssigneeID == user.ID {
		return true
	}
	return false
}

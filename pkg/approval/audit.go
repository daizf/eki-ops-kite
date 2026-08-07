package approval

import (
	"fmt"

	"github.com/zxh326/kite/pkg/model"
	"k8s.io/klog/v2"
)

func WritePendingAuditEntry(user model.User, clusterID, clusterName string, approvalID uint, verb, namespace, resource, name, resourceYAML string) {
	history := model.ResourceHistory{
		ClusterID:     clusterID,
		ClusterName:   clusterName,
		ResourceType:  resource,
		ResourceName:  name,
		Namespace:     namespace,
		OperationType: verb,
		OperatorID:    user.ID,
		ApprovalID:    &approvalID,
		Success:       false,
		ErrorMessage:  fmt.Sprintf("RBAC denied — pending approval #%d", approvalID),
		ResourceYAML:  resourceYAML,
	}
	if err := model.DB.Create(&history).Error; err != nil {
		klog.Errorf("Failed to write pending audit entry for approval #%d: %v", approvalID, err)
	}
}

func WriteExecAuditEntry(req *model.ApprovalRequest, clusterID, clusterName string, success bool, errMsg, resourceYAML, previousYAML string) {
	history := model.ResourceHistory{
		ClusterID:     clusterID,
		ClusterName:   clusterName,
		ResourceType:  req.Resource,
		ResourceName:  req.Name,
		Namespace:     req.Namespace,
		OperationType: req.Verb,
		OperatorID:    req.RequesterID,
		ApproverID:    req.ApproverID,
		ApprovalID:    &req.ID,
		Success:       success,
		ErrorMessage:  errMsg,
		ResourceYAML:  resourceYAML,
		PreviousYAML:  previousYAML,
	}
	if err := model.DB.Create(&history).Error; err != nil {
		klog.Errorf("Failed to write exec audit entry for approval #%d: %v", req.ID, err)
	}
}

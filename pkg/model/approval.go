package model

import "time"

type ApprovalStatus string

const (
	ApprovalPending   ApprovalStatus = "pending"
	ApprovalApproved  ApprovalStatus = "approved"
	ApprovalRejected  ApprovalStatus = "rejected"
	ApprovalCancelled ApprovalStatus = "cancelled"
	ApprovalExecuting ApprovalStatus = "executing"
	ApprovalExecuted  ApprovalStatus = "executed"
	ApprovalFailed    ApprovalStatus = "failed"
	ApprovalSkipped   ApprovalStatus = "skipped"
)

func (s ApprovalStatus) IsTerminal() bool {
	switch s {
	case ApprovalExecuted, ApprovalRejected, ApprovalCancelled, ApprovalSkipped:
		return true
	}
	return false
}

type ApprovalRequest struct {
	Model
	RequesterID  uint  `json:"requesterId" gorm:"not null;index"`
	Requester    *User `json:"requester" gorm:"foreignKey:RequesterID;constraint:OnDelete:CASCADE"`

	AssigneeID *uint `json:"assigneeId" gorm:"index"`
	Assignee   *User `json:"assignee" gorm:"foreignKey:AssigneeID;constraint:OnDelete:SET NULL"`

	ClusterID   string `json:"clusterId" gorm:"type:varchar(100);index:idx_approval_lookup,priority:1"`
	ClusterName string `json:"clusterName" gorm:"type:varchar(100);not null;default:'';index:idx_approval_lookup,priority:1"`
	Method      string `json:"method" gorm:"type:varchar(10)"`
	URL         string `json:"url" gorm:"type:varchar(512)"`

	Namespace    string `json:"namespace" gorm:"type:varchar(100)"`
	Resource     string `json:"resource" gorm:"type:varchar(100)"`
	ResourceKind string `json:"resourceKind" gorm:"type:varchar(100)"`
	Name         string `json:"name" gorm:"type:varchar(255)"`
	Verb         string `json:"verb" gorm:"type:varchar(20);not null"`

	Body   string `json:"body" gorm:"type:text"`
	Reason string `json:"reason" gorm:"type:text"`

	ResourceVersion string `json:"resourceVersion" gorm:"type:varchar(50)"`
	ResourceExists  bool   `json:"resourceExists"`

	Summary string          `json:"summary" gorm:"type:text"`
	Status  ApprovalStatus  `json:"status" gorm:"type:varchar(20);not null;default:'pending';index:idx_approval_lookup,priority:2"`

	ApproverID  *uint  `json:"approverId" gorm:"index"`
	Approver    *User  `json:"approver" gorm:"foreignKey:ApproverID;constraint:OnDelete:SET NULL"`
	RejectReason string `json:"rejectReason" gorm:"type:text"`

	ScheduledAt *time.Time `json:"scheduledAt"`

	ExecResult  string      `json:"execResult" gorm:"type:text"`
	ExecError   string      `json:"execError" gorm:"type:text"`
	SkipReason  string      `json:"skipReason" gorm:"type:text"`
	RetryCount  int         `json:"retryCount" gorm:"default:0"`
	MaxRetries  int         `json:"maxRetries" gorm:"default:3"`
	NextRetryAt *time.Time  `json:"nextRetryAt" gorm:"index"`
	ExecutedAt  *time.Time  `json:"executedAt"`

	Actions []ApprovalAction `json:"actions" gorm:"foreignKey:ApprovalID;constraint:OnDelete:CASCADE"`
}

func (ApprovalRequest) TableName() string { return "approval_requests" }

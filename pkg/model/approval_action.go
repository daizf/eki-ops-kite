package model

import "time"

type ApprovalActionType string

const (
	ApprovalActionApprove   ApprovalActionType = "approve"
	ApprovalActionReject    ApprovalActionType = "reject"
	ApprovalActionCancel    ApprovalActionType = "cancel"
	ApprovalActionForceExec ApprovalActionType = "force_execute"
)

type ApprovalAction struct {
	ID         uint               `json:"id" gorm:"primarykey"`
	CreatedAt  time.Time          `json:"createdAt"`
	ApprovalID uint               `json:"approvalId" gorm:"not null;index"`
	ActionType ApprovalActionType `json:"actionType" gorm:"type:varchar(20);not null"`
	OperatorID uint               `json:"operatorId" gorm:"not null;index"`
	Operator   *User              `json:"operator" gorm:"foreignKey:OperatorID;constraint:OnDelete:CASCADE"`
	Reason     string             `json:"reason" gorm:"type:text"`
}

func (ApprovalAction) TableName() string { return "approval_actions" }

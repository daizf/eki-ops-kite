package approval

import (
	"context"
	"time"

	"github.com/zxh326/kite/pkg/model"
	"k8s.io/klog/v2"
)

const ApprovalTaskType = "approval_execute"

type ScheduledExecutor struct {
	executor *Executor
}

func NewScheduledExecutor() *ScheduledExecutor {
	return &ScheduledExecutor{executor: NewExecutor()}
}

func (s *ScheduledExecutor) Run(ctx context.Context, task model.ScheduledTask) error {
	var req model.ApprovalRequest
	if err := model.DB.First(&req, task.Key).Error; err != nil {
		return err
	}

	if req.Status != model.ApprovalApproved {
		klog.V(2).Infof("Approval #%d not in approved state (current: %s), skipping", req.ID, req.Status)
		return nil
	}

	return s.executor.ExecuteOne(ctx, &req)
}

func ScanAndExecute(ctx context.Context) {
	now := time.Now()

	var requests []model.ApprovalRequest
	if err := model.DB.
		Where("status = ? AND (scheduled_at IS NULL OR scheduled_at <= ?)", string(model.ApprovalApproved), now).
		Where("next_retry_at IS NULL OR next_retry_at <= ?", now).
		Find(&requests).Error; err != nil {
		klog.Errorf("Failed to scan approval requests: %v", err)
		return
	}

	executor := NewExecutor()
	for i := range requests {
		if ctx.Err() != nil {
			return
		}
		req := requests[i]
		if err := executor.ExecuteOne(ctx, &req); err != nil {
			klog.Errorf("Approval #%d execution error: %v", req.ID, err)
		}
	}
}

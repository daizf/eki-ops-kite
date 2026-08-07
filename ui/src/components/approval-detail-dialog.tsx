import { useMemo, useState } from 'react'
import { AlertTriangle } from 'lucide-react'
import {
  IconCheck,
  IconLoader2,
  IconX,
} from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import {
  useApprovalDetail,
  useApprovalDiff,
  useApprovalVersionStatus,
  useApproveApproval,
  useCancelApproval,
  useForceExecuteApproval,
  useRejectApproval,
  type ApprovalRequest,
  type VersionStatus,
  useClusterList,
} from '@/lib/api'
import { type ApiError } from '@/lib/api-client'
import type { Cluster } from '@/types/api'
import { formatDate } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { YamlDiffViewer } from '@/components/yaml-diff-viewer'

import { ApprovalStatusBadge } from './approval-status-badge'

interface ApprovalDetailDialogProps {
  approvalId: number | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function ApprovalDetailDialog({
  approvalId,
  open,
  onOpenChange,
}: ApprovalDetailDialogProps) {
  const { t } = useTranslation()
  const { data: detailData } = useApprovalDetail(approvalId ?? undefined)
  const { data: versionStatus } = useApprovalVersionStatus(
    approvalId ?? undefined
  )
  const { data: diffData } = useApprovalDiff(approvalId ?? undefined)
  const { data: clusters = [] } = useClusterList()

  const clusterMap = useMemo(
    () => new Map<string, Cluster>(clusters.map((c) => [c.clusterId, c])),
    [clusters]
  )

  const approval = detailData?.approval

  const [showDiff, setShowDiff] = useState(false)
  const [actionMode, setActionMode] = useState<
    'none' | 'approve' | 'reject'
  >('none')
  const [reason, setReason] = useState('')
  const [executeMode, setExecuteMode] = useState<'immediate' | 'scheduled'>(
    'immediate'
  )
  const [scheduledAt, setScheduledAt] = useState('')
  const [driftConfirm, setDriftConfirm] = useState<VersionStatus | null>(null)

  const approveMutation = useApproveApproval()
  const rejectMutation = useRejectApproval()
  const cancelMutation = useCancelApproval()
  const forceExecuteMutation = useForceExecuteApproval()

  if (!approval) return null

  const handleApprove = (confirmDrift = false) => {
    if (!approvalId) return
    const input: {
      reason?: string
      scheduledAt?: string | null
      confirmDrift?: boolean
    } = {}
    if (reason.trim()) input.reason = reason.trim()
    if (executeMode === 'scheduled' && scheduledAt) {
      input.scheduledAt = new Date(scheduledAt).toISOString()
    }
    if (confirmDrift) input.confirmDrift = true
    approveMutation.mutate(
      { id: approvalId, input },
      {
        onSuccess: () => {
          toast.success(t('approval.messages.approved', 'Approved'))
          setActionMode('none')
          setReason('')
          onOpenChange(false)
        },
        onError: (err: unknown) => {
          const apiErr = err as ApiError
          if (
            apiErr?.status === 409 &&
            apiErr.body?.versionStatus
          ) {
            setDriftConfirm(
              apiErr.body.versionStatus as VersionStatus
            )
            return
          }
          toast.error((err as Error).message)
        },
      }
    )
  }

  const handleReject = () => {
    if (!approvalId || !reason.trim()) return
    rejectMutation.mutate(
      { id: approvalId, reason: reason.trim() },
      {
        onSuccess: () => {
          toast.success(t('approval.messages.rejected', 'Rejected'))
          setActionMode('none')
          setReason('')
          onOpenChange(false)
        },
        onError: (err: Error) => toast.error(err.message),
      }
    )
  }

  const handleCancel = () => {
    if (!approvalId) return
    cancelMutation.mutate(approvalId, {
      onSuccess: () => {
        toast.success(t('approval.messages.cancelled', 'Cancelled'))
        onOpenChange(false)
      },
      onError: (err: Error) => toast.error(err.message),
    })
  }

  const handleForceExecute = () => {
    if (!approvalId) return
    forceExecuteMutation.mutate(approvalId, {
      onSuccess: () => {
        toast.success(
          t('approval.messages.forceExecuted', 'Force execute triggered')
        )
      },
      onError: (err: Error) => toast.error(err.message),
    })
  }

  const canApprove = approval.status === 'pending'
  const canCancel =
    approval.status === 'pending'
  const canForceExecute =
    approval.status === 'approved' ||
    approval.status === 'failed' ||
    approval.status === 'skipped'

  return (
    <>
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent className="!max-w-2xl max-h-[85vh] overflow-y-auto">
          <DialogHeader>
            <DialogTitle className="flex items-center justify-between">
              <span>
                {t('approval.title', 'Approval Request')} #{approval.id}
              </span>
              <ApprovalStatusBadge
                status={approval.status}
                scheduledAt={approval.scheduledAt}
              />
            </DialogTitle>
          </DialogHeader>

          <div className="space-y-4">
            <InfoSection approval={approval} t={t} clusterMap={clusterMap} />

            {versionStatus && (
              <VersionStatusSection
                status={versionStatus}
                t={t}
              />
            )}

            <ReasonSection approval={approval} t={t} />

            {diffData && (diffData.previousYaml || diffData.proposedYaml) && (
              <div className="space-y-2">
                <Label>{t('approval.diff.title', 'YAML Change Preview')}</Label>
                <div className="flex items-center gap-2">
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => setShowDiff(true)}
                  >
                    {t('approval.diff.viewFull', 'View full diff')}
                  </Button>
                </div>
              </div>
            )}

            {approval.actions && approval.actions.length > 0 && (
              <TimelineSection approval={approval} t={t} />
            )}

            {(approval.status === 'executed' ||
              approval.status === 'failed' ||
              approval.status === 'skipped') && (
              <ExecResultSection approval={approval} t={t} />
            )}

            {actionMode === 'none' && (canApprove || canCancel || canForceExecute) && (
              <div className="flex gap-2 pt-2">
                {canApprove && (
                  <Button
                    size="sm"
                    onClick={() => {
                      setActionMode('approve')
                      setReason('')
                    }}
                  >
                    <IconCheck className="mr-1 h-4 w-4" />
                    {t('approval.action.approve', 'Approve')}
                  </Button>
                )}
                {canApprove && (
                  <Button
                    size="sm"
                    variant="destructive"
                    onClick={() => {
                      setActionMode('reject')
                      setReason('')
                    }}
                  >
                    <IconX className="mr-1 h-4 w-4" />
                    {t('approval.action.reject', 'Reject')}
                  </Button>
                )}
                {canCancel && (
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={handleCancel}
                    disabled={cancelMutation.isPending}
                  >
                    {t('approval.action.cancel', 'Cancel')}
                  </Button>
                )}
                {canForceExecute && (
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={handleForceExecute}
                    disabled={forceExecuteMutation.isPending}
                  >
                    {t('approval.action.forceExecute', 'Force execute')}
                  </Button>
                )}
              </div>
            )}

            {actionMode === 'approve' && (
              <ActionForm
                mode="approve"
                reason={reason}
                setReason={setReason}
                executeMode={executeMode}
                setExecuteMode={setExecuteMode}
                scheduledAt={scheduledAt}
                setScheduledAt={setScheduledAt}
                onSubmit={() => handleApprove(false)}
                onCancel={() => setActionMode('none')}
                isPending={approveMutation.isPending}
                t={t}
              />
            )}

            {actionMode === 'reject' && (
              <ActionForm
                mode="reject"
                reason={reason}
                setReason={setReason}
                executeMode={executeMode}
                setExecuteMode={setExecuteMode}
                scheduledAt={scheduledAt}
                setScheduledAt={setScheduledAt}
                onSubmit={handleReject}
                onCancel={() => setActionMode('none')}
                isPending={rejectMutation.isPending}
                t={t}
              />
            )}
          </div>
        </DialogContent>
      </Dialog>

      {diffData && (
        <YamlDiffViewer
          open={showDiff}
          onOpenChange={setShowDiff}
          original={diffData.previousYaml || ''}
          modified={diffData.proposedYaml || ''}
          title={`${t('approval.diff.title', 'YAML Change Preview')} - #${approval.id}`}
          height={560}
        />
      )}

      <Dialog
        open={driftConfirm !== null}
        onOpenChange={(o) => {
          if (!o) setDriftConfirm(null)
        }}
      >
        <DialogContent className="max-w-md">
          <DialogHeader>
            <div className="flex items-center gap-3">
              <div className="flex h-10 w-10 items-center justify-center rounded-full bg-destructive/10">
                <AlertTriangle className="h-5 w-5 text-destructive" />
              </div>
              <DialogTitle>
                {t('approval.approveDrift.title', 'Version Drift Detected')}
              </DialogTitle>
            </div>
          </DialogHeader>
          <DialogDescription>
            {t(
              'approval.approveDrift.description',
              'The resource has changed since the ticket was created. Approving will apply the original proposed change to the current state.'
            )}
          </DialogDescription>
          {driftConfirm && (
            <div className="rounded-lg border bg-muted/30 p-4 text-sm space-y-1">
              <div>
                <span className="font-medium">
                  {t('approval.diff.snapshotVersion', 'Snapshot version')}:
                </span>{' '}
                <code>{driftConfirm.approvedVersion || '-'}</code>
              </div>
              <div>
                <span className="font-medium">
                  {t('approval.diff.currentVersion', 'Current version')}:
                </span>{' '}
                <code>{driftConfirm.currentVersion || '-'}</code>
              </div>
              <div>
                <span className="font-medium">
                  {t(
                    'approval.sections.versionStatus',
                    'Version Status (realtime)'
                  )}
                  :
                </span>{' '}
                {t(`approval.version.${driftConfirm.status}`, {
                  defaultValue: driftConfirm.reason,
                })}
              </div>
              {driftConfirm.reason && (
                <div className="text-muted-foreground pt-1">
                  {driftConfirm.reason}
                </div>
              )}
            </div>
          )}
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => setDriftConfirm(null)}
            >
              {t('common.actions.cancel')}
            </Button>
            <Button
              variant="destructive"
              onClick={() => {
                setDriftConfirm(null)
                handleApprove(true)
              }}
            >
              {t('approval.approveDrift.confirmApprove', 'Approve Anyway')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}

function InfoSection({
  approval,
  t,
  clusterMap,
}: {
  approval: ApprovalRequest
  t: ReturnType<typeof useTranslation>["t"]
  clusterMap: Map<string, Cluster>
}) {
  const clusterInfo = clusterMap.get(approval.clusterId)
  return (
    <div className="rounded-md border bg-muted/50 p-3 text-sm space-y-1">
      <Row
        label={t('common.fields.cluster', 'Cluster')}
        value={
          clusterInfo
            ? `${clusterInfo.name} (${clusterInfo.clusterId})`
            : approval.clusterName || approval.clusterId
        }
        title={
          clusterInfo
            ? `${clusterInfo.name} (${clusterInfo.clusterId})`
            : approval.clusterName || approval.clusterId
        }
      />
      <Row
        label={t('common.fields.pool', 'Resource Pool')}
        value={clusterInfo?.pool?.poolName || '-'}
      />
      <Row
        label={t('common.fields.namespace', 'Namespace')}
        value={
          approval.namespace === '_all'
            ? t('common.values.allNamespaces', 'All')
            : approval.namespace || '-'
        }
      />
      <Row
        label={t('common.fields.resourceName', 'Resource Name')}
        value={
          approval.name
            ? `${approval.resourceKind || approval.resource} / ${approval.name}`
            : approval.resourceKind || approval.resource
        }
      />
      <Row
        label={t('common.fields.operation', 'Operation')}
        value={t(`rbac.verb.${approval.verb}`, { defaultValue: approval.verb })}
      />
      <Row
        label={t('approval.requester', 'Requester')}
        value={approval.requester?.username || '-'}
      />
      <Row
        label={t('approval.assignee', 'Approver')}
        value={approval.assignee?.username || '-'}
      />
      {approval.approver && (
        <Row
          label={t('approval.actualApprover', 'Actual approver')}
          value={approval.approver?.username || '-'}
        />
      )}
      {approval.resourceVersion && (
        <Row
          label={t('approval.diff.snapshotVersion', 'Snapshot version')}
          value={approval.resourceVersion}
        />
      )}
    </div>
  )
}

function Row({
  label,
  value,
  title,
}: {
  label: string
  value: string
  title?: string
}) {
  return (
    <div className="flex justify-between gap-3">
      <span className="text-muted-foreground shrink-0">{label}:</span>
      <span
        className="font-medium truncate text-right"
        title={title ?? value}
      >
        {value}
      </span>
    </div>
  )
}

function VersionStatusSection({
  status,
  t,
}: {
  status: {
    status: string
    approvedVersion: string
    currentVersion: string
    resourceExists: boolean
    canExecute: boolean
    reason: string
  }
  t: ReturnType<typeof useTranslation>["t"]
}) {
  const colorMap: Record<string, string> = {
    matched: 'bg-green-500/15 text-green-700 dark:text-green-400 border-green-500/30',
    drifted: 'bg-amber-500/15 text-amber-700 dark:text-amber-400 border-amber-500/30',
    missing: 'bg-red-500/15 text-red-700 dark:text-red-400 border-red-500/30',
    created: 'bg-red-500/15 text-red-700 dark:text-red-400 border-red-500/30',
    executed: 'bg-blue-500/15 text-blue-700 dark:text-blue-400 border-blue-500/30',
  }

  return (
    <div className="rounded-md border p-3 space-y-2">
      <Label className="text-xs text-muted-foreground">
        {t('approval.sections.versionStatus', 'Version Status (realtime)')}
      </Label>
      <div className="flex items-center gap-2">
        <Badge
          variant="outline"
          className={colorMap[status.status] || ''}
        >
          {t(`approval.version.${status.status}`, {
            defaultValue: status.status,
          })}
        </Badge>
        {status.currentVersion && (
          <span className="text-xs text-muted-foreground">
            {t('approval.diff.currentVersion', 'Current version')}:{' '}
            {status.currentVersion}
          </span>
        )}
      </div>
      {status.reason && (
        <p className="text-xs text-muted-foreground">{status.reason}</p>
      )}
    </div>
  )
}

function ReasonSection({
  approval,
  t,
}: {
  approval: ApprovalRequest
  t: ReturnType<typeof useTranslation>["t"]
}) {
  if (!approval.reason) return null
  return (
    <div className="rounded-md border p-3 space-y-1">
      <Label className="text-xs text-muted-foreground">
        {t('approval.sections.requestReason', 'Request Reason')}
      </Label>
      <p className="text-sm whitespace-pre-wrap">{approval.reason}</p>
    </div>
  )
}

function TimelineSection({
  approval,
  t,
}: {
  approval: ApprovalRequest
  t: ReturnType<typeof useTranslation>["t"]
}) {
  return (
    <div className="rounded-md border p-3 space-y-2">
      <Label className="text-xs text-muted-foreground">
        {t('approval.sections.history', 'Approval Timeline')}
      </Label>
      <div className="space-y-2">
        {approval.actions?.map((action) => (
          <div key={action.id} className="flex items-start gap-2 text-sm">
            <div className="mt-1 h-2 w-2 rounded-full bg-primary shrink-0" />
            <div>
              <span className="text-muted-foreground">
                {formatDate(action.createdAt)}
              </span>{' '}
              <span className="font-medium">
                {action.operator?.username || '-'}
              </span>{' '}
              <span>
                {t(`approval.action.${action.actionType}`, {
                  defaultValue: action.actionType,
                })}
              </span>
              {action.reason && (
                <span className="text-muted-foreground"> — {action.reason}</span>
              )}
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}

function ExecResultSection({
  approval,
  t,
}: {
  approval: ApprovalRequest
  t: ReturnType<typeof useTranslation>["t"]
}) {
  const isError =
    approval.status === 'failed' || approval.status === 'skipped'
  return (
    <div className="rounded-md border p-3 space-y-1">
      <Label className="text-xs text-muted-foreground">
        {t('approval.sections.execResult', 'Execution Result')}
      </Label>
      <div className="flex items-center gap-2">
        <Badge variant={isError ? 'destructive' : 'default'}>
          {t(`approval.status.${approval.status}`, {
            defaultValue: approval.status,
          })}
        </Badge>
        {approval.executedAt && (
          <span className="text-xs text-muted-foreground">
            {formatDate(approval.executedAt)}
          </span>
        )}
      </div>
      {(approval.execError || approval.skipReason) && (
        <p className="text-xs text-muted-foreground whitespace-pre-wrap">
          {approval.skipReason || approval.execError}
        </p>
      )}
    </div>
  )
}

function ActionForm({
  mode,
  reason,
  setReason,
  executeMode,
  setExecuteMode,
  scheduledAt,
  setScheduledAt,
  onSubmit,
  onCancel,
  isPending,
  t,
}: {
  mode: 'approve' | 'reject'
  reason: string
  setReason: (v: string) => void
  executeMode: 'immediate' | 'scheduled'
  setExecuteMode: (v: 'immediate' | 'scheduled') => void
  scheduledAt: string
  setScheduledAt: (v: string) => void
  onSubmit: () => void
  onCancel: () => void
  isPending: boolean
  t: ReturnType<typeof useTranslation>["t"]
}) {
  const isApprove = mode === 'approve'
  const reasonRequired = !isApprove

  return (
    <div className="rounded-md border p-3 space-y-3">
      <div className="space-y-2">
        <Label>
          {isApprove
            ? t('approval.handleNote', 'Handle note')
            : t('approval.rejectReason', 'Reject reason')}
          {reasonRequired && ' *'}
        </Label>
        <Textarea
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          rows={2}
          placeholder={t('approval.reasonPlaceholder', 'Please explain...')}
        />
      </div>

      {isApprove && (
        <div className="space-y-2">
          <Label>{t('approval.execute.executeMode', 'Execute mode')}</Label>
          <ToggleGroup
            type="single"
            value={executeMode}
            onValueChange={(v: string) => {
              if (v === 'immediate' || v === 'scheduled') {
                setExecuteMode(v)
              }
            }}
            className="flex gap-4"
          >
            <div className="flex items-center gap-2">
              <ToggleGroupItem
                value="immediate"
                id="immediate"
                className="data-[state=on]:bg-primary data-[state=on]:text-primary-foreground"
              />
              <Label htmlFor="immediate">
                {t('approval.execute.immediate', 'Execute immediately')}
              </Label>
            </div>
            <div className="flex items-center gap-2">
              <ToggleGroupItem
                value="scheduled"
                id="scheduled"
                className="data-[state=on]:bg-primary data-[state=on]:text-primary-foreground"
              />
              <Label htmlFor="scheduled">
                {t('approval.execute.scheduled', 'Scheduled execution')}
              </Label>
            </div>
          </ToggleGroup>

          {executeMode === 'scheduled' && (
            <div className="space-y-1">
              <Label>
                {t('approval.execute.scheduledAt', 'Scheduled time')}
              </Label>
              <input
                type="datetime-local"
                value={scheduledAt}
                onChange={(e) => setScheduledAt(e.target.value)}
                className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 py-1 text-sm shadow-xs"
              />
              <p className="text-xs text-muted-foreground">
                {t('approval.execute.scheduleHint', 'Recommended during low-traffic hours')}
              </p>
            </div>
          )}
        </div>
      )}

      <div className="flex gap-2 justify-end">
        <Button variant="outline" size="sm" onClick={onCancel} disabled={isPending}>
          {t('common.actions.cancel', 'Cancel')}
        </Button>
        <Button
          size="sm"
          variant={isApprove ? 'default' : 'destructive'}
          onClick={onSubmit}
          disabled={isPending || (reasonRequired && !reason.trim())}
        >
          {isPending ? (
            <IconLoader2 className="mr-1 h-4 w-4 animate-spin" />
          ) : isApprove ? (
            <IconCheck className="mr-1 h-4 w-4" />
          ) : (
            <IconX className="mr-1 h-4 w-4" />
          )}
          {isApprove
            ? t('approval.action.approve', 'Approve')
            : t('approval.action.reject', 'Reject')}
        </Button>
      </div>
    </div>
  )
}

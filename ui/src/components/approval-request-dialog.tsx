import { useEffect, useMemo, useState } from 'react'
import { IconAlertTriangle, IconLoader2 } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { useAssignees, useCreateApproval } from '@/lib/api'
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
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'

interface ApprovalRequestDialogProps {
  info: {
    cluster: string
    namespace: string
    resource: string
    name: string
    verb: string
    method: string
    url: string
    [key: string]: unknown
  }
  body?: unknown
  onClose: () => void
}

export function ApprovalRequestDialog({
  info,
  body,
  onClose,
}: ApprovalRequestDialogProps) {
  const { t } = useTranslation()
  const { data: assigneesData, isLoading: assigneesLoading } = useAssignees()
  const createMutation = useCreateApproval()

  const [assigneeId, setAssigneeId] = useState<string>('')
  const [reason, setReason] = useState('')

  const assignees = useMemo(
    () => assigneesData?.assignees ?? [],
    [assigneesData]
  )

  useEffect(() => {
    if (assignees.length > 0 && !assigneeId) {
      const firstAdmin = assignees.find((a) => a.isAdmin)
      setAssigneeId(String((firstAdmin ?? assignees[0]).id))
    }
  }, [assignees, assigneeId])

  const handleSubmit = async () => {
    if (!assigneeId || !reason.trim()) return

    const bodyStr =
      typeof body === 'string'
        ? body
        : body != null
          ? JSON.stringify(body)
          : ''

    createMutation.mutate(
      {
        clusterId: (info.clusterID as string) || info.cluster,
        namespace: info.namespace,
        resource: info.resource,
        resourceKind: String(info.resourceKind ?? ''),
        name: info.name,
        verb: info.verb,
        method: info.method,
        url: info.url,
        body: bodyStr,
        reason: reason.trim(),
        assigneeId: Number(assigneeId),
      },
      {
        onSuccess: (data) => {
          toast.success(
            t('approval.messages.created', {
              id: data.approval.id,
              defaultValue: `Approval request #${data.approval.id} created`,
            })
          )
          onClose()
        },
        onError: (err: Error) => {
          toast.error(err.message)
        },
      }
    )
  }

  const verbLabel = t(`rbac.verb.${info.verb}`, { defaultValue: info.verb })
  const resourceLabel = t(`nav.${info.resource}`, {
    defaultValue: info.resource,
  })

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="!max-w-lg">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <IconAlertTriangle className="h-5 w-5 text-amber-500" />
            {t('approval.noPermission', 'No Permission')}
          </DialogTitle>
          <DialogDescription>
            {t('approval.noPermissionDesc', {
              verb: verbLabel,
              resource: resourceLabel,
        cluster: (info.clusterID as string) || info.cluster,
              namespace: info.namespace,
              defaultValue: `You don't have permission to ${verbLabel} ${resourceLabel}`,
            })}
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4">
          <div className="rounded-md border bg-muted/50 p-3 text-sm space-y-1">
            <div className="flex justify-between">
              <span className="text-muted-foreground">
                {t('common.fields.cluster', 'Cluster')}:
              </span>
              <span className="font-medium">{info.cluster}</span>
            </div>
            <div className="flex justify-between">
              <span className="text-muted-foreground">
                {t('common.fields.namespace', 'Namespace')}:
              </span>
              <span className="font-medium">
                {info.namespace === '_all'
                  ? t('common.values.allNamespaces', 'All')
                  : info.namespace || '-'}
              </span>
            </div>
            <div className="flex justify-between">
              <span className="text-muted-foreground">
                {t('common.fields.resource', 'Resource')}:
              </span>
              <span className="font-medium">{resourceLabel}</span>
            </div>
            {info.name && (
              <div className="flex justify-between">
                <span className="text-muted-foreground">
                  {t('common.fields.name', 'Name')}:
                </span>
                <span className="font-medium">{info.name}</span>
              </div>
            )}
            <div className="flex justify-between">
              <span className="text-muted-foreground">
                {t('common.fields.operation', 'Operation')}:
              </span>
              <span className="font-medium">{verbLabel}</span>
            </div>
          </div>

          <div className="space-y-2">
            <Label>
              {t('approval.assignee', 'Approver')} *
            </Label>
            <Select value={assigneeId} onValueChange={setAssigneeId}>
              <SelectTrigger>
                <SelectValue
                  placeholder={t(
                    'approval.assigneePlaceholder',
                    'Select approver'
                  )}
                />
              </SelectTrigger>
              <SelectContent>
                {assignees.map((a) => (
                  <SelectItem key={a.id} value={String(a.id)}>
                    {a.username}
                    {a.isAdmin && (
                      <span className="ml-1 text-xs text-muted-foreground">
                        ({t('approval.assigneeAdmin', 'Admin')})
                      </span>
                    )}
                    {!a.isAdmin && a.isApprover && (
                      <span className="ml-1 text-xs text-muted-foreground">
                        ({t('approval.assigneeApprover', 'Approver')})
                      </span>
                    )}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            {assigneesLoading && (
              <p className="text-xs text-muted-foreground">
                {t('common.messages.loading', 'Loading...')}
              </p>
            )}
          </div>

          <div className="space-y-2">
            <Label>
              {t('approval.reasonLabel', 'Request reason')} *
            </Label>
            <Textarea
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              placeholder={t(
                'approval.reasonPlaceholder',
                'Please explain the reason for this request...'
              )}
              rows={3}
            />
          </div>
        </div>

        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={createMutation.isPending}>
            {t('common.actions.cancel', 'Cancel')}
          </Button>
          <Button
            onClick={handleSubmit}
            disabled={
              createMutation.isPending ||
              !assigneeId ||
              !reason.trim()
            }
          >
            {createMutation.isPending ? (
              <>
                <IconLoader2 className="mr-2 h-4 w-4 animate-spin" />
                {t('common.messages.submitting', 'Submitting...')}
              </>
            ) : (
              t('approval.createButton', 'Submit approval request')
            )}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

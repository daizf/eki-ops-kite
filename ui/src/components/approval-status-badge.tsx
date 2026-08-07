import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'
import { useTranslation } from 'react-i18next'

import type { ApprovalRequest } from '@/lib/api'

const statusConfig: Record<
  string,
  { variant: 'default' | 'secondary' | 'destructive' | 'outline'; className?: string }
> = {
  pending: { variant: 'secondary', className: 'bg-amber-500/15 text-amber-700 dark:text-amber-400 border-amber-500/30' },
  approved: { variant: 'default', className: 'bg-blue-500/15 text-blue-700 dark:text-blue-400 border-blue-500/30' },
  rejected: { variant: 'destructive' },
  cancelled: { variant: 'outline' },
  executing: { variant: 'secondary', className: 'bg-purple-500/15 text-purple-700 dark:text-purple-400 border-purple-500/30' },
  executed: { variant: 'default', className: 'bg-green-500/15 text-green-700 dark:text-green-400 border-green-500/30' },
  failed: { variant: 'destructive' },
  skipped: { variant: 'outline', className: 'bg-gray-500/15 text-gray-600 dark:text-gray-400 border-gray-500/30' },
}

export function ApprovalStatusBadge({
  status,
  scheduledAt,
}: {
  status: ApprovalRequest['status']
  scheduledAt?: string
}) {
  const { t } = useTranslation()
  const config = statusConfig[status] ?? { variant: 'outline' as const }

  let label = t(`approval.status.${status}`, { defaultValue: status })
  if (status === 'approved' && scheduledAt) {
    const scheduled = new Date(scheduledAt)
    const now = new Date()
    if (scheduled > now) {
      label += ` (${scheduled.toLocaleTimeString()})
      `
    }
  }

  return (
    <Badge variant={config.variant} className={cn(config.className)}>
      {label}
    </Badge>
  )
}

import { useEffect, useMemo, useState } from 'react'
import {
  type ColumnDef,
  getCoreRowModel,
  useReactTable,
  type PaginationState,
} from '@tanstack/react-table'
import { IconShieldCheck } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'

import { useApprovalList, useClusterList, usePoolList, type ApprovalRequest } from '@/lib/api'
import { useAuth } from '@/contexts/auth-context'
import { formatDate } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'

import { ApprovalStatusBadge } from '../approval-status-badge'
import { ApprovalDetailDialog } from '../approval-detail-dialog'
import { ResourceTableView } from '../resource-table-view'

export function ApprovalManagement() {
  const { t } = useTranslation()
  const { user } = useAuth()
  const isAdmin = user?.isAdmin() ?? false

  const [pagination, setPagination] = useState<PaginationState>({
    pageIndex: 0,
    pageSize: 20,
  })
  const [status, setStatus] = useState('')
  const [search, setSearch] = useState('')
  const [clusterFilter, setClusterFilter] = useState('')
  const [poolFilter, setPoolFilter] = useState('')
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [detailOpen, setDetailOpen] = useState(false)

  const { data: clusters = [] } = useClusterList()
  const { data: pools = [] } = usePoolList()
  const showCluster = clusters.length > 1
  const showPool = pools.length > 0

  const visibleClusters = useMemo(
    () =>
      poolFilter
        ? clusters.filter((c) => c.poolId === poolFilter)
        : clusters,
    [clusters, poolFilter]
  )

  useEffect(() => {
    if (
      clusterFilter &&
      !visibleClusters.some((c) => c.clusterId === clusterFilter)
    ) {
      setClusterFilter('')
    }
  }, [visibleClusters, clusterFilter])

  const { data, isLoading, error } = useApprovalList(
    pagination.pageIndex + 1,
    pagination.pageSize,
    status || undefined,
    search || undefined,
    showCluster ? clusterFilter || undefined : undefined
  )

  const columns = useMemo<ColumnDef<ApprovalRequest>[]>(
    () => [
      {
        id: 'id',
        header: 'ID',
        cell: ({ row }) => (
          <Button
            variant="link"
            className="h-auto p-0 font-medium"
            onClick={() => {
              setSelectedId(row.original.id)
              setDetailOpen(true)
            }}
          >
            #{row.original.id}
          </Button>
        ),
      },
      {
        id: 'createdAt',
        header: t('common.fields.time', 'Time'),
        cell: ({ row }) => (
          <span className="text-sm text-muted-foreground">
            {formatDate(row.original.createdAt)}
          </span>
        ),
      },
      {
        id: 'requester',
        header: t('approval.requester', 'Requester'),
        cell: ({ row }) => (
          <span className="text-sm font-medium">
            {row.original.requester?.username || '-'}
          </span>
        ),
      },
      {
        id: 'resource',
        header: t('common.fields.resource', 'Resource'),
        cell: ({ row }) => {
          const r = row.original
          return (
            <div className="text-sm">
              <div className="font-medium">
                {r.name || '-'}
                {r.namespace && r.namespace !== '_all' && (
                  <span className="text-muted-foreground">
                    {' '}
                    / {r.namespace}
                  </span>
                )}
              </div>
              <div className="text-xs text-muted-foreground">
                {r.resourceKind || r.resource}
              </div>
            </div>
          )
        },
      },
      {
        id: 'verb',
        header: t('common.fields.operation', 'Operation'),
        cell: ({ row }) => (
          <Badge variant="outline">
            {t(`rbac.verb.${row.original.verb}`, {
              defaultValue: row.original.verb,
            })}
          </Badge>
        ),
      },
      ...(showCluster
        ? [
            {
              id: 'cluster',
              header: t('common.fields.cluster', 'Cluster'),
              cell: ({ row }: { row: { original: ApprovalRequest } }) => (
                <div className="text-sm">
                  <div className="font-medium">
                    {row.original.clusterName || '-'}
                  </div>
                  <div className="text-xs text-muted-foreground">
                    {row.original.clusterId || '-'}
                  </div>
                </div>
              ),
            },
          ]
        : []),
      {
        id: 'status',
        header: t('common.fields.status', 'Status'),
        cell: ({ row }) => (
          <ApprovalStatusBadge
            status={row.original.status}
            scheduledAt={row.original.scheduledAt}
          />
        ),
      },
      {
        id: 'assignee',
        header: t('approval.assignee', 'Approver'),
        cell: ({ row }) => (
          <span className="text-sm">
            {row.original.assignee?.username || '-'}
          </span>
        ),
      },
    ],
    [t, showCluster]
  )

  const table = useReactTable<ApprovalRequest>({
    data: data?.data ?? [],
    columns,
    getCoreRowModel: getCoreRowModel(),
    state: { pagination },
    onPaginationChange: setPagination,
    manualPagination: true,
    pageCount:
      Math.ceil((data?.total ?? 0) / pagination.pageSize) || 0,
  })

  return (
    <Card>
      <CardHeader>
        <div className="flex items-center justify-between">
          <div>
            <CardTitle className="flex items-center gap-2">
              <IconShieldCheck className="h-5 w-5" />
              {t('approval.management', 'Approval Management')}
            </CardTitle>
            <p className="text-sm text-muted-foreground">
              {isAdmin
                ? t(
                    'approval.managementDescAdmin',
                    'Review and approve all approval requests'
                  )
                : t(
                    'approval.managementDescApprover',
                    'Review and approve requests assigned to you'
                  )}
            </p>
          </div>
          <div className="flex items-center gap-2">
            <Input
              placeholder={t(
                'common.placeholders.searchResourceName',
                'Search...'
              )}
              value={search}
              onChange={(e) => {
                setSearch(e.target.value)
                setPagination((p) => ({ ...p, pageIndex: 0 }))
              }}
              className="w-48"
            />
            <Select
              value={status || 'all'}
              onValueChange={(v) => {
                setStatus(v === 'all' ? '' : v)
                setPagination((p) => ({ ...p, pageIndex: 0 }))
              }}
            >
              <SelectTrigger className="w-36">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">
                  {t('common.values.all', 'All')}
                </SelectItem>
                <SelectItem value="pending">
                  {t('approval.status.pending', 'Pending')}
                </SelectItem>
                <SelectItem value="approved">
                  {t('approval.status.approved', 'Approved')}
                </SelectItem>
                <SelectItem value="rejected">
                  {t('approval.status.rejected', 'Rejected')}
                </SelectItem>
                <SelectItem value="executed">
                  {t('approval.status.executed', 'Executed')}
                </SelectItem>
                <SelectItem value="failed">
                  {t('approval.status.failed', 'Failed')}
                </SelectItem>
                <SelectItem value="skipped">
                  {t('approval.status.skipped', 'Skipped')}
                </SelectItem>
                <SelectItem value="cancelled">
                  {t('approval.status.cancelled', 'Cancelled')}
                </SelectItem>
              </SelectContent>
            </Select>
            {showPool && (
              <Select
                value={poolFilter || 'all'}
                onValueChange={(v) => {
                  setPoolFilter(v === 'all' ? '' : v)
                  setClusterFilter('')
                  setPagination((p) => ({ ...p, pageIndex: 0 }))
                }}
              >
                <SelectTrigger className="w-44">
                  <SelectValue
                    placeholder={t('common.values.allPools', 'All Pools')}
                  />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">
                    {t('common.values.allPools', 'All Pools')}
                  </SelectItem>
                  {pools.map((pool) => (
                    <SelectItem key={pool.poolId} value={pool.poolId}>
                      {pool.poolName}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )}
            {showCluster && (
              <Select
                value={clusterFilter || 'all'}
                onValueChange={(v) => {
                  setClusterFilter(v === 'all' ? '' : v)
                  setPagination((p) => ({ ...p, pageIndex: 0 }))
                }}
              >
                <SelectTrigger className="w-56">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">
                    {t('common.values.allClusters', 'All Clusters')}
                  </SelectItem>
                  {visibleClusters.map((c) => (
                    <SelectItem
                      key={c.clusterId}
                      value={c.clusterId}
                      title={c.clusterId}
                    >
                      <div className="flex flex-col">
                        <span className="font-medium">{c.name}</span>
                        <span className="text-xs text-muted-foreground">
                          {c.clusterId.slice(0, 8)}
                        </span>
                      </div>
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )}
          </div>
        </div>
      </CardHeader>
      <CardContent>
        <ResourceTableView
          table={table}
          columnCount={columns.length}
          isLoading={isLoading}
          data={data?.data}
          allPageSize={data?.total ?? 0}
          emptyState={
            error ? (
              <div className="py-10 text-center text-destructive">
                {t('common.messages.failedToLoad', {
                  resource: t('approval.management', 'approvals'),
                  defaultValue: 'Failed to load',
                })}
              </div>
            ) : (
              <div className="py-10 text-center text-muted-foreground">
                {t('common.messages.noItemsFound', {
                  resource: t('approval.management', 'approvals'),
                  defaultValue: 'No items found',
                })}
              </div>
            )
          }
          hasActiveFilters={
            Boolean(status) ||
            Boolean(search) ||
            Boolean(poolFilter) ||
            Boolean(clusterFilter)
          }
          filteredRowCount={data?.data?.length ?? 0}
          totalRowCount={data?.total ?? 0}
          searchQuery={search}
          pagination={pagination}
          setPagination={setPagination}
          maxBodyHeightClassName="max-h-[600px]"
        />
      </CardContent>

      <ApprovalDetailDialog
        approvalId={selectedId}
        open={detailOpen}
        onOpenChange={(open) => {
          setDetailOpen(open)
          if (!open) setSelectedId(null)
        }}
      />
    </Card>
  )
}

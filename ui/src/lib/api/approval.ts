import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { apiClient } from '../api-client'

export interface ApprovalRequest {
  id: number
  createdAt: string
  updatedAt: string
  requesterId: number
  requester?: { id: number; username: string }
  assigneeId?: number
  assignee?: { id: number; username: string }
  clusterId: string
  clusterName: string
  method: string
  url: string
  namespace: string
  resource: string
  resourceKind: string
  name: string
  verb: string
  body: string
  reason: string
  resourceVersion: string
  resourceExists: boolean
  summary: string
  status:
    | 'pending'
    | 'approved'
    | 'rejected'
    | 'cancelled'
    | 'executing'
    | 'executed'
    | 'failed'
    | 'skipped'
  approverId?: number
  approver?: { id: number; username: string }
  rejectReason: string
  scheduledAt?: string
  execResult: string
  execError: string
  skipReason: string
  retryCount: number
  maxRetries: number
  nextRetryAt?: string
  executedAt?: string
  actions?: ApprovalAction[]
}

export interface ApprovalAction {
  id: number
  createdAt: string
  approvalId: number
  actionType: 'approve' | 'reject' | 'cancel' | 'force_execute'
  operatorId: number
  operator?: { id: number; username: string }
  reason: string
}

export interface ApprovalListResult {
  data: ApprovalRequest[]
  total: number
  page: number
  size: number
}

export interface Assignee {
  id: number
  username: string
  isAdmin: boolean
  isApprover: boolean
}

export interface VersionStatus {
  status: 'matched' | 'drifted' | 'missing' | 'created'
  approvedVersion: string
  currentVersion: string
  resourceExists: boolean
  canExecute: boolean
  reason: string
}

export interface DiffResult {
  operationType: string
  previousYaml: string
  proposedYaml: string
  currentVersion: string
  snapshotVersion: string
  resourceExists: boolean
}

export interface CreateApprovalInput {
  clusterId: string
  namespace: string
  resource: string
  resourceKind: string
  name: string
  verb: string
  method: string
  url: string
  body: string
  reason: string
  assigneeId: number
}

export interface ApproveInput {
  reason?: string
  scheduledAt?: string | null
  confirmDrift?: boolean
}

export function useApprovalList(
  page: number,
  size: number,
  status?: string,
  search?: string,
  cluster?: string
) {
  return useQuery<ApprovalListResult>({
    queryKey: ['approval-list', { page, size, status, search, cluster }],
    queryFn: async () => {
      const params = new URLSearchParams({
        page: String(page),
        size: String(size),
      })
      if (status) params.set('status', status)
      if (search) params.set('search', search)
      if (cluster) params.set('cluster', cluster)
      return apiClient.get<ApprovalListResult>(`/approvals/?${params}`)
    },
    refetchInterval: 5000,
  })
}

export function useApprovalDetail(id?: number) {
  return useQuery<{ approval: ApprovalRequest }>({
    queryKey: ['approval-detail', id],
    queryFn: async () =>
      apiClient.get<{ approval: ApprovalRequest }>(`/approvals/${id}`),
    enabled: id != null && id > 0,
  })
}

export function useApprovalVersionStatus(id?: number) {
  return useQuery<VersionStatus>({
    queryKey: ['approval-version-status', id],
    queryFn: async () =>
      apiClient.get<VersionStatus>(`/approvals/${id}/version-status`),
    enabled: id != null && id > 0,
    refetchInterval: 30000,
  })
}

export function useApprovalDiff(id?: number) {
  return useQuery<DiffResult>({
    queryKey: ['approval-diff', id],
    queryFn: async () =>
      apiClient.get<DiffResult>(`/approvals/${id}/diff`),
    enabled: id != null && id > 0,
  })
}

export function useAssignees() {
  return useQuery<{ assignees: Assignee[] }>({
    queryKey: ['approval-assignees'],
    queryFn: async () =>
      apiClient.get<{ assignees: Assignee[] }>(`/approvals/assignees`),
  })
}

export function usePendingApprovalCount() {
  return useQuery<{ count: number }>({
    queryKey: ['approval-pending-count'],
    queryFn: async () =>
      apiClient.get<{ count: number }>(`/approvals/pending-count`),
    refetchInterval: 30000,
  })
}

export function useCreateApproval() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async (input: CreateApprovalInput) => {
      return apiClient.post<{ approval: ApprovalRequest }>(
        '/approvals/',
        input
      )
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['approval-list'] })
      queryClient.invalidateQueries({ queryKey: ['approval-pending-count'] })
    },
  })
}

export function useApproveApproval() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async ({
      id,
      input,
    }: {
      id: number
      input: ApproveInput
    }) => {
      return apiClient.post(`/approvals/${id}/approve`, input)
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['approval-list'] })
      queryClient.invalidateQueries({ queryKey: ['approval-detail'] })
      queryClient.invalidateQueries({ queryKey: ['approval-pending-count'] })
    },
  })
}

export function useRejectApproval() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async ({
      id,
      reason,
    }: {
      id: number
      reason: string
    }) => {
      return apiClient.post(`/approvals/${id}/reject`, { reason })
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['approval-list'] })
      queryClient.invalidateQueries({ queryKey: ['approval-detail'] })
      queryClient.invalidateQueries({ queryKey: ['approval-pending-count'] })
    },
  })
}

export function useCancelApproval() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async (id: number) => {
      return apiClient.post(`/approvals/${id}/cancel`)
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['approval-list'] })
      queryClient.invalidateQueries({ queryKey: ['approval-detail'] })
      queryClient.invalidateQueries({ queryKey: ['approval-pending-count'] })
    },
  })
}

export function useForceExecuteApproval() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async (id: number) => {
      return apiClient.post(`/approvals/${id}/force-execute`)
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['approval-list'] })
      queryClient.invalidateQueries({ queryKey: ['approval-detail'] })
    },
  })
}

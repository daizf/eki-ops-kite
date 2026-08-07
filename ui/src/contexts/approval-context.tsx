import { useEffect, useState, type ReactNode } from 'react'

import { setApprovalErrorCallback } from '@/lib/api-client'

import { ApprovalRequestDialog } from '../components/approval-request-dialog'

interface ApprovalInfo {
  cluster: string
  namespace: string
  resource: string
  name: string
  verb: string
  method: string
  url: string
  [key: string]: unknown
}

interface PendingApprovalRequest {
  info: ApprovalInfo
  body?: unknown
}

export function ApprovalProvider({ children }: { children: ReactNode }) {
  const [pending, setPending] = useState<PendingApprovalRequest | null>(null)

  useEffect(() => {
    setApprovalErrorCallback((info, body) => {
      setPending({ info: info as ApprovalInfo, body })
    })
    return () => setApprovalErrorCallback(null)
  }, [])

  return (
    <>
      {children}
      {pending && (
        <ApprovalRequestDialog
          info={pending.info}
          body={pending.body}
          onClose={() => setPending(null)}
        />
      )}
    </>
  )
}

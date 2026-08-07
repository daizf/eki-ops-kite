import type { ComponentType, ReactNode } from 'react'
import type { TFunction } from 'i18next'

import { APIKeyManagement } from './apikey-management'
import { ApprovalManagement } from './approval-management'
import { AuditLog } from './audit-log'
import { AuthenticationManagement } from './authentication-management'
import { ClusterManagement } from './cluster-management'
import { GeneralManagement } from './general-management'
import { MyApprovals } from './my-approvals'
import { PoolManagement } from './pool-management'
import { RBACManagement } from './rbac-management'
import { TemplateManagement } from './template-management'
import { UserManagement } from './user-management'

interface SectionUser {
  isAdmin(): boolean
  isApprover(): boolean
}

export interface SettingsSectionDefinition {
  value: string
  labelKey: string
  defaultLabel: string
  render: () => ReactNode
  isVisible?: (user: SectionUser | null) => boolean
}

function createSettingsSectionDefinition(
  value: string,
  labelKey: string,
  defaultLabel: string,
  Component: ComponentType,
  isVisible?: (user: SectionUser | null) => boolean
): SettingsSectionDefinition {
  return {
    value,
    labelKey,
    defaultLabel,
    render: () => <Component />,
    isVisible,
  }
}

const adminOnly = (user: SectionUser | null) => user?.isAdmin() ?? false

export const settingsSectionRegistry: SettingsSectionDefinition[] = [
  createSettingsSectionDefinition(
    'general',
    'settings.tabs.general',
    'General',
    GeneralManagement,
    adminOnly
  ),
  createSettingsSectionDefinition(
    'clusters',
    'settings.tabs.clusters',
    'Cluster',
    ClusterManagement,
    adminOnly
  ),
  createSettingsSectionDefinition(
    'pools',
    'settings.tabs.pools',
    'Pool',
    PoolManagement,
    adminOnly
  ),
  createSettingsSectionDefinition(
    'oauth',
    'settings.tabs.oauth',
    'Authentication',
    AuthenticationManagement,
    adminOnly
  ),
  createSettingsSectionDefinition(
    'rbac',
    'settings.tabs.rbac',
    'RBAC',
    RBACManagement,
    adminOnly
  ),
  createSettingsSectionDefinition(
    'users',
    'settings.tabs.users',
    'User',
    UserManagement,
    adminOnly
  ),
  createSettingsSectionDefinition(
    'apikeys',
    'settings.tabs.apikeys',
    'API Keys',
    APIKeyManagement,
    adminOnly
  ),
  createSettingsSectionDefinition(
    'templates',
    'settings.tabs.templates',
    'Templates',
    TemplateManagement,
    adminOnly
  ),
  createSettingsSectionDefinition(
    'audit',
    'settings.tabs.audit',
    'Audit',
    AuditLog,
    adminOnly
  ),
  createSettingsSectionDefinition(
    'my-approvals',
    'settings.tabs.myApprovals',
    'My Approvals',
    MyApprovals,
    () => true
  ),
  createSettingsSectionDefinition(
    'approvals',
    'settings.tabs.approvals',
    'Approval',
    ApprovalManagement,
    (user) => !!user?.isAdmin() || !!user?.isApprover()
  ),
]

export function createSettingsTabs(t: TFunction, user?: SectionUser | null) {
  return settingsSectionRegistry
    .filter((section) => !section.isVisible || section.isVisible(user ?? null))
    .map((section) => ({
      value: section.value,
      label: t(section.labelKey, section.defaultLabel),
      content: section.render(),
    }))
}

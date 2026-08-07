import { useTranslation } from 'react-i18next'

import { useAuth } from '@/contexts/auth-context'
import { usePageTitle } from '@/hooks/use-page-title'
import { ResponsiveTabs } from '@/components/ui/responsive-tabs'
import { createSettingsTabs } from '@/components/settings/settings-sections'

export function SettingsPage() {
  const { t } = useTranslation()
  const { user } = useAuth()
  const tabs = createSettingsTabs(t, user)

  usePageTitle('Settings')

  return (
    <div className="space-y-2">
      <div className="mb-4">
        <div className="flex items-center gap-3 mb-2">
          <h1 className="text-3xl">{t('settings.title', 'Settings')}</h1>
        </div>
      </div>

      <ResponsiveTabs tabs={tabs} />
    </div>
  )
}

'use client'

import { useTranslations } from 'next-intl'
import type { ProxmoxWidgetConfig } from '@/types'
import type { WidgetFormProps } from '@/components/widgets/registry'
import { Toggle } from '@/components/ui/Toggle'

// Personal fork (docs/PERSONAL.md): what the Proxmox widget lists
export default function ProxmoxForm({
  config,
  onChange,
  disabled,
}: WidgetFormProps<ProxmoxWidgetConfig>) {
  const t = useTranslations('widgets.proxmox.form')
  return (
    <div className="space-y-4">
      <Toggle
        id="proxmox-hide-stopped"
        enabled={config.hide_stopped}
        onChange={(hide_stopped) => onChange({ ...config, hide_stopped })}
        label={t('hideStopped')}
        description={t('hideStoppedHint')}
        disabled={disabled}
      />
      <Toggle
        id="proxmox-storage"
        enabled={!config.hide_storage}
        onChange={(show) => onChange({ ...config, hide_storage: !show })}
        label={t('showStorage')}
        description={t('showStorageHint')}
        disabled={disabled}
      />
      <p className="text-text-muted text-xs">{t('hint')}</p>
    </div>
  )
}

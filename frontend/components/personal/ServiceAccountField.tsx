'use client'

import { useTranslations } from 'next-intl'
import { getPersonalData, saveAccounts, usePersonalData } from '@/lib/personal'
import { assignAccount } from '@/lib/login-accounts'
import { inputClass, labelClass } from '@/components/widgets/forms/fieldStyles'

interface ServiceAccountFieldProps {
  // The service being edited; none while a new one is being created
  serviceId?: string
  // What was chosen in this form: an account ID, '' for none, or null while
  // nothing was touched (then the account the service has is shown)
  choice: string | null
  onChoice: (accountId: string) => void
  disabled?: boolean
}

// Saves the account chosen for a service, once the service itself is saved.
// Nothing to do when the field was not touched or says what is already so.
export async function saveServiceAccount(serviceId: string, choice: string | null) {
  if (choice === null) return true
  const { accounts } = getPersonalData()
  if ((accounts.services[serviceId] ?? '') === choice) return true
  return saveAccounts(assignAccount(accounts, [serviceId], choice))
}

// Personal fork (docs/PERSONAL.md): in the form of a service, which of the
// accounts the user has registered it is signed in to with. The list is the
// one kept in edit mode → Dashboard → Sign-in accounts.
export default function ServiceAccountField({
  serviceId,
  choice,
  onChoice,
  disabled,
}: ServiceAccountFieldProps) {
  const t = useTranslations('personal.accounts.field')
  const { accounts } = usePersonalData()
  const value = choice ?? (serviceId ? (accounts.services[serviceId] ?? '') : '')
  return (
    <div>
      <label htmlFor="service-login-account" className={labelClass}>
        {t('label')}
      </label>
      {accounts.accounts.length > 0 ? (
        <select
          id="service-login-account"
          value={value}
          disabled={disabled}
          onChange={(e) => onChoice(e.target.value)}
          className={inputClass}
        >
          <option value="">{t('none')}</option>
          {accounts.accounts.map((account) => (
            <option key={account.id} value={account.id}>
              {account.email}
            </option>
          ))}
        </select>
      ) : (
        <p className="text-text-muted text-sm">{t('empty')}</p>
      )}
      <p className="text-text-muted mt-1 text-xs">{t('hint')}</p>
    </div>
  )
}

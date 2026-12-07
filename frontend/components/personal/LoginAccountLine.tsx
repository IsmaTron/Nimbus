'use client'

import { useEffect, useRef, useState, type MouseEvent } from 'react'
import { useTranslations } from 'next-intl'
import { CheckIcon, ClipboardDocumentIcon } from '@heroicons/react/24/outline'
import { usePersonalData } from '@/lib/personal'
import { accountOf, type LoginAccount } from '@/lib/login-accounts'

// The account a service is signed in to with, if the user has said so
export function useLoginAccount(serviceId: string): LoginAccount | undefined {
  const { accounts } = usePersonalData()
  return accountOf(accounts, serviceId)
}

interface LoginAccountLineProps {
  account: LoginAccount
  // box: a frame with the email and, at its end, the button that copies it.
  // icon: the button alone, for the tiles with no room for a line of text
  // (chips, pills); the email is its tooltip.
  variant?: 'box' | 'icon'
  // The word "Copy" beside the icon, where the tile is wide enough
  labelled?: boolean
  // Shown, but nothing to press: in edit mode a click on the tile is for
  // moving it or changing its size. The button alone is not shown at all.
  inert?: boolean
  className?: string
}

const COPIED_MS = 1500

// Personal fork (docs/PERSONAL.md): the email the user signs in to a
// service with, on its tile, with a button to copy it. It sits inside the
// link of the tile, so copying must not also open the service.
export default function LoginAccountLine({
  account,
  variant = 'box',
  labelled = false,
  inert = false,
  className = '',
}: LoginAccountLineProps) {
  const t = useTranslations('personal.accounts')
  const [result, setResult] = useState<'copied' | 'failed' | null>(null)
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  useEffect(() => () => clearTimeout(timer.current), [])

  const copy = async (event: MouseEvent) => {
    event.preventDefault()
    event.stopPropagation()
    let copied = true
    try {
      await navigator.clipboard.writeText(account.email)
    } catch {
      // No clipboard: an http page, or the browser said no
      copied = false
    }
    setResult(copied ? 'copied' : 'failed')
    clearTimeout(timer.current)
    timer.current = setTimeout(() => setResult(null), COPIED_MS)
  }

  const icon =
    result === 'copied' ? (
      <CheckIcon className="text-success h-3.5 w-3.5 shrink-0" aria-hidden="true" />
    ) : (
      <ClipboardDocumentIcon className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
    )
  const said = result === 'copied' ? t('copied') : result === 'failed' ? t('copyFailed') : null

  if (variant === 'icon') {
    if (inert) return null
    // Placed in a corner by whoever shows it, or in the flow of the tile:
    // either way the dot of the account hangs from its own corner
    const position = className.includes('absolute') ? '' : 'relative'
    return (
      <button
        type="button"
        onClick={copy}
        title={said ?? account.email}
        aria-label={t('copy', { email: account.email })}
        data-account-copy="icon"
        className={`border-card-border text-text-muted hover:text-text-primary hover:border-text-muted inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-md border transition-colors ${position} ${className}`}
      >
        {icon}
        {/* Which account it is, at a glance */}
        <span
          className="absolute -top-0.5 -right-0.5 h-1.5 w-1.5 rounded-full"
          style={{ backgroundColor: account.color }}
          aria-hidden="true"
        />
        <span className="sr-only" aria-live="polite">
          {said}
        </span>
      </button>
    )
  }

  // As wide as its place lets it: whoever shows it beside other things gives it a limit
  const frame = `border-card-border bg-background/40 flex min-w-0 items-stretch overflow-hidden rounded-md border text-left text-xs ${className}`
  const inside = (
    <>
      <span className="flex min-w-0 flex-1 items-center gap-1.5 px-2 py-1">
        <span
          className="h-2 w-2 shrink-0 rounded-full"
          style={{ backgroundColor: account.color }}
          aria-hidden="true"
        />
        <span className="min-w-0 flex-1 truncate" aria-live={inert ? undefined : 'polite'}>
          {said ?? account.email}
        </span>
      </span>
      <span className="border-card-border text-text-muted flex shrink-0 items-center gap-1 border-l px-1.5">
        {icon}
        {labelled && <span>{t('copyShort')}</span>}
      </span>
    </>
  )
  if (inert) {
    return (
      <span
        className={`text-text-secondary ${frame}`}
        title={account.email}
        data-account-copy="box"
      >
        {inside}
      </span>
    )
  }
  return (
    <button
      type="button"
      onClick={copy}
      title={account.email}
      aria-label={t('copy', { email: account.email })}
      data-account-copy="box"
      className={`text-text-secondary hover:text-text-primary hover:border-text-muted transition-colors ${frame}`}
    >
      {inside}
    </button>
  )
}

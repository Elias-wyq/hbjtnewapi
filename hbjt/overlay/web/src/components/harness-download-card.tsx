/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { INSTITUTE_NAME } from '@/lib/constants'
import { gatewayURL } from '@/lib/gateway-path'
import { cn } from '@/lib/utils'

export function HarnessDownloadCard(props: { className?: string }) {
  const { t } = useTranslation()

  return (
    <Button
      role='link'
      variant='outline'
      render={<a href='https://ai.hbkjfz.com/harness' />}
      className={cn(
        'group mt-6 h-auto w-full max-w-xl justify-start gap-3 rounded-2xl border-transparent bg-[#fff1dc] px-4 py-4 text-left whitespace-normal hover:bg-[#ffe8c4] sm:gap-4 sm:px-5 dark:bg-amber-950/35 dark:hover:bg-amber-950/50',
        props.className
      )}
    >
      <span className='flex size-14 shrink-0 items-center justify-center rounded-2xl bg-amber-100/80 sm:size-16 dark:bg-amber-900/40'>
        <img
          src={gatewayURL('/mianwo-normal.png')}
          alt=''
          width={56}
          height={56}
          className='size-12 object-contain sm:size-14'
        />
      </span>
      <span className='flex min-w-0 flex-1 flex-col gap-1.5'>
        <span className='text-sm leading-snug font-semibold text-amber-950 sm:text-base dark:text-amber-100'>
          {t('Download Mianwo AI')}
        </span>
        <span className='text-muted-foreground text-sm font-normal'>
          {t('Visit the official download website')} · Windows · macOS
        </span>
        <span className='text-muted-foreground flex items-start gap-1.5 text-xs leading-relaxed font-normal sm:text-sm'>
          <img
            src={gatewayURL('/hbjt-symbol.svg')}
            alt=''
            width={16}
            height={16}
            className='mt-0.5 size-4 shrink-0 object-contain'
          />
          <span>{t(INSTITUTE_NAME)}</span>
        </span>
      </span>
      <span
        aria-hidden='true'
        className='flex size-9 shrink-0 items-center justify-center rounded-2xl bg-amber-200 text-xl text-amber-900 transition-transform group-hover:translate-x-0.5 sm:size-11 sm:text-2xl dark:bg-amber-800/60 dark:text-amber-100'
      >
        ↗
      </span>
    </Button>
  )
}

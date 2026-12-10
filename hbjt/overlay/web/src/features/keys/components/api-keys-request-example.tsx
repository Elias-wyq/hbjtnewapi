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
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { RequestPreview } from '@/components/first-api-request-card'
import { useStatus } from '@/hooks/use-status'
import { getUserModels } from '@/lib/api'
import {
  normalizeEndpoint,
  getPreferredKey,
  formatDisplayKey,
} from '@/lib/first-api-request'
import { requireServerSuccess } from '@/lib/server-error-message'

import { getApiKeys } from '../api'
import { useApiKeys } from './api-keys-provider'

export function ApiKeysRequestExample() {
  const { t } = useTranslation()
  const { status } = useStatus()
  const { refreshTrigger } = useApiKeys()
  const keysQuery = useQuery({
    queryKey: ['keys', 'first-request', refreshTrigger],
    queryFn: async () => {
      const result = requireServerSuccess(await getApiKeys({ p: 1, size: 10 }))
      return result.data?.items ?? []
    },
    staleTime: 60 * 1000,
  })
  const modelsQuery = useQuery({
    queryKey: ['dashboard', 'overview', 'user-models'],
    queryFn: async () => {
      const result = requireServerSuccess(await getUserModels())
      return result.data ?? []
    },
    staleTime: 5 * 60 * 1000,
  })
  const preferredKey = getPreferredKey(
    (keysQuery.data ?? []).filter((key) => key.status === 1)
  )
  const apiInfo = status?.api_info as { url?: string }[] | undefined
  const source =
    status?.api_info_enabled === false ? undefined : apiInfo?.[0]?.url

  return (
    <RequestPreview
      example={{
        endpoint: normalizeEndpoint(source),
        model: modelsQuery.data?.[0] ?? 'MODEL_NAME',
        keyName: preferredKey?.name ?? t('No API key yet'),
        keyId: preferredKey?.id,
        displayKey: preferredKey
          ? formatDisplayKey(`sk-${preferredKey.key}`)
          : 'sk-...',
        ready: Boolean(preferredKey?.id && modelsQuery.data?.length),
      }}
      signals={[]}
    />
  )
}

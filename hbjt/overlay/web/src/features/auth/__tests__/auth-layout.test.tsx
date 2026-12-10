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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { createMemoryHistory, createRootRoute, createRouter, RouterProvider } from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, test } from 'vitest'

import { useSystemConfigStore } from '@/stores/system-config-store'
import { AuthLayout } from '../auth-layout'

let client: QueryClient
beforeEach(() => {
  client = new QueryClient()
  useSystemConfigStore.setState(useSystemConfigStore.getInitialState(), true)
  useSystemConfigStore.getState().setLoading(false)
})
afterEach(() => {
  client.clear()
  useSystemConfigStore.setState(useSystemConfigStore.getInitialState(), true)
  localStorage.clear()
})

test('keeps a long institute name contained and preserves the form and home link', async () => {
  const name = '湖北交投科技智慧交通研究院科研应用统一管理平台'
  useSystemConfigStore.getState().setConfig({ systemName: name })
  const root = createRootRoute({ component: () => <AuthLayout><label htmlFor='account'>Account</label><input id='account' /></AuthLayout> })
  const router = createRouter({ routeTree: root, history: createMemoryHistory({ initialEntries: ['/'] }) })
  await router.load()
  render(<QueryClientProvider client={client}><RouterProvider router={router} /></QueryClientProvider>)
  expect(await screen.findByRole('heading', { name })).toHaveClass('truncate')
  expect(screen.getByRole('link')).toHaveAttribute('href', '/')
  expect(screen.getByRole('textbox', { name: 'Account' })).toBeVisible()
  expect(screen.getByRole('img', { name: 'Logo' })).toHaveClass('object-contain')
})

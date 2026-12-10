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
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import { afterEach, describe, expect, test } from 'vitest'

import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { Hero } from '../sections/hero'
import { Stats } from '../sections/stats'

const clients: QueryClient[] = []
afterEach(() => {
  clients.splice(0).forEach((client) => client.clear())
})

describe('transport platform home', () => {
  test.each([
    [true, true],
    [true, false],
    [false, true],
    [false, false],
  ])(
    'preserves primary navigation for authenticated=%s and docs=%s',
    async (isAuthenticated, docsEnabled) => {
      const client = new QueryClient({
        defaultOptions: { queries: { retry: false } },
      })
      clients.push(client)
      client.setQueryData(STATUS_QUERY_KEY, {
        docs_link: 'https://example.com/docs',
        HeaderNavModules: JSON.stringify({ docs: docsEnabled }),
      })
      const root = createRootRoute({
        component: () => <Hero isAuthenticated={isAuthenticated} />,
      })
      const router = createRouter({
        routeTree: root,
        history: createMemoryHistory({ initialEntries: ['/'] }),
      })
      await router.load()
      render(
        <QueryClientProvider client={client}>
          <RouterProvider router={router} />
        </QueryClientProvider>
      )
      const primary = await screen.findByRole('button', {
        name: isAuthenticated ? 'Go to Dashboard' : 'Get Started',
      })
      expect(primary).toHaveAttribute(
        'href',
        isAuthenticated ? '/dashboard' : '/sign-in'
      )
      if (docsEnabled) {
        expect(screen.getByRole('button', { name: 'Docs' })).toHaveAttribute(
          'href',
          'https://example.com/docs'
        )
      } else {
        expect(
          screen.queryByRole('button', { name: 'Docs' })
        ).not.toBeInTheDocument()
      }
      if (!isAuthenticated) {
        expect(
          screen.getByRole('button', { name: 'View Pricing' })
        ).toHaveAttribute('href', '/pricing')
      }
      expect(
        screen.getByRole('img', {
          name: 'Illustration of a connected transportation network',
        })
      ).toHaveClass('w-full', 'object-contain')
    }
  )

  test('shows actual platform capabilities with responsive columns instead of deployment statistics', () => {
    render(<Stats />)
    expect(
      screen.getByRole('region', { name: 'Platform Capabilities' })
    ).toBeVisible()
    expect(screen.getAllByRole('heading', { level: 2 })).toHaveLength(4)
    expect(
      screen.getByRole('heading', { name: 'Unified Access' })
    ).toBeVisible()
    expect(
      screen.getByRole('heading', { name: 'Access Governance' })
    ).toBeVisible()
    const grid = screen
      .getByRole('heading', { name: 'Unified Access' })
      .closest('.grid')
    expect(grid).toHaveClass('grid-cols-1', 'sm:grid-cols-2', 'lg:grid-cols-4')
  })
})

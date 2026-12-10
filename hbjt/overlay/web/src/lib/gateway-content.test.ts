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

import { afterEach, beforeEach, expect, test, vi } from 'vitest'

beforeEach(() => {
  window.history.replaceState(null, '', '/gateway/dashboard')
  vi.resetModules()
})

afterEach(() => {
  window.history.replaceState(null, '', '/')
  vi.resetModules()
})

test('prefixes platform links once and preserves external links and anchors', async () => {
  const { gatewayLinkURL } = await import('./gateway-path')
  expect(gatewayLinkURL('/gateway?tab=1')).toBe('/gateway?tab=1')
  expect(gatewayLinkURL('/user-agreement')).toBe('/gateway/user-agreement')
  expect(gatewayLinkURL('/privacy-policy?lang=zh#terms')).toBe(
    '/gateway/privacy-policy?lang=zh#terms'
  )
  expect(gatewayLinkURL('/gateway/privacy-policy')).toBe(
    '/gateway/privacy-policy'
  )
  const origin = window.location.origin
  expect(gatewayLinkURL(origin + '/wallet?paid=1')).toBe(
    origin + '/gateway/wallet?paid=1'
  )
  expect(gatewayLinkURL('https://external.example/login')).toBe(
    'https://external.example/login'
  )
  expect(gatewayLinkURL('#terms')).toBe('#terms')
  expect(gatewayLinkURL('mailto:test@example.com')).toBe(
    'mailto:test@example.com'
  )
})

test('rewrites custom HTML links and assets while preserving markup and external destinations', async () => {
  const { rewriteGatewayContent } = await import('./gateway-content')
  const html = rewriteGatewayContent(
    '<a href="/keys?q=1#key">Keys</a><img src="/logo.png"><a href="https://example.com/docs">Docs</a><form action="/api/submit"></form>'
  )
  const template = document.createElement('template')
  template.innerHTML = html
  expect(template.content.querySelector('a')?.getAttribute('href')).toBe(
    '/gateway/keys?q=1#key'
  )
  expect(template.content.querySelector('img')?.getAttribute('src')).toBe(
    '/gateway/logo.png'
  )
  expect(template.content.querySelectorAll('a')[1].getAttribute('href')).toBe(
    'https://example.com/docs'
  )
  expect(template.content.querySelector('form')?.getAttribute('action')).toBe(
    '/gateway/api/submit'
  )
})

test('preserves root deployments', async () => {
  window.history.replaceState(null, '', '/')
  const { gatewayLinkURL } = await import('./gateway-path')
  expect(gatewayLinkURL('/keys')).toBe('/keys')
})

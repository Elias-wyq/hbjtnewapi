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

const gatewayPath = '/gateway'
const pathname =
  (globalThis as { location?: { pathname: string } }).location?.pathname ?? ''

export const gatewayBasePath =
  pathname === gatewayPath || pathname.startsWith(gatewayPath + '/')
    ? gatewayPath
    : ''

export const gatewayHeaders: Record<string, string> = gatewayBasePath
  ? { 'X-NewAPI-Base-Path': gatewayBasePath }
  : {}

export function gatewayURL(path: string): string {
  if (
    !path.startsWith('/') ||
    path.startsWith('//') ||
    path === gatewayPath ||
    path.startsWith(gatewayPath + '?') ||
    path.startsWith(gatewayPath + '#') ||
    path.startsWith(gatewayPath + '/')
  ) {
    return path
  }
  return gatewayBasePath + path
}

// Resolve links authored inside the platform while keeping external destinations.
export function gatewayLinkURL(value: string): string {
  if (!gatewayBasePath) return value
  if (value.startsWith('/') && !value.startsWith('//')) return gatewayURL(value)
  const origin = (globalThis as { location?: { origin: string } }).location
    ?.origin
  if (!origin || !/^(https?:|\/\/)/i.test(value)) return value
  try {
    const url = new URL(value, origin)
    if (url.origin === origin && !url.username && !url.password) {
      return url.origin + gatewayURL(url.pathname) + url.search + url.hash
    }
  } catch {
    return value
  }
  return value
}

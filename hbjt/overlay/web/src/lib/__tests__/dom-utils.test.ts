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
import { afterEach, beforeEach, describe, expect, test } from 'vitest'

import { DEFAULT_DOCUMENT_TITLE, DEFAULT_SYSTEM_NAME } from '@/lib/constants'
import { applyDocumentTitle } from '@/lib/dom-utils'

let originalHead: string
beforeEach(() => {
  originalHead = document.head.innerHTML
  document.head.innerHTML = '<title>New API</title><meta name="title" content="New API">'
})
afterEach(() => {
  document.head.innerHTML = originalHead
})

describe('document branding', () => {
  test.each([undefined, null, '', '  ', 'New API', ' New API ', DEFAULT_SYSTEM_NAME, 123])(
    'uses the institute title when cached or server branding is empty, default or invalid: %j',
    (name) => {
      applyDocumentTitle(name)
      expect(document.title).toBe(DEFAULT_DOCUMENT_TITLE)
      expect(document.querySelector('meta[name="title"]')).toHaveAttribute('content', DEFAULT_DOCUMENT_TITLE)
    }
  )

  test('keeps administrator titles when fresh server data follows cached default branding', () => {
    applyDocumentTitle('New API')
    applyDocumentTitle('交通科研应用平台')
    expect(document.title).toBe('交通科研应用平台')
    expect(document.querySelector('meta[name="title"]')).toHaveAttribute('content', '交通科研应用平台')
  })

  test('updates the browser title when the metadata element is absent', () => {
    document.querySelector('meta[name="title"]')?.remove()
    applyDocumentTitle('交通科研应用平台')
    expect(document.title).toBe('交通科研应用平台')
  })
})

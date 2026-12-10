import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18n from 'i18next'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { ModelCapabilitiesPanel } from '../components/model-capabilities-panel'
import type { CapabilityRecord } from '../lib/model-capability-form'

let client: QueryClient
const record: CapabilityRecord = {
  model_name: 'public-alias',
  values: {
    display_name: 'Display name',
    context_length: 32768,
    max_output_tokens: 4096,
    input_modalities: ['text'],
    output_modalities: ['text'],
    capabilities: null,
    reasoning_effort: {
      supported: true,
      levels: ['low'],
      mappings: { off: null, low: 'low' },
    },
  },
  updated_at: 1,
}

beforeEach(async () => {
  await i18n.init({
    lng: 'en',
    fallbackLng: 'en',
    resources: { en: { translation: {} } },
  })
  client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: record },
  })
})
afterEach(() => {
  cleanup()
  client.clear()
  vi.restoreAllMocks()
})

async function renderCapabilities() {
  render(
    <QueryClientProvider client={client}>
      <ModelCapabilitiesPanel
        modelName='public-alias'
        onDirtyChange={vi.fn()}
        onPendingChange={vi.fn()}
      />
    </QueryClientProvider>
  )
  return screen.findByDisplayValue('Display name')
}

it('saves a display name while preserving the request alias and original effort configuration', async () => {
  const user = userEvent.setup()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true, data: record } })
  const name = await renderCapabilities()
  await user.clear(name)
  await user.type(name, 'Group model')
  await user.click(screen.getByRole('button', { name: 'Save' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      '/api/models/capabilities',
      {
        model_name: 'public-alias',
        values: { ...record.values, display_name: 'Group model' },
      },
      expect.any(Object)
    )
  )
})

it('shows paired effort and parameter controls with a disabled null off parameter', async () => {
  await renderCapabilities()
  const off = screen.getByRole('group', { name: 'Reasoning row 1' })
  expect(
    within(off).getByRole('combobox', { name: 'Reasoning level 1' })
  ).toHaveTextContent('off')
  expect(
    within(off).getByRole('textbox', { name: 'API parameter value 1' })
  ).toBeDisabled()
  expect(within(off).getByPlaceholderText('Turn off thinking')).toHaveValue('')
  expect(
    screen.getByRole('textbox', { name: 'API parameter value 2' })
  ).toHaveValue('low')
})

it('rejects an empty parameter before sending configuration', async () => {
  const user = userEvent.setup()
  const put = vi.spyOn(api, 'put')
  await renderCapabilities()
  await user.clear(
    screen.getByRole('textbox', { name: 'API parameter value 2' })
  )
  await user.click(screen.getByRole('button', { name: 'Save' }))
  expect(
    await screen.findByText('Enter an accepted parameter value')
  ).toBeVisible()
  expect(put).not.toHaveBeenCalled()
})

it('restores automatic defaults only after the restored form is saved', async () => {
  const user = userEvent.setup()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true, data: record } })
  await renderCapabilities()
  await user.click(
    screen.getByRole('button', { name: 'Restore model defaults' })
  )
  expect(put).not.toHaveBeenCalled()
  await user.click(screen.getByRole('button', { name: 'Save' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      '/api/models/capabilities',
      {
        model_name: 'public-alias',
        values: {
          display_name: '',
          context_length: null,
          max_output_tokens: null,
          input_modalities: null,
          output_modalities: null,
          capabilities: null,
          reasoning_effort: { supported: null, levels: null, mappings: null },
        },
      },
      expect.any(Object)
    )
  )
})

it('retains edited fields and displays a failed save response', async () => {
  const user = userEvent.setup()
  vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: false, message: 'Save denied' },
  })
  const name = await renderCapabilities()
  await user.clear(name)
  await user.type(name, 'Unsaved name')
  await user.click(screen.getByRole('button', { name: 'Save' }))
  expect(await screen.findByText('Save denied')).toBeVisible()
  expect(name).toHaveValue('Unsaved name')
})

it('adds an effort row and saves the selected level and its editable parameter', async () => {
  const user = userEvent.setup()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true, data: record } })
  await renderCapabilities()
  await user.click(screen.getByRole('button', { name: 'Add effort tier' }))
  await user.click(screen.getByRole('combobox', { name: 'Reasoning level 3' }))
  await user.click(screen.getByRole('option', { name: 'high' }))
  const value = screen.getByRole('textbox', { name: 'API parameter value 3' })
  expect(value).toHaveValue('high')
  await user.clear(value)
  await user.type(value, 'high_budget')
  await user.click(screen.getByRole('button', { name: 'Save' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      '/api/models/capabilities',
      expect.objectContaining({
        values: expect.objectContaining({
          reasoning_effort: {
            supported: true,
            levels: ['off', 'low', 'high'],
            mappings: { off: null, low: 'low', high: 'high_budget' },
          },
        }),
      }),
      expect.any(Object)
    )
  )
})

it('removes the selected row and its parameter mapping together', async () => {
  const user = userEvent.setup()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true, data: record } })
  await renderCapabilities()
  await user.click(
    screen.getByRole('button', { name: 'Remove reasoning level 1' })
  )
  expect(
    screen.getByRole('textbox', { name: 'API parameter value 1' })
  ).toHaveValue('low')
  await user.click(screen.getByRole('button', { name: 'Save' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      '/api/models/capabilities',
      expect.objectContaining({
        values: expect.objectContaining({
          reasoning_effort: {
            supported: true,
            levels: ['low'],
            mappings: { low: 'low' },
          },
        }),
      }),
      expect.any(Object)
    )
  )
})

it('keeps custom accepted values while adding another effort row', async () => {
  const user = userEvent.setup()
  vi.mocked(api.get).mockResolvedValue({
    data: {
      success: true,
      data: {
        ...record,
        values: {
          ...record.values,
          reasoning_effort: {
            supported: true,
            levels: ['low'],
            mappings: { low: 'budget-low' },
          },
        },
      },
    },
  })
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true, data: record } })
  await renderCapabilities()
  await user.click(screen.getByRole('button', { name: 'Add effort tier' }))
  await user.click(screen.getByRole('combobox', { name: 'Reasoning level 2' }))
  await user.click(screen.getByRole('option', { name: 'medium' }))
  expect(
    screen.getByRole('textbox', { name: 'API parameter value 1' })
  ).toHaveValue('budget-low')
  await user.click(screen.getByRole('button', { name: 'Save' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      '/api/models/capabilities',
      expect.objectContaining({
        values: expect.objectContaining({
          reasoning_effort: {
            supported: true,
            levels: ['low', 'medium'],
            mappings: { low: 'budget-low', medium: 'medium' },
          },
        }),
      }),
      expect.any(Object)
    )
  )
})

it('adds the off row with a null parameter and no text input requirement', async () => {
  const user = userEvent.setup()
  vi.mocked(api.get).mockResolvedValue({
    data: {
      success: true,
      data: {
        ...record,
        values: {
          ...record.values,
          reasoning_effort: { supported: true, levels: null, mappings: null },
        },
      },
    },
  })
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true, data: record } })
  await renderCapabilities()
  await user.click(screen.getByRole('button', { name: 'Add effort tier' }))
  await user.click(screen.getByRole('combobox', { name: 'Reasoning level 1' }))
  await user.click(screen.getByRole('option', { name: 'off' }))
  expect(
    screen.getByRole('textbox', { name: 'API parameter value 1' })
  ).toBeDisabled()
  await user.click(screen.getByRole('button', { name: 'Save' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      '/api/models/capabilities',
      expect.objectContaining({
        values: expect.objectContaining({
          reasoning_effort: {
            supported: true,
            levels: ['off'],
            mappings: { off: null },
          },
        }),
      }),
      expect.any(Object)
    )
  )
})

it('prevents a second row from selecting an already configured level', async () => {
  const user = userEvent.setup()
  await renderCapabilities()
  await user.click(screen.getByRole('button', { name: 'Add effort tier' }))
  await user.click(screen.getByRole('combobox', { name: 'Reasoning level 3' }))
  expect(screen.getByRole('option', { name: 'low' })).toHaveAttribute(
    'aria-disabled',
    'true'
  )
  expect(screen.getByRole('option', { name: 'off' })).toHaveAttribute(
    'aria-disabled',
    'true'
  )
  expect(screen.getByRole('option', { name: 'medium' })).not.toHaveAttribute(
    'aria-disabled',
    'true'
  )
})

it('keeps draft rows when the support switch is turned off and back on', async () => {
  const user = userEvent.setup()
  await renderCapabilities()
  const value = screen.getByRole('textbox', { name: 'API parameter value 2' })
  await user.clear(value)
  await user.type(value, 'budget-low')
  const toggle = screen.getByRole('switch', {
    name: 'Reasoning effort',
  })
  await user.click(toggle)
  expect(
    screen.queryByRole('textbox', { name: 'API parameter value 2' })
  ).not.toBeInTheDocument()
  await user.click(toggle)
  expect(
    screen.getByRole('textbox', { name: 'API parameter value 2' })
  ).toHaveValue('budget-low')
})

it('saves explicit unsupported reasoning after turning the switch off', async () => {
  const user = userEvent.setup()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true, data: record } })
  await renderCapabilities()
  await user.click(screen.getByRole('switch', { name: 'Reasoning effort' }))
  await user.click(screen.getByRole('button', { name: 'Save' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      '/api/models/capabilities',
      expect.objectContaining({
        values: expect.objectContaining({
          reasoning_effort: { supported: false, levels: null, mappings: null },
        }),
      }),
      expect.any(Object)
    )
  )
})

it('preserves unknown support when saving unrelated settings with the switch untouched', async () => {
  const user = userEvent.setup()
  vi.mocked(api.get).mockResolvedValue({
    data: {
      success: true,
      data: {
        ...record,
        values: {
          ...record.values,
          reasoning_effort: { supported: null, levels: null, mappings: null },
        },
      },
    },
  })
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true, data: record } })
  const name = await renderCapabilities()
  expect(
    screen.getByRole('switch', { name: 'Reasoning effort' })
  ).not.toBeChecked()
  await user.clear(name)
  await user.type(name, 'New name')
  await user.click(screen.getByRole('button', { name: 'Save' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      '/api/models/capabilities',
      expect.objectContaining({
        values: expect.objectContaining({
          reasoning_effort: { supported: null, levels: null, mappings: null },
        }),
      }),
      expect.any(Object)
    )
  )
})

it('preserves edited parameters when the model card is collapsed and expanded', async () => {
  const user = userEvent.setup()
  await renderCapabilities()
  const value = screen.getByRole('textbox', { name: 'API parameter value 2' })
  await user.clear(value)
  await user.type(value, 'budget-low')
  await user.click(
    screen.getByRole('button', { name: 'Collapse model settings' })
  )
  expect(
    screen.getByRole('button', { name: 'Expand model settings' })
  ).toHaveAttribute('aria-expanded', 'false')
  await user.click(
    screen.getByRole('button', { name: 'Expand model settings' })
  )
  expect(
    screen.getByRole('textbox', { name: 'API parameter value 2' })
  ).toHaveValue('budget-low')
})

it('keeps advanced metadata intact when only the image checkbox is changed', async () => {
  const user = userEvent.setup()
  const initial = {
    ...record,
    values: {
      ...record.values,
      input_modalities: ['text', 'audio'],
      capabilities: ['streaming'],
    },
  }
  vi.mocked(api.get).mockResolvedValue({
    data: { success: true, data: initial },
  })
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true, data: initial } })
  await renderCapabilities()
  await user.click(screen.getByRole('checkbox', { name: 'Image' }))
  await user.click(screen.getByRole('button', { name: 'Save' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      '/api/models/capabilities',
      {
        model_name: 'public-alias',
        values: {
          ...initial.values,
          input_modalities: ['text', 'audio', 'image'],
        },
      },
      expect.any(Object)
    )
  )
})

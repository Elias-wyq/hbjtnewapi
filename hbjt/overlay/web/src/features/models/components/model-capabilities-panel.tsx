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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronDown, CircleHelp, RefreshCw, RotateCcw } from 'lucide-react'
import { useEffect, useId, useRef, useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { TagInput } from '@/components/tag-input'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { api } from '@/lib/api'
import {
  createServerError,
  getServerErrorMessage,
} from '@/lib/server-error-message'

import {
  type CapabilityDraft,
  type CapabilityRecord,
  capabilityDraft,
  capabilityValues,
  EMPTY_CAPABILITY_DRAFT,
} from '../lib/model-capability-form'
import { ReasoningEffortRows } from './reasoning-effort-rows'

const modalities = [
  { value: 'text', label: 'Text' },
  { value: 'image', label: 'Image' },
  { value: 'audio', label: 'Audio' },
  { value: 'video', label: 'Video' },
  { value: 'file', label: 'File' },
]

export function ModelCapabilitiesPanel(props: {
  modelName: string
  onDirtyChange: (dirty: boolean) => void
  onPendingChange: (pending: boolean) => void
}) {
  const { t } = useTranslation()
  const { onDirtyChange, onPendingChange } = props
  const queryClient = useQueryClient()
  const formId = useId()
  const loaded = useRef<CapabilityRecord | null>(null)
  const [expanded, setExpanded] = useState(true)
  const form = useForm<CapabilityDraft>({
    defaultValues: EMPTY_CAPABILITY_DRAFT,
  })
  const queryKey = ['model-capabilities', props.modelName]
  const query = useQuery({
    queryKey,
    refetchOnWindowFocus: false,
    queryFn: async () => {
      const response = await api.get('/api/models/capabilities', {
        params: { model_name: props.modelName },
      })
      if (!response.data.success) throw createServerError(response.data)
      return response.data.data as CapabilityRecord
    },
  })
  useEffect(() => {
    if (query.data && !loaded.current) {
      loaded.current = query.data
      form.reset(capabilityDraft(query.data.values))
    }
  }, [query.data, form])

  const save = useMutation({
    meta: { errorToast: false },
    mutationFn: async (draft: CapabilityDraft) => {
      const response = await api.put(
        '/api/models/capabilities',
        {
          model_name: props.modelName,
          values: capabilityValues(draft, loaded.current?.values),
        },
        { skipBusinessError: true, skipErrorHandler: true }
      )
      if (!response.data.success) throw createServerError(response.data)
      return response.data.data as CapabilityRecord
    },
    onSuccess: (record) => {
      loaded.current = record
      queryClient.setQueryData(queryKey, record)
      form.reset(capabilityDraft(record.values))
      toast.success(t('Model capabilities saved'))
    },
    onError: (error) =>
      form.setError('root.server', {
        message: getServerErrorMessage(error, t('Operation failed')),
      }),
  })
  const dirty = form.formState.isDirty
  useEffect(() => {
    onDirtyChange(dirty)
  }, [dirty, onDirtyChange])
  useEffect(() => {
    onPendingChange(save.isPending)
  }, [save.isPending, onPendingChange])
  useEffect(
    () => () => {
      onDirtyChange(false)
      onPendingChange(false)
    },
    [onDirtyChange, onPendingChange]
  )

  if (query.isPending) return <LoadingState />
  if (query.isError) {
    return (
      <ErrorState
        description={query.error.message}
        onRetry={() => void query.refetch()}
      />
    )
  }

  return (
    <div className='flex min-h-0 flex-1 flex-col'>
      <Form {...form}>
        <form
          id={formId}
          className='min-h-0 flex-1 overflow-y-auto px-4 py-5 sm:px-6'
          onSubmit={form.handleSubmit(
            (draft) => {
              form.clearErrors('root.server')
              if (
                draft.context_length &&
                draft.max_output_tokens &&
                Number(draft.max_output_tokens) > Number(draft.context_length)
              ) {
                form.setError('max_output_tokens', {
                  message: t(
                    'Maximum output tokens must not exceed the configured context length'
                  ),
                })
                setExpanded(true)
                return
              }
              save.mutate(draft)
            },
            () => setExpanded(true)
          )}
        >
          <fieldset
            disabled={save.isPending}
            className='mx-auto w-full max-w-5xl space-y-4'
          >
            <div className='flex flex-wrap items-start justify-between gap-3'>
              <div>
                <h3 className='text-muted-foreground font-medium'>
                  {t('Model catalog')}
                </h3>
                <p className='text-muted-foreground mt-1 text-sm'>
                  {t('Custom model catalog')}
                </p>
              </div>
              <div className='flex gap-1'>
                <Button
                  type='button'
                  variant='ghost'
                  size='sm'
                  className='text-muted-foreground'
                  onClick={() => {
                    form.reset(EMPTY_CAPABILITY_DRAFT, {
                      keepDefaultValues: true,
                    })
                    setExpanded(true)
                  }}
                >
                  <RotateCcw className='size-3.5' />
                  {t('Restore model defaults')}
                </Button>
                <Button
                  type='button'
                  variant='ghost'
                  size='sm'
                  className='text-muted-foreground'
                  disabled={save.isPending || query.isFetching || dirty}
                  onClick={async () => {
                    const result = await query.refetch()
                    if (result.data && !result.isError) {
                      loaded.current = result.data
                      form.reset(capabilityDraft(result.data.values))
                    }
                  }}
                >
                  <RefreshCw className='size-3.5' />
                  {t('Reload saved model settings')}
                </Button>
              </div>
            </div>
            <Collapsible
              open={expanded}
              onOpenChange={setExpanded}
              className='bg-muted/25 rounded-[22px] border p-4 sm:p-5'
            >
              <div className='grid grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)_2rem] items-start gap-3'>
                <Input
                  value={props.modelName}
                  readOnly
                  aria-label={t('Model ID')}
                  className='bg-card h-11 min-w-0 rounded-xl'
                />
                <FormField
                  control={form.control}
                  name='display_name'
                  rules={{
                    maxLength: {
                      value: 128,
                      message: t('Invalid model capability configuration'),
                    },
                  }}
                  render={({ field }) => (
                    <FormItem className='min-w-0'>
                      <FormLabel className='sr-only'>
                        {t('Model discovery display name')}
                      </FormLabel>
                      <FormControl>
                        <Input
                          {...field}
                          className='bg-card h-11 rounded-xl'
                          maxLength={128}
                          placeholder={props.modelName}
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
                <CollapsibleTrigger
                  render={
                    <Button
                      type='button'
                      variant='ghost'
                      size='icon'
                      className='text-muted-foreground mt-1.5 size-8'
                      aria-label={
                        expanded
                          ? t('Collapse model settings')
                          : t('Expand model settings')
                      }
                    />
                  }
                >
                  <ChevronDown
                    className={
                      expanded
                        ? 'size-4 rotate-180 transition-transform'
                        : 'size-4 transition-transform'
                    }
                  />
                </CollapsibleTrigger>
              </div>
              <CollapsibleContent keepMounted>
                <div className='space-y-5 pt-5'>
                  <div className='grid grid-cols-2 gap-4'>
                    {(
                      [
                        { name: 'context_length', label: 'Context window' },
                        {
                          name: 'max_output_tokens',
                          label: 'Maximum output token count',
                        },
                      ] as const
                    ).map((item) => (
                      <FormField
                        key={item.name}
                        control={form.control}
                        name={item.name}
                        rules={{
                          validate: (value) =>
                            value === '' ||
                            (Number.isSafeInteger(Number(value)) &&
                              Number(value) > 0) ||
                            t('Enter a positive integer'),
                        }}
                        render={({ field }) => (
                          <FormItem className='min-w-0'>
                            <FormLabel className='text-muted-foreground font-normal'>
                              {t(item.label)}
                            </FormLabel>
                            <FormControl>
                              <Input
                                {...field}
                                type='number'
                                min={1}
                                step={1}
                                placeholder={t('Automatic')}
                                className='bg-card h-11 rounded-xl'
                              />
                            </FormControl>
                            <FormMessage />
                          </FormItem>
                        )}
                      />
                    ))}
                  </div>
                  <FormField
                    control={form.control}
                    name='input_modalities'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel className='text-muted-foreground font-normal'>
                          {t('Input types')}
                        </FormLabel>
                        <div className='flex flex-wrap items-center gap-x-6 gap-y-3 pt-1'>
                          {modalities.slice(0, 2).map((modality) => (
                            <Label
                              key={modality.value}
                              htmlFor={formId + modality.value}
                              className='flex cursor-pointer items-center gap-2 text-base font-normal'
                            >
                              <Checkbox
                                id={formId + modality.value}
                                className='size-5'
                                checked={field.value.includes(modality.value)}
                                onCheckedChange={(checked) =>
                                  field.onChange(
                                    checked
                                      ? [...field.value, modality.value]
                                      : field.value.filter(
                                          (value) => value !== modality.value
                                        )
                                  )
                                }
                              />
                              {t(modality.label)}
                            </Label>
                          ))}
                        </div>
                      </FormItem>
                    )}
                  />
                  <FormField
                    control={form.control}
                    name='reasoning_support'
                    render={({ field }) => (
                      <FormItem className='flex items-center justify-between gap-3 space-y-0 pt-1'>
                        <div className='flex items-center gap-2'>
                          <FormLabel className='text-muted-foreground font-normal'>
                            {t('Reasoning effort')}
                          </FormLabel>
                          <TooltipProvider>
                            <Tooltip>
                              <TooltipTrigger
                                render={
                                  <Button
                                    type='button'
                                    variant='ghost'
                                    size='icon'
                                    className='text-muted-foreground size-6 rounded-full'
                                    aria-label={t('About reasoning effort')}
                                  />
                                }
                              >
                                <CircleHelp className='size-4' />
                              </TooltipTrigger>
                              <TooltipContent>
                                {t(
                                  'Only configure verified reasoning levels. An off parameter of null declares a disable option; the client must implement the agreed request. Unconfigured support remains unknown.'
                                )}
                              </TooltipContent>
                            </Tooltip>
                          </TooltipProvider>
                          {field.value === 'unknown' && (
                            <span className='text-muted-foreground text-xs'>
                              {t('Unknown')}
                            </span>
                          )}
                        </div>
                        <FormControl>
                          <Switch
                            checked={field.value === 'supported'}
                            disabled={save.isPending}
                            onCheckedChange={(checked) =>
                              field.onChange(
                                checked ? 'supported' : 'unsupported'
                              )
                            }
                            className='data-checked:bg-foreground data-checked:[&_[data-slot=switch-thumb]]:bg-background! data-[size=default]:h-6 data-[size=default]:w-11 [&_[data-slot=switch-thumb]]:size-5! data-checked:[&_[data-slot=switch-thumb]]:translate-x-[calc(100%+2px)]!'
                            aria-label={t('Reasoning effort support')}
                          />
                        </FormControl>
                      </FormItem>
                    )}
                  />
                  {form.watch('reasoning_support') === 'supported' && (
                    <ReasoningEffortRows
                      control={form.control}
                      disabled={save.isPending}
                    />
                  )}
                  <Collapsible>
                    <CollapsibleTrigger
                      render={
                        <Button
                          type='button'
                          variant='ghost'
                          size='sm'
                          className='text-muted-foreground px-0'
                        />
                      }
                    >
                      <ChevronDown className='size-4' />
                      {t('More model settings')}
                    </CollapsibleTrigger>
                    <CollapsibleContent>
                      <div className='space-y-5 pt-4'>
                        <Alert>
                          <AlertDescription>
                            {t(
                              'Upstream values take priority. Configured values fill missing fields for this exact model name. Leave fields empty to use automatic discovery.'
                            )}
                          </AlertDescription>
                        </Alert>
                        {(
                          [
                            {
                              name: 'input_modalities',
                              label: 'Additional input types',
                              options: modalities.slice(2),
                            },
                            {
                              name: 'output_modalities',
                              label: 'Output types',
                              options: modalities,
                            },
                          ] as const
                        ).map((item) => (
                          <FormField
                            key={item.name}
                            control={form.control}
                            name={item.name}
                            render={({ field }) => (
                              <FormItem>
                                <FormLabel>{t(item.label)}</FormLabel>
                                <div className='flex flex-wrap gap-x-5 gap-y-3'>
                                  {item.options.map((modality) => (
                                    <Label
                                      key={modality.value}
                                      htmlFor={
                                        formId + item.name + modality.value
                                      }
                                      className='flex cursor-pointer items-center gap-2'
                                    >
                                      <Checkbox
                                        id={formId + item.name + modality.value}
                                        checked={field.value.includes(
                                          modality.value
                                        )}
                                        onCheckedChange={(checked) =>
                                          field.onChange(
                                            checked
                                              ? [...field.value, modality.value]
                                              : field.value.filter(
                                                  (value) =>
                                                    value !== modality.value
                                                )
                                          )
                                        }
                                      />
                                      {t(modality.label)}
                                    </Label>
                                  ))}
                                </div>
                                <FormDescription>
                                  {t(
                                    'Leave all unchecked if the supported types are unknown.'
                                  )}
                                </FormDescription>
                              </FormItem>
                            )}
                          />
                        ))}
                        <FormField
                          control={form.control}
                          name='capabilities'
                          render={({ field }) => (
                            <FormItem>
                              <FormLabel>
                                {t('Additional capabilities')}
                              </FormLabel>
                              <TagInput
                                value={field.value}
                                onChange={field.onChange}
                                placeholder='streaming, tools, vision'
                                disabled={save.isPending}
                              />
                              <FormDescription>
                                {t(
                                  'Enter capability identifiers confirmed by your inference service.'
                                )}
                              </FormDescription>
                            </FormItem>
                          )}
                        />
                      </div>
                    </CollapsibleContent>
                  </Collapsible>
                </div>
              </CollapsibleContent>
            </Collapsible>
            {form.formState.errors.root?.server?.message && (
              <Alert variant='destructive'>
                <AlertDescription>
                  {form.formState.errors.root.server.message}
                </AlertDescription>
              </Alert>
            )}
          </fieldset>
        </form>
      </Form>
      <div className='flex shrink-0 justify-end border-t px-4 py-3'>
        <Button type='submit' form={formId} disabled={save.isPending || !dirty}>
          {t('Save')}
        </Button>
      </div>
    </div>
  )
}

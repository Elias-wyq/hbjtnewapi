import { ChevronDown, Plus, Trash2 } from 'lucide-react'
import {
  type Control,
  useFieldArray,
  useFormContext,
  useWatch,
} from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  FormControl,
  FormField,
  FormItem,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'

import {
  type CapabilityDraft,
  REASONING_LEVELS,
} from '../lib/model-capability-form'

// JsonEditor supports free-form keys. Model effort rows additionally require a
// fixed tier selector, duplicate prevention and a distinct null off parameter.
export function ReasoningEffortRows(props: {
  control: Control<CapabilityDraft>
  disabled: boolean
}) {
  const { t } = useTranslation()
  const { getValues, setValue } = useFormContext<CapabilityDraft>()
  const { fields, append, remove } = useFieldArray({
    control: props.control,
    name: 'reasoning_rows',
  })
  const rows = useWatch({ control: props.control, name: 'reasoning_rows' })
  return (
    <div className='space-y-3'>
      <div
        aria-hidden='true'
        className='text-muted-foreground grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_2rem] gap-3 text-sm'
      >
        <span>{t('Effort tier')}</span>
        <span>{t('API parameter value')}</span>
      </div>
      {fields.map((row, index) => (
        <div
          key={row.id}
          role='group'
          aria-label={t('Reasoning row {{index}}', { index: index + 1 })}
          className='grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_2rem] items-start gap-3'
        >
          <FormField
            control={props.control}
            name={`reasoning_rows.${index}.level`}
            rules={{
              validate: (level, values) =>
                (level !== '' &&
                  (REASONING_LEVELS.includes(level) || row.level === level) &&
                  values.reasoning_rows.filter((item) => item.level === level)
                    .length === 1) ||
                t('Choose a unique reasoning level'),
            }}
            render={({ field }) => (
              <FormItem className='min-w-0'>
                <Select
                  value={field.value || null}
                  disabled={props.disabled}
                  onValueChange={(level) => {
                    if (!level) return
                    const previous = field.value
                    const parameter = getValues(
                      `reasoning_rows.${index}.parameter`
                    )
                    field.onChange(level)
                    if (level === 'off') {
                      setValue(`reasoning_rows.${index}.parameter`, null, {
                        shouldDirty: true,
                        shouldValidate: true,
                      })
                    } else if (
                      parameter === null ||
                      parameter === '' ||
                      parameter === previous
                    ) {
                      setValue(`reasoning_rows.${index}.parameter`, level, {
                        shouldDirty: true,
                        shouldValidate: true,
                      })
                    }
                  }}
                >
                  <FormControl>
                    <SelectTrigger
                      className='bg-card w-full rounded-xl data-[size=default]:h-11 [&>svg]:hidden'
                      aria-label={t('Reasoning level {{index}}', {
                        index: index + 1,
                      })}
                    >
                      <SelectValue placeholder={t('Choose a level')} />
                      <span aria-hidden='true'>
                        <ChevronDown className='text-muted-foreground size-4' />
                      </span>
                    </SelectTrigger>
                  </FormControl>
                  <SelectContent>
                    {REASONING_LEVELS.map((level) => (
                      <SelectItem
                        key={level}
                        value={level}
                        disabled={rows.some(
                          (item, other) =>
                            other !== index && item.level === level
                        )}
                      >
                        {level}
                      </SelectItem>
                    ))}
                    {field.value && !REASONING_LEVELS.includes(field.value) && (
                      <SelectItem value={field.value}>{field.value}</SelectItem>
                    )}
                  </SelectContent>
                </Select>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={props.control}
            name={`reasoning_rows.${index}.parameter`}
            rules={{
              validate: (parameter, values) => {
                if (
                  values.reasoning_rows[index]?.level === 'off' &&
                  parameter === null
                ) {
                  return true
                }
                return (
                  (typeof parameter === 'string' &&
                    parameter.trim().length > 0 &&
                    parameter.trim() === parameter &&
                    parameter.length <= 64 &&
                    !/\p{Cc}/u.test(parameter)) ||
                  t('Enter an accepted parameter value')
                )
              },
            }}
            render={({ field }) => {
              return (
                <FormItem className='min-w-0'>
                  <FormControl>
                    <Input
                      {...field}
                      value={field.value ?? ''}
                      className='bg-card h-11 rounded-xl'
                      placeholder={
                        field.value === null
                          ? t('Turn off thinking')
                          : t('API parameter value')
                      }
                      disabled={
                        props.disabled ||
                        field.value === null ||
                        !rows[index]?.level
                      }
                      aria-label={t('API parameter value {{index}}', {
                        index: index + 1,
                      })}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )
            }}
          />
          <Button
            type='button'
            variant='ghost'
            size='icon'
            className='text-muted-foreground hover:text-destructive mt-1.5 size-8'
            disabled={props.disabled}
            aria-label={t('Remove reasoning level {{index}}', {
              index: index + 1,
            })}
            onClick={() => remove(index)}
          >
            <Trash2 className='size-4' />
          </Button>
        </div>
      ))}
      <Button
        type='button'
        variant='outline'
        className='bg-card h-10 rounded-xl'
        disabled={props.disabled || fields.length >= REASONING_LEVELS.length}
        onClick={() => append({ level: '', parameter: '' })}
      >
        <Plus className='size-4' />
        {t('Add effort tier')}
      </Button>
    </div>
  )
}

export const REASONING_LEVELS = [
  'off',
  'minimal',
  'low',
  'medium',
  'high',
  'xhigh',
  'max',
]

export type ReasoningEffort = {
  supported: boolean | null
  levels: string[] | null
  mappings?: Record<string, string | null> | null
}

export type CapabilityValues = {
  display_name?: string
  context_length: number | null
  max_output_tokens: number | null
  input_modalities: string[] | null
  output_modalities: string[] | null
  capabilities: string[] | null
  reasoning_effort: ReasoningEffort
}

export type CapabilityRecord = {
  model_name: string
  values: CapabilityValues
  updated_at: number
}

export type EffortRow = { level: string; parameter: string | null }

export type CapabilityDraft = {
  display_name: string
  context_length: string
  max_output_tokens: string
  input_modalities: string[]
  output_modalities: string[]
  capabilities: string[]
  reasoning_support: 'unknown' | 'supported' | 'unsupported'
  reasoning_rows: EffortRow[]
}

export const EMPTY_CAPABILITY_DRAFT: CapabilityDraft = {
  display_name: '',
  context_length: '',
  max_output_tokens: '',
  input_modalities: [],
  output_modalities: [],
  capabilities: [],
  reasoning_support: 'unknown',
  reasoning_rows: [],
}

export function reasoningRows(effort?: ReasoningEffort): EffortRow[] {
  if (effort?.mappings && Object.keys(effort.mappings).length > 0) {
    return Object.entries(effort.mappings)
      .sort(([left], [right]) => {
        const a = REASONING_LEVELS.indexOf(left)
        const b = REASONING_LEVELS.indexOf(right)
        return (
          (a < 0 ? REASONING_LEVELS.length : a) -
          (b < 0 ? REASONING_LEVELS.length : b)
        )
      })
      .map(([level, parameter]) => ({ level, parameter }))
  }
  return (effort?.levels ?? []).map((level) => ({
    level,
    parameter: level === 'off' ? null : level,
  }))
}

export function capabilityDraft(values: CapabilityValues): CapabilityDraft {
  let support: CapabilityDraft['reasoning_support'] = 'unknown'
  if (values.reasoning_effort?.supported === true) support = 'supported'
  if (values.reasoning_effort?.supported === false) support = 'unsupported'
  return {
    display_name: values.display_name ?? '',
    context_length: values.context_length?.toString() ?? '',
    max_output_tokens: values.max_output_tokens?.toString() ?? '',
    input_modalities: values.input_modalities ?? [],
    output_modalities: values.output_modalities ?? [],
    capabilities: values.capabilities ?? [],
    reasoning_support: support,
    reasoning_rows: reasoningRows(values.reasoning_effort),
  }
}

// Preserve previously saved level lists and custom mappings on unrelated edits.
// A row edit writes a consistent level list and parameter mapping together.
export function capabilityValues(
  draft: CapabilityDraft,
  original?: CapabilityValues
): CapabilityValues {
  let effort: ReasoningEffort = {
    supported: null,
    levels: null,
    mappings: null,
  }
  if (draft.reasoning_support === 'unsupported') effort.supported = false
  if (draft.reasoning_support === 'supported') {
    const previous = original?.reasoning_effort
    if (
      previous?.supported === true &&
      JSON.stringify(reasoningRows(previous)) ===
        JSON.stringify(draft.reasoning_rows)
    ) {
      effort = {
        supported: true,
        levels: previous.levels ?? null,
        mappings: previous.mappings ?? null,
      }
    } else {
      const mappings = Object.fromEntries(
        draft.reasoning_rows
          .filter((row) => REASONING_LEVELS.includes(row.level))
          .map((row) => [row.level, row.parameter])
      )
      effort = {
        supported: true,
        levels: draft.reasoning_rows.length
          ? draft.reasoning_rows.map((row) => row.level)
          : null,
        mappings: Object.keys(mappings).length ? mappings : null,
      }
    }
  }
  return {
    display_name: draft.display_name.trim(),
    context_length:
      draft.context_length === '' ? null : Number(draft.context_length),
    max_output_tokens:
      draft.max_output_tokens === '' ? null : Number(draft.max_output_tokens),
    input_modalities: draft.input_modalities.length
      ? draft.input_modalities
      : null,
    output_modalities: draft.output_modalities.length
      ? draft.output_modalities
      : null,
    capabilities: draft.capabilities.length ? draft.capabilities : null,
    reasoning_effort: effort,
  }
}

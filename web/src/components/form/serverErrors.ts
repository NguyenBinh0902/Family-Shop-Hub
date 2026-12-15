import type { FieldValues, Path, UseFormSetError } from 'react-hook-form'

import { ApiError, errorMessage } from '@/lib/api/client'

/**
 * Shows a server error on the form: per-field messages next to their fields
 * (field names match the API), anything else at the top.
 */
export function applyServerError<T extends FieldValues>(
  err: unknown,
  fields: readonly Path<T>[],
  setError: UseFormSetError<T>,
): void {
  const known = new Set<string>(fields)
  let placed = false
  if (err instanceof ApiError) {
    for (const f of err.problem?.errors ?? []) {
      if (known.has(f.field)) {
        setError(f.field as Path<T>, { message: f.message })
        placed = true
      }
    }
  }
  if (!placed) setError('root', { message: errorMessage(err) })
}

/** The server's message for one field (names match the API, e.g. "lines[0].quantity"). */
export function fieldError(err: unknown, field: string): string | undefined {
  if (!(err instanceof ApiError)) return undefined
  return err.problem?.errors?.find((e) => e.field === field)?.message
}

/** The message for the top of a form: only when no field carries the error. */
export function formError(err: unknown): string | undefined {
  if (!err) return undefined
  if (err instanceof ApiError && (err.problem?.errors?.length ?? 0) > 0) return undefined
  return errorMessage(err)
}

/** The API's name for a field of one line: lineField(2, 'quantity') → "lines[2].quantity". */
export function lineField(index: number, name: string): string {
  return `lines[${String(index)}].${name}`
}

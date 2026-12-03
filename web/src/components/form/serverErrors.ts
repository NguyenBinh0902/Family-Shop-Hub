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

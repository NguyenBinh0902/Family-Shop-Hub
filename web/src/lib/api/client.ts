import createClient from 'openapi-fetch'

import type { components, paths } from './schema'

/**
 * Typed API client generated from api/openapi.yaml. Request and response
 * types come only from the spec: change the spec, run `make gen`, and
 * TypeScript shows every place that must follow.
 */
export const api = createClient<paths>({ baseUrl: '/api/v1' })

export type Problem = components['schemas']['Problem']
export type Role = components['schemas']['Role']

const fallbackMessage = 'Đã có lỗi xảy ra, vui lòng thử lại.'

/**
 * Error thrown by API helpers. It keeps the server's Problem Details so the UI
 * can show the Vietnamese `detail` and per-field `errors`, never technical text.
 */
export class ApiError extends Error {
  readonly problem: Problem | undefined
  readonly status: number

  constructor(status: number, problem: Problem | undefined) {
    super(problem?.detail ?? problem?.title ?? fallbackMessage)
    this.name = 'ApiError'
    this.status = status
    this.problem = problem
  }

  /** The business rule code, such as "BR-27" or "VALIDATION". */
  get code(): string | undefined {
    return this.problem?.code
  }
}

/** Returns the message to show a person for any error. */
export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) return err.message
  return fallbackMessage
}

export function isUnauthenticated(err: unknown): boolean {
  return err instanceof ApiError && err.status === 401
}

function isProblem(value: unknown): value is Problem {
  return typeof value === 'object' && value !== null && 'status' in value && 'title' in value
}

/**
 * Unwraps an openapi-fetch result: returns the data or throws ApiError. Use it
 * inside TanStack Query functions so failures land in the query's `error`.
 */
export function unwrap<T>(result: { data?: T; error?: unknown; response: Response }): T {
  if (result.error !== undefined || !result.response.ok) {
    throw new ApiError(result.response.status, isProblem(result.error) ? result.error : undefined)
  }
  return result.data as T
}

/** Like unwrap, for responses without a body (204, 202). */
export function ensureOk(result: { error?: unknown; response: Response }): void {
  unwrap(result)
}

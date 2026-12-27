import { formatDate, formatMoney } from '@/lib/format/format'

import type { CashCategory, CashDirection, CashEntry } from './api'

export const categoryLabel: Record<CashCategory, string> = {
  SALARY: 'Lương',
  RENT: 'Mặt bằng',
  UTILITIES: 'Điện nước',
  OTHER_EXPENSE: 'Chi khác',
  OTHER_INCOME: 'Thu khác',
  PURCHASE_PAYMENT: 'Trả tiền nhập hàng',
  DEBT_COLLECTION: 'Thu nợ khách',
  DEPOSIT_RECEIVED: 'Nhận tiền cọc',
  DEPOSIT_REFUND: 'Trả lại tiền cọc',
}

/** The categories written by hand, by direction (Q11); the others come from documents. */
export const manualCategories: Record<CashDirection, CashCategory[]> = {
  EXPENSE: ['RENT', 'SALARY', 'UTILITIES', 'OTHER_EXPENSE'],
  INCOME: ['OTHER_INCOME'],
}

export const directionLabel: Record<CashDirection, string> = { INCOME: 'Thu', EXPENSE: 'Chi' }

/** The document a system entry comes from, to open it (Q12). */
export function sourcePath(
  storeId: string,
  e: CashEntry,
): { to: string; label: string } | undefined {
  if (!e.refId) return undefined
  switch (e.refType) {
    case 'purchase_receipt':
      return { to: `/stores/${storeId}/receipts/${e.refId}`, label: 'Xem phiếu nhập' }
    case 'debt_collection':
      return { to: `/stores/${storeId}/debt-collections/${e.refId}`, label: 'Xem biên nhận thu nợ' }
    case 'deposit':
      return { to: `/stores/${storeId}/deposits/${e.refId}`, label: 'Xem phiếu cọc' }
    default:
      return undefined
  }
}

/** A business date "2026-12-01" as 01/12/2026. */
export function formatDay(d: string): string {
  return formatDate(`${d}T12:00:00+07:00`)
}

/**
 * The amount as it moves the cash: + for income, − for expense. An
 * adjustment that lowers an expense shows as +, since less went out.
 */
export function cashMoved(e: { direction: CashDirection; amount: number }): number {
  return e.direction === 'INCOME' ? e.amount : -e.amount
}

export function signedAmount(moved: number): string {
  return `${moved >= 0 ? '+' : '−'}${formatMoney(Math.abs(moved))}`
}

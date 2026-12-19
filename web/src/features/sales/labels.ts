import type { OrderStatus, SalePaymentMethod } from './api'

/** The ways to pay at the till in M4 (debt comes with customers in M5). */
export const payMethods = [
  'CASH',
  'BANK_TRANSFER',
  'EWALLET',
] as const satisfies readonly SalePaymentMethod[]

export const payLabel: Record<SalePaymentMethod, string> = {
  CASH: 'Tiền mặt',
  BANK_TRANSFER: 'Chuyển khoản',
  EWALLET: 'Ví điện tử',
  DEBT: 'Ghi nợ',
  DEPOSIT: 'Tiền đặt cọc',
}

export const orderStatusLabel: Record<OrderStatus, string> = {
  OPEN: 'Đang mở',
  COMPLETED: 'Hoàn tất',
  CANCELLED: 'Đã hủy',
}

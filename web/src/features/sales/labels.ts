import type { OrderStatus, SalePaymentMethod } from './api'

/** The ways to pay at the till; "Ghi nợ" needs a customer (BR-19, M5 Q6). */
export const payMethods = [
  'CASH',
  'BANK_TRANSFER',
  'EWALLET',
  'DEBT',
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

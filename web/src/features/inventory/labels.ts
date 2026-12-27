import type { PaymentMethod, SerialStatus } from './api'

/** How a supplier was paid, in everyday words. */
export const paymentLabel: Record<PaymentMethod, string> = {
  CASH: 'Tiền mặt',
  BANK_TRANSFER: 'Chuyển khoản',
  EWALLET: 'Ví điện tử',
}

/** Where a serial unit is (domain/inventory.md). */
export const serialStatusLabel: Record<SerialStatus, string> = {
  IN_STOCK: 'Trong kho',
  RESERVED: 'Đang giữ cọc',
  SOLD: 'Đã bán',
  RETURNED: 'Trả lại',
}

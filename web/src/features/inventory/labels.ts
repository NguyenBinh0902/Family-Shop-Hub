import type { PaymentMethod } from './api'

/** How a supplier was paid, in everyday words. */
export const paymentLabel: Record<PaymentMethod, string> = {
  CASH: 'Tiền mặt',
  BANK_TRANSFER: 'Chuyển khoản',
  EWALLET: 'Ví điện tử',
}

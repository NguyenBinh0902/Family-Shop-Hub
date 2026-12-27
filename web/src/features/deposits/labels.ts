import type { DepositStatus } from './api'

export const depositStatusLabel: Record<DepositStatus, string> = {
  ACTIVE: 'Đang giữ',
  APPLIED: 'Đã bán',
  CANCELLED: 'Đã hủy',
}

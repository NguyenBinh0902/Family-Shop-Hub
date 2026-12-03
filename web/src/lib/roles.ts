import type { Role } from '@/lib/api/client'

export const roleLabel: Record<Role, string> = {
  OWNER: 'Chủ hộ',
  MANAGER: 'Quản lý',
  STAFF: 'Nhân viên',
}

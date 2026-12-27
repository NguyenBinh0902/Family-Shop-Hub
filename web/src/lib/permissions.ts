import type { Role } from '@/lib/api/client'

/**
 * The store permissions the UI uses to hide what a role cannot do
 * (docs/roles-permissions.md). The server still checks every request.
 */
export type Permission =
  | 'cash.entry'
  | 'catalog.manage'
  | 'cost.view'
  | 'customer.history.household'
  | 'customer.history.store'
  | 'customer.view'
  | 'debt.collect'
  | 'deposit.cancel'
  | 'deposit.create'
  | 'sale.create'
  | 'sale.cancel'
  | 'stock.receive'
  | 'stock.adjust'
  | 'stock.view'

const minimum: Record<Permission, Role> = {
  'cash.entry': 'MANAGER',
  'catalog.manage': 'MANAGER',
  'cost.view': 'MANAGER',
  'customer.history.household': 'OWNER',
  'customer.history.store': 'STAFF',
  'customer.view': 'STAFF',
  'debt.collect': 'STAFF',
  'deposit.cancel': 'MANAGER',
  'deposit.create': 'STAFF',
  'sale.create': 'STAFF',
  'sale.cancel': 'MANAGER',
  'stock.receive': 'STAFF',
  'stock.adjust': 'MANAGER',
  'stock.view': 'STAFF',
}

const rank: Record<Role, number> = { STAFF: 1, MANAGER: 2, OWNER: 3 }

export function can(role: Role, permission: Permission): boolean {
  return rank[role] >= rank[minimum[permission]]
}

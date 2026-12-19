import type { Role } from '@/lib/api/client'

/**
 * The store permissions the UI uses to hide what a role cannot do
 * (docs/roles-permissions.md). The server still checks every request.
 */
export type Permission =
  | 'catalog.manage'
  | 'cost.view'
  | 'sale.create'
  | 'sale.cancel'
  | 'stock.receive'
  | 'stock.adjust'
  | 'stock.view'

const minimum: Record<Permission, Role> = {
  'catalog.manage': 'MANAGER',
  'cost.view': 'MANAGER',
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

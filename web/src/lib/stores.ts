import {
  Bike,
  Croissant,
  CupSoda,
  Smartphone,
  Store,
  Utensils,
  type LucideIcon,
} from 'lucide-react'

import type { components } from '@/lib/api/schema'

export type StoreColor = components['schemas']['StoreColor']
export type StoreStatus = components['schemas']['StoreStatus']

/** The fixed palette of domain/setup.md, in display order. */
export const storeColors: { code: StoreColor; label: string; className: string }[] = [
  { code: 'red', label: 'Đỏ', className: 'bg-red-500' },
  { code: 'orange', label: 'Cam', className: 'bg-orange-500' },
  { code: 'amber', label: 'Vàng', className: 'bg-amber-500' },
  { code: 'green', label: 'Xanh lá', className: 'bg-green-600' },
  { code: 'teal', label: 'Xanh ngọc', className: 'bg-teal-500' },
  { code: 'blue', label: 'Xanh dương', className: 'bg-blue-600' },
  { code: 'violet', label: 'Tím', className: 'bg-violet-600' },
  { code: 'pink', label: 'Hồng', className: 'bg-pink-500' },
]

export function colorClass(color: StoreColor): string {
  return storeColors.find((c) => c.code === color)?.className ?? 'bg-neutral-400'
}

export const statusLabel: Record<StoreStatus, string> = {
  ACTIVE: 'Đang hoạt động',
  SUSPENDED: 'Tạm ngưng',
  CLOSED: 'Đã đóng',
}

/**
 * Icons of the store types this build ships. Listing them, instead of
 * importing lucide's whole set by name, keeps thousands of icons out of the
 * app; an unknown name still shows a generic store icon.
 */
const typeIcons: Record<string, LucideIcon> = {
  'cup-soda': CupSoda,
  utensils: Utensils,
  croissant: Croissant,
  smartphone: Smartphone,
  bike: Bike,
}

export function storeTypeIcon(name: string): LucideIcon {
  return typeIcons[name] ?? Store
}

const lastStoreKey = (userId: string) => `familyshop.lastStore.${userId}`

/** The store chosen last on this browser, per user (UC-07). */
export const lastStore = {
  get: (userId: string) => localStorage.getItem(lastStoreKey(userId)),
  set: (userId: string, storeId: string) => {
    localStorage.setItem(lastStoreKey(userId), storeId)
  },
}

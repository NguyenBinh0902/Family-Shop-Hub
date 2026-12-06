import { createElement } from 'react'

import { storeTypeIcon } from '@/lib/stores'

/** The icon a store type file names; a generic store icon for unknown names. */
export function StoreTypeIcon({ name, className }: { name: string; className?: string }) {
  // createElement with a looked-up component: the icons are fixed module-level
  // components, so nothing is created during render.
  return createElement(storeTypeIcon(name), { className, 'aria-hidden': true })
}

import { colorClass, type StoreColor } from '@/lib/stores'

/** The store's colour, so stores are told apart at a glance (frontend.md §3). */
export function StoreDot({
  color,
  className = 'size-3',
}: {
  color: StoreColor
  className?: string
}) {
  return (
    <span
      className={`${colorClass(color)} ${className} inline-block shrink-0 rounded-full`}
      aria-hidden
    />
  )
}

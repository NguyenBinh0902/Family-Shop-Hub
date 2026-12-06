import type { ReactNode } from 'react'

/** A large tappable choice, used instead of dropdowns (UC-06 UI note). */
export function ChoiceCard(props: {
  selected: boolean
  onSelect: () => void
  children: ReactNode
  label: string
}) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={props.selected}
      aria-label={props.label}
      onClick={props.onSelect}
      className={`flex min-h-11 w-full items-start gap-3 rounded-xl border p-3 text-left ${
        props.selected ? 'border-primary ring-primary ring-2' : 'hover:bg-muted'
      }`}
    >
      {props.children}
    </button>
  )
}

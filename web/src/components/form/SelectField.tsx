import { useId, type ComponentProps } from 'react'

import { Label } from '@/components/ui/label'

type Props = ComponentProps<'select'> & { label: string; error?: string }

/** A labelled native select: phones show their own picker, large and familiar. */
export function SelectField({ label, error, children, ...select }: Props) {
  const id = useId()
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      <select
        id={id}
        className="border-input bg-background h-11 rounded-lg border px-3 text-base"
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? `${id}-error` : undefined}
        {...select}
      >
        {children}
      </select>
      {error && (
        <p id={`${id}-error`} className="text-destructive text-sm">
          {error}
        </p>
      )}
    </div>
  )
}

import { Check } from 'lucide-react'

import { storeColors, type StoreColor } from '@/lib/stores'

export function ColorPicker({
  value,
  onChange,
}: {
  value: StoreColor
  onChange: (c: StoreColor) => void
}) {
  return (
    <fieldset className="flex flex-col gap-1.5">
      <legend className="mb-1.5 text-sm font-medium">Màu cửa hàng</legend>
      <div role="radiogroup" className="flex flex-wrap gap-2">
        {storeColors.map((c) => (
          <button
            key={c.code}
            type="button"
            role="radio"
            aria-checked={value === c.code}
            aria-label={c.label}
            onClick={() => {
              onChange(c.code)
            }}
            className={`${c.className} flex size-11 items-center justify-center rounded-full text-white ${
              value === c.code ? 'ring-foreground ring-2 ring-offset-2' : ''
            }`}
          >
            {value === c.code && <Check className="size-5" aria-hidden />}
          </button>
        ))}
      </div>
    </fieldset>
  )
}

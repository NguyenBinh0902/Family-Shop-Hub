import { X } from 'lucide-react'
import { useState } from 'react'

import { Field } from '@/components/form/Field'
import { SerialInput } from '@/components/form/SerialInput'
import { Button } from '@/components/ui/button'
import { formatMoney } from '@/lib/format/format'
import { parseMoneyInput } from '@/lib/quantity'
import { isSerial, normalizeSerial } from '@/lib/serial'

import { useCheckSerials, type SerialCheck } from './api'

/** One unit typed or scanned on a receipt line. */
export type UnitRow = { serial: string; unitCost: string; selected: boolean }

const resultNote: Partial<Record<SerialCheck['result'], { text: string; className: string }>> = {
  TAKEN: { text: 'Đang có trong kho — bỏ máy này', className: 'text-destructive' },
  SOLD_BEFORE: { text: 'Từng bán, nhập lại được', className: 'text-amber-700' },
  INVALID: { text: 'Không phải IMEI/số khung', className: 'text-destructive' },
}

/**
 * The units of a serial product on a receipt (UC-13, M6 plan Q7): each
 * serial with its own cost. A serial is checked as it is added: in stock
 * somewhere in the household is an error, sold before a warning. "Áp cùng
 * giá" gives the selected units one cost.
 */
export function SerialLineEditor(props: {
  storeId: string
  units: UnitRow[]
  onChange: (units: UnitRow[]) => void
  taken: (serial: string) => boolean // already on this receipt
  error: (field: string) => string | undefined // by "serials[j].serial" etc.
}) {
  const check = useCheckSerials(props.storeId)
  const [addError, setAddError] = useState<string>()
  const [price, setPrice] = useState('')
  // What the server said of each serial. Kept apart from the units, so an
  // answer arriving late never brings back an old list.
  const [results, setResults] = useState<Record<string, SerialCheck['result']>>({})
  const units = props.units
  const selected = units.filter((u) => u.selected).length

  function add(raw: string) {
    const serial = normalizeSerial(raw)
    if (!isSerial(serial)) {
      setAddError('IMEI/số khung gồm 4–40 chữ và số')
      return
    }
    if (props.taken(serial)) {
      setAddError(`Máy ${serial} đã có trong phiếu`)
      return
    }
    setAddError(undefined)
    // The next unit costs as the last one, the usual case for a box of phones.
    const cost = units.at(-1)?.unitCost ?? ''
    props.onChange([...units, { serial, unitCost: cost, selected: false }])
    check.mutate([serial], {
      onSuccess: ([r]) => {
        setResults((cur) => ({ ...cur, [serial]: r.result }))
      },
    })
  }

  function update(j: number, change: Partial<UnitRow>) {
    props.onChange(units.map((u, k) => (k === j ? { ...u, ...change } : u)))
  }

  return (
    <div className="flex flex-col gap-2">
      <SerialInput label="Quét hoặc gõ IMEI/số khung" error={addError} onSubmit={add} />
      {units.length > 0 && (
        <ul className="flex flex-col divide-y rounded-lg border">
          {units.map((u, j) => {
            const result = results[u.serial] as SerialCheck['result'] | undefined
            const note = result ? resultNote[result] : undefined
            const serialError = props.error(`serials[${String(j)}].serial`)
            const costError = props.error(`serials[${String(j)}].unitCost`)
            return (
              <li key={u.serial} className="flex flex-col gap-1 p-2">
                {/* The serial whole on its own row: it is what the person checks. */}
                <div className="flex items-center gap-2">
                  <input
                    type="checkbox"
                    className="size-5 shrink-0"
                    aria-label={`Chọn máy ${u.serial}`}
                    checked={u.selected}
                    onChange={(e) => {
                      update(j, { selected: e.target.checked })
                    }}
                  />
                  <span className="min-w-0 flex-1 font-mono text-sm break-all">{u.serial}</span>
                  <Button
                    variant="ghost"
                    className="size-11 shrink-0"
                    aria-label={`Bỏ máy ${u.serial}`}
                    onClick={() => {
                      props.onChange(units.filter((_, k) => k !== j))
                    }}
                  >
                    <X aria-hidden />
                  </Button>
                </div>
                <label className="flex items-center gap-2 pl-7 text-sm">
                  <span className="text-muted-foreground shrink-0">Giá nhập</span>
                  <input
                    className="border-input h-11 min-w-0 flex-1 rounded-lg border px-2 text-right text-base"
                    inputMode="numeric"
                    aria-label={`Giá nhập ${u.serial}`}
                    value={u.unitCost}
                    onChange={(e) => {
                      update(j, { unitCost: e.target.value })
                    }}
                  />
                </label>
                {note && <p className={`text-sm ${note.className}`}>{note.text}</p>}
                {(serialError ?? costError) && (
                  <p className="text-destructive text-sm">{serialError ?? costError}</p>
                )}
              </li>
            )
          })}
        </ul>
      )}
      {units.length > 1 && (
        <div className="flex items-end gap-2">
          <div className="flex-1">
            <Field
              label={`Áp cùng giá cho ${String(selected)} máy đã chọn`}
              inputMode="numeric"
              value={price}
              onChange={(e) => {
                setPrice(e.target.value)
              }}
            />
          </div>
          <Button
            variant="outline"
            className="mb-[1px] h-11"
            disabled={selected === 0 || parseMoneyInput(price) === undefined}
            onClick={() => {
              props.onChange(
                units.map((u) => (u.selected ? { ...u, unitCost: price, selected: false } : u)),
              )
            }}
          >
            Áp giá
          </Button>
        </div>
      )}
      {units.length > 0 && (
        <p className="text-muted-foreground text-sm">
          {units.length} máy ·{' '}
          {formatMoney(units.reduce((sum, u) => sum + (parseMoneyInput(u.unitCost) ?? 0), 0))}
        </p>
      )}
    </div>
  )
}

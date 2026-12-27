import { ShieldCheck, ShieldX } from 'lucide-react'
import { useState } from 'react'
import { Link, useParams } from 'react-router'

import { FormError } from '@/components/form/FormError'
import { SerialInput } from '@/components/form/SerialInput'
import { lookupHouseholdSerial } from '@/features/deposits/api'
import { lookupSerial, type WarrantyLookup } from '@/features/inventory/api'
import { serialStatusLabel } from '@/features/inventory/labels'
import { formatDay } from '@/features/sales/receipt'
import { useStore } from '@/features/stores/api'
import { errorMessage } from '@/lib/api/client'
import { formatDate, formatMoney } from '@/lib/format/format'
import { can } from '@/lib/permissions'
import { isSerial, normalizeSerial } from '@/lib/serial'

/**
 * UC-25: an IMEI or frame number, typed or scanned: the phone, where it is,
 * when and to whom it was sold, and whether it is under warranty today.
 * Owners may look in every store of the household (M6 plan Q12).
 */
export function WarrantyPage() {
  const { storeId = '' } = useParams()
  const store = useStore(storeId).data
  const owner = !!store && can(store.role, 'customer.history.household')
  const [household, setHousehold] = useState(false)
  const [serial, setSerial] = useState<string>()
  const [found, setFound] = useState<WarrantyLookup[]>()
  const [error, setError] = useState<string>()

  async function search(raw: string) {
    const s = normalizeSerial(raw)
    if (!isSerial(s)) {
      setError('IMEI/số khung gồm 4–40 chữ và số')
      return
    }
    setError(undefined)
    setSerial(s)
    try {
      setFound(
        household && store
          ? await lookupHouseholdSerial(store.householdId, s)
          : await lookupSerial(storeId, s),
      )
    } catch (err) {
      setFound(undefined)
      setError(errorMessage(err))
    }
  }

  return (
    <section className="mx-auto flex w-full max-w-md flex-col gap-3 p-4">
      <h1 className="text-xl font-semibold">Tra bảo hành</h1>
      <SerialInput
        label="IMEI/số khung"
        submitLabel="Tra"
        onSubmit={(raw) => void search(raw)}
        autoFocus
      />
      {owner && (
        <label className="flex min-h-11 items-center gap-2 text-sm">
          <input
            type="checkbox"
            className="size-5"
            checked={household}
            onChange={(e) => {
              setHousehold(e.target.checked)
              setFound(undefined)
            }}
          />
          Tìm trong cả hộ
        </label>
      )}
      <FormError message={error} />
      {found?.length === 0 && (
        <p className="text-muted-foreground py-6 text-center">
          Không tìm thấy máy {serial} {household ? 'trong hộ' : 'ở cửa hàng này'}.
        </p>
      )}
      {found?.map((w) => (
        <Result key={w.unit.id} storeId={storeId} w={w} showStore={household} />
      ))}
    </section>
  )
}

function Result(props: { storeId: string; w: WarrantyLookup; showStore: boolean }) {
  const { w } = props
  const u = w.unit
  const here = w.storeId === props.storeId
  return (
    <article className="flex flex-col gap-2 rounded-xl border p-3">
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <p className="font-medium">{w.productName}</p>
          <p className="text-muted-foreground font-mono text-sm break-all">{u.serial}</p>
          {props.showStore && <p className="text-muted-foreground text-sm">{w.storeName}</p>}
        </div>
        <span className="shrink-0 text-sm">{serialStatusLabel[u.status]}</span>
      </div>
      {u.status === 'SOLD' && (
        <p
          className={`flex items-center gap-2 rounded-lg p-2 font-semibold ${w.underWarranty ? 'bg-green-50 text-green-800 dark:bg-green-950 dark:text-green-200' : 'bg-muted'}`}
        >
          {w.underWarranty ? (
            <ShieldCheck className="size-5" aria-hidden />
          ) : (
            <ShieldX className="size-5" aria-hidden />
          )}
          {w.underWarranty && u.warrantyUntil
            ? `Còn bảo hành đến ${formatDay(u.warrantyUntil)}`
            : u.warrantyUntil
              ? `Hết bảo hành (${formatDay(u.warrantyUntil)})`
              : 'Không bảo hành'}
        </p>
      )}
      {u.status !== 'SOLD' && <p className="text-muted-foreground text-sm">Chưa bán.</p>}
      <dl className="flex flex-col gap-1 text-sm">
        {u.soldAt && (
          <div className="flex justify-between gap-3">
            <dt className="text-muted-foreground">Ngày bán</dt>
            <dd>
              {formatDate(u.soldAt)}
              {w.orderNumber && ' · '}
              {w.orderNumber &&
                (here && u.soldOrderId ? (
                  <Link
                    className="text-primary"
                    to={`/stores/${props.storeId}/orders/${u.soldOrderId}`}
                  >
                    Đơn {w.orderNumber}
                  </Link>
                ) : (
                  `Đơn ${w.orderNumber}`
                ))}
            </dd>
          </div>
        )}
        {w.customer && (
          <div className="flex justify-between gap-3">
            <dt className="text-muted-foreground">
              {u.status === 'RESERVED' ? 'Khách cọc' : 'Khách mua'}
            </dt>
            <dd>
              {w.customer.name}
              {w.customer.phone && ` · ${w.customer.phone}`}
            </dd>
          </div>
        )}
        {w.depositId && (
          <div className="flex justify-between gap-3">
            <dt className="text-muted-foreground">Phiếu cọc</dt>
            <dd>
              {here ? (
                <Link
                  className="text-primary"
                  to={`/stores/${props.storeId}/deposits/${w.depositId}`}
                >
                  {formatMoney(w.depositAmount ?? 0)}
                </Link>
              ) : (
                formatMoney(w.depositAmount ?? 0)
              )}
            </dd>
          </div>
        )}
        {u.unitCost !== undefined && (
          <div className="flex justify-between gap-3">
            <dt className="text-muted-foreground">Giá nhập</dt>
            <dd>{formatMoney(u.unitCost)}</dd>
          </div>
        )}
      </dl>
    </article>
  )
}

import { formatDateTime } from '@/lib/format/format'
import { payLabel } from '@/features/sales/labels'
import { receiptMoney as money, type Receipt, type ReceiptRow } from '@/features/sales/receipt'

import type { DebtCollection } from './api'

/**
 * The receipt of a debt collection (M5 Q3), in the frame of the sales
 * receipt: the orders it paid, oldest first (BR-22), and what is still owed.
 */
export function collectionReceipt(c: DebtCollection): Receipt {
  const rows: ReceiptRow[] = []
  rows.push({ kind: 'title', text: c.store.name })
  if (c.store.address) rows.push({ kind: 'center', text: c.store.address })
  if (c.store.phone) rows.push({ kind: 'center', text: `ĐT: ${c.store.phone}` })
  rows.push({ kind: 'rule' })
  rows.push({ kind: 'center', text: 'BIÊN NHẬN THU NỢ' })
  rows.push({ kind: 'pair', left: 'Ngày thu', right: formatDateTime(c.createdAt) })
  rows.push({ kind: 'text', text: `Người thu: ${c.collectorName}` })
  const phone = c.customer.phone ? ` · ${c.customer.phone}` : ''
  rows.push({ kind: 'text', text: `Khách: ${c.customer.name}${phone}` })
  rows.push({ kind: 'rule' })
  for (const a of c.allocations) {
    rows.push({ kind: 'pair', left: `Trả nợ đơn ${a.orderNumber}`, right: money(a.amount) })
  }
  rows.push({ kind: 'rule' })
  rows.push({ kind: 'pair', left: 'ĐÃ THU', right: money(c.amount), bold: true })
  rows.push({
    kind: 'pair',
    left: c.accountName ? `${payLabel[c.method]} (${c.accountName})` : payLabel[c.method],
    right: money(c.amount),
  })
  rows.push({ kind: 'pair', left: 'Còn nợ', right: money(c.debtAfter) })
  if (c.note) rows.push({ kind: 'text', text: `Ghi chú: ${c.note}` })
  rows.push({ kind: 'rule' })
  rows.push({ kind: 'center', text: 'Cảm ơn quý khách!' })
  const day = c.createdAt.slice(0, 10)
  return {
    rows,
    fileName: `bien-nhan-thu-no-${day}.png`,
    title: `Biên nhận thu nợ ${c.customer.name}`,
  }
}

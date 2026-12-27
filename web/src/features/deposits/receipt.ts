import { payLabel } from '@/features/sales/labels'
import { receiptMoney as money, type Receipt, type ReceiptRow } from '@/features/sales/receipt'
import { formatDateTime } from '@/lib/format/format'

import type { Deposit } from './api'

/**
 * The deposit receipt (UC-19), in the frame of the sales receipt (M4): who
 * left how much to hold which phone. A cancelled one says so.
 */
export function depositReceipt(d: Deposit): Receipt {
  const rows: ReceiptRow[] = []
  rows.push({ kind: 'title', text: d.store.name })
  if (d.store.address) rows.push({ kind: 'center', text: d.store.address })
  if (d.store.phone) rows.push({ kind: 'center', text: `ĐT: ${d.store.phone}` })
  rows.push({ kind: 'rule' })
  rows.push({ kind: 'center', text: 'PHIẾU NHẬN CỌC' })
  rows.push({ kind: 'pair', left: 'Ngày nhận', right: formatDateTime(d.createdAt) })
  rows.push({ kind: 'text', text: `Người nhận: ${d.createdByName}` })
  const phone = d.customer.phone ? ` · ${d.customer.phone}` : ''
  rows.push({ kind: 'text', text: `Khách: ${d.customer.name}${phone}` })
  if (d.cancel) {
    rows.push({ kind: 'stamp', text: 'ĐÃ HỦY' })
    rows.push({
      kind: 'center',
      text: `${formatDateTime(d.cancel.cancelledAt)} · ${d.cancel.reason}`,
    })
  }
  rows.push({ kind: 'rule' })
  rows.push({ kind: 'text', text: d.productName, bold: true })
  rows.push({ kind: 'text', text: `IMEI: ${d.serial}` })
  rows.push({ kind: 'pair', left: 'Giá bán', right: money(d.sellPrice) })
  rows.push({ kind: 'rule' })
  rows.push({ kind: 'pair', left: 'TIỀN CỌC', right: money(d.amount), bold: true })
  rows.push({
    kind: 'pair',
    left: d.accountName ? `${payLabel[d.method]} (${d.accountName})` : payLabel[d.method],
    right: money(d.amount),
  })
  rows.push({
    kind: 'pair',
    left: 'Còn phải trả khi lấy máy',
    right: money(Math.max(d.sellPrice - d.amount, 0)),
  })
  rows.push({ kind: 'rule' })
  rows.push({ kind: 'center', text: 'Máy được giữ cho đến khi lấy hoặc hủy cọc.' })
  return { rows, fileName: `phieu-coc-${d.serial}.png`, title: `Phiếu nhận cọc ${d.customer.name}` }
}

import { formatDate, formatDateTime, formatMoney } from '@/lib/format/format'
import { formatQuantity } from '@/lib/quantity'

import type { Order } from './api'
import { payLabel } from './labels'

/**
 * One row of a receipt. The printed receipt and the shared image draw the
 * same rows, so both always say the same thing (UC-21).
 */
export type ReceiptRow =
  | { kind: 'title'; text: string }
  | { kind: 'center'; text: string }
  | { kind: 'stamp'; text: string }
  | { kind: 'text'; text: string; bold?: boolean }
  | { kind: 'pair'; left: string; right: string; bold?: boolean }
  | { kind: 'rule' }

export type Paper = '58mm' | '80mm'

/** What In and Chia sẻ need: the rows, and the name of the shared image. */
export type Receipt = { rows: ReceiptRow[]; fileName: string; title: string }

/** Thin spaces from Intl would print as boxes on some printers. */
export const receiptMoney = (n: number) => formatMoney(n).replace(/\s/g, ' ')
const money = receiptMoney

/** A business date "2027-12-01" as 01/12/2027. */
export const formatDay = (d: string) => formatDate(`${d}T12:00:00+07:00`)

export function orderReceipt(o: Order): Receipt {
  return { rows: receiptRows(o), fileName: `hoa-don-${o.number}.png`, title: `Hóa đơn ${o.number}` }
}

/**
 * The receipt of an order, from its snapshot only (BR-10): reprinting an
 * old order gives the same receipt. No costs (UC-21).
 */
export function receiptRows(o: Order): ReceiptRow[] {
  const rows: ReceiptRow[] = []
  rows.push({ kind: 'title', text: o.store.name })
  if (o.store.address) rows.push({ kind: 'center', text: o.store.address })
  if (o.store.phone) rows.push({ kind: 'center', text: `ĐT: ${o.store.phone}` })
  rows.push({ kind: 'rule' })
  rows.push({
    kind: 'pair',
    left: `Đơn ${o.number}`,
    right: formatDateTime(o.completedAt ?? o.createdAt),
  })
  rows.push({ kind: 'text', text: `Người bán: ${o.sellerName}` })
  // M5 Q14: the customer as at the sale.
  if (o.customer) {
    const phone = o.customer.phone ? ` · ${o.customer.phone}` : ''
    rows.push({ kind: 'text', text: `Khách: ${o.customer.name}${phone}` })
  }
  if (o.reversal) {
    rows.push({ kind: 'stamp', text: 'ĐÃ HỦY' })
    rows.push({
      kind: 'center',
      text: `${formatDateTime(o.reversal.cancelledAt)} · ${o.reversal.reason}`,
    })
  }
  rows.push({ kind: 'rule' })
  for (const l of o.lines) {
    rows.push({ kind: 'text', text: l.productName, bold: true })
    // M7 plan Q14: the options under the name; their price is in the unit price.
    if (l.options.length > 0) rows.push({ kind: 'text', text: optionText(l.options) })
    rows.push({
      kind: 'pair',
      left: `${formatQuantity(l.quantity)} ${l.unit} × ${money(l.unitPrice)}`,
      right: money(l.lineTotal),
    })
    // M6 plan Q15: the unit and its warranty.
    if (l.serial) rows.push({ kind: 'text', text: `IMEI: ${l.serial}` })
    if (l.warrantyUntil) rows.push({ kind: 'text', text: `BH đến ${formatDay(l.warrantyUntil)}` })
  }
  rows.push({ kind: 'rule' })
  if (o.discountAmount > 0) {
    rows.push({ kind: 'pair', left: 'Tạm tính', right: money(o.subtotal) })
    const pct = o.discount.type === 'PERCENT' ? ` ${String(o.discount.value)}%` : ''
    rows.push({ kind: 'pair', left: `Giảm giá${pct}`, right: `−${money(o.discountAmount)}` })
  }
  rows.push({ kind: 'pair', left: 'TỔNG CỘNG', right: money(o.total), bold: true })
  for (const p of o.payments) {
    rows.push({
      kind: 'pair',
      left: p.accountName ? `${payLabel[p.method]} (${p.accountName})` : payLabel[p.method],
      right: money(p.amount),
    })
    if (p.tendered !== undefined) {
      rows.push({ kind: 'pair', left: 'Khách đưa', right: money(p.tendered) })
      rows.push({ kind: 'pair', left: 'Tiền thối', right: money(p.change) })
    }
  }
  if (o.note) rows.push({ kind: 'text', text: `Ghi chú: ${o.note}` })
  rows.push({ kind: 'rule' })
  rows.push({ kind: 'center', text: 'Cảm ơn quý khách!' })
  return rows
}

const paperKey = 'receipt.paper'

/** The paper width is a setting of this device (UC-21 step 2). */
export function savedPaper(): Paper {
  return localStorage.getItem(paperKey) === '80mm' ? '80mm' : '58mm'
}

export function savePaper(p: Paper) {
  localStorage.setItem(paperKey, p)
}

/** Width in px of the shared image: 576 dots is an 80 mm thermal roll. */
const W = 576
const PAD = 24
const SIZE = 24
const LINE = 32

/** Splits text into lines that fit width, breaking at spaces, or inside a too-long word. */
function wrap(ctx: CanvasRenderingContext2D, text: string, width: number): string[] {
  const out: string[] = []
  let line = ''
  for (const word of text.split(' ')) {
    const next = line ? `${line} ${word}` : word
    if (ctx.measureText(next).width <= width) {
      line = next
      continue
    }
    if (line) out.push(line)
    let rest = word
    while (ctx.measureText(rest).width > width) {
      let n = rest.length
      while (n > 1 && ctx.measureText(rest.slice(0, n)).width > width) n--
      out.push(rest.slice(0, n))
      rest = rest.slice(n)
    }
    line = rest
  }
  if (line) out.push(line)
  return out
}

/** Draws the receipt rows on a canvas: the image shared to Zalo and the like. */
export function drawReceipt(rows: ReceiptRow[]): HTMLCanvasElement {
  const canvas = document.createElement('canvas')
  const font = (bold?: boolean, size = SIZE) =>
    `${bold ? 'bold ' : ''}${String(size)}px system-ui, sans-serif`
  const inner = W - 2 * PAD
  // Two passes: measure the height, then draw.
  const pass = (ctx: CanvasRenderingContext2D, draw: boolean): number => {
    let y = PAD
    const put = (text: string, x: number, align: CanvasTextAlign) => {
      if (!draw) return
      ctx.textAlign = align
      ctx.fillText(text, x, y + SIZE)
    }
    for (const r of rows) {
      switch (r.kind) {
        case 'rule':
          if (draw) ctx.fillRect(PAD, y + LINE / 2, inner, 2)
          y += LINE
          break
        case 'title':
        case 'stamp':
          ctx.font = font(true, r.kind === 'stamp' ? 40 : 30)
          for (const t of wrap(ctx, r.text, inner)) {
            if (draw && r.kind === 'stamp') {
              ctx.strokeRect(PAD + inner / 4, y + 2, inner / 2, 52)
              ctx.textAlign = 'center'
              ctx.fillText(t, W / 2, y + 44)
            } else put(t, W / 2, 'center')
            y += r.kind === 'stamp' ? 60 : 40
          }
          break
        case 'center':
        case 'text':
          ctx.font = font(r.kind === 'text' && r.bold)
          for (const t of wrap(ctx, r.text, inner)) {
            put(t, r.kind === 'center' ? W / 2 : PAD, r.kind === 'center' ? 'center' : 'left')
            y += LINE
          }
          break
        case 'pair': {
          ctx.font = font(r.bold, r.bold ? 28 : SIZE)
          const right = ctx.measureText(r.right).width
          const left = wrap(ctx, r.left, inner - right - 16)
          left.forEach((t, i) => {
            put(t, PAD, 'left')
            if (i === 0) put(r.right, W - PAD, 'right')
            y += r.bold ? 36 : LINE
          })
          break
        }
      }
    }
    return y + PAD
  }
  const measure = document.createElement('canvas').getContext('2d')
  const ctx = canvas.getContext('2d')
  if (!measure || !ctx) return canvas
  canvas.width = W
  canvas.height = pass(measure, false)
  ctx.fillStyle = '#fff'
  ctx.fillRect(0, 0, canvas.width, canvas.height)
  ctx.fillStyle = '#000'
  ctx.strokeStyle = '#000'
  ctx.lineWidth = 3
  pass(ctx, true)
  return canvas
}

/**
 * Shares the receipt image (UC-21 step 4): the system share sheet where the
 * browser can share files, otherwise a PNG download.
 */
export async function shareReceipt(r: Receipt): Promise<'shared' | 'downloaded' | 'cancelled'> {
  const canvas = drawReceipt(r.rows)
  const blob = await new Promise<Blob | null>((resolve) => {
    canvas.toBlob(resolve, 'image/png')
  })
  if (!blob) throw new Error('canvas: no image')
  const name = r.fileName
  const file = new File([blob], name, { type: 'image/png' })
  // Older browsers have no canShare at all, whatever the types say.
  if ('canShare' in navigator && navigator.canShare({ files: [file] })) {
    try {
      await navigator.share({ files: [file], title: r.title })
      return 'shared'
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') return 'cancelled'
      throw err
    }
  }
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.click()
  setTimeout(() => {
    URL.revokeObjectURL(url)
  }, 1000)
  return 'downloaded'
}

/** "L, Trân châu": a line's options as the receipt and the order show them. */
export function optionText(options: { name: string }[]): string {
  return options.map((o) => o.name).join(', ')
}

import { Printer, Share2 } from 'lucide-react'
import { useState } from 'react'
import { createPortal } from 'react-dom'

import { Button } from '@/components/ui/button'

import {
  savePaper,
  savedPaper,
  shareReceipt,
  type Paper,
  type Receipt,
  type ReceiptRow,
} from './receipt'

/**
 * "In" and "Chia sẻ" for a receipt: an order's (UC-21) or a debt
 * collection's (M5 Q3), with the paper width of this device. The receipt
 * sits outside the app's root, shown only when printing.
 */
export function ReceiptActions({
  receipt,
  showPaper = false,
}: {
  receipt: Receipt
  showPaper?: boolean
}) {
  const [paper, setPaper] = useState<Paper>(savedPaper)
  const [shareError, setShareError] = useState<string>()
  return (
    <div className="flex w-full flex-col gap-2">
      <div className="grid grid-cols-2 gap-2">
        <Button
          variant="outline"
          className="h-12 text-base"
          onClick={() => {
            window.print()
          }}
        >
          <Printer aria-hidden /> In
        </Button>
        <Button
          variant="outline"
          className="h-12 text-base"
          onClick={() => {
            setShareError(undefined)
            shareReceipt(receipt).catch(() => {
              setShareError('Không tạo được ảnh, vui lòng thử lại.')
            })
          }}
        >
          <Share2 aria-hidden /> Chia sẻ
        </Button>
      </div>
      {shareError && <p className="text-destructive text-sm">{shareError}</p>}
      {showPaper && (
        <div className="flex items-center gap-2 text-sm" role="radiogroup" aria-label="Khổ giấy in">
          <span className="text-muted-foreground">Khổ giấy</span>
          {(['58mm', '80mm'] as const).map((p) => (
            <button
              key={p}
              type="button"
              role="radio"
              aria-checked={paper === p}
              className={`h-11 rounded-lg border px-3 ${paper === p ? 'border-primary ring-primary ring-2' : ''}`}
              onClick={() => {
                setPaper(p)
                savePaper(p)
              }}
            >
              {p.replace('mm', ' mm')}
            </button>
          ))}
        </div>
      )}
      {createPortal(<PrintedReceipt rows={receipt.rows} paper={paper} />, document.body)}
    </div>
  )
}

/** The receipt as printed: narrow, wrapping long names, no text cut at 58 mm. */
function PrintedReceipt({ rows, paper }: { rows: ReceiptRow[]; paper: Paper }) {
  return (
    <div
      className="receipt-print text-black"
      data-testid="receipt"
      style={{
        width: paper,
        padding: '2mm 3mm',
        boxSizing: 'border-box',
        fontSize: paper === '58mm' ? '11px' : '12px',
        lineHeight: 1.35,
        overflowWrap: 'anywhere',
      }}
    >
      <style>{`@page { size: ${paper} auto; margin: 0 }`}</style>
      {rows.map((r, i) => {
        switch (r.kind) {
          case 'rule':
            return <hr key={i} className="my-1 border-dashed border-black" />
          case 'title':
            return (
              <p key={i} className="text-center text-[1.3em] font-bold">
                {r.text}
              </p>
            )
          case 'stamp':
            return (
              <p
                key={i}
                className="mx-auto my-1 w-fit border-2 border-black px-3 text-center text-[1.6em] font-bold"
              >
                {r.text}
              </p>
            )
          case 'center':
            return (
              <p key={i} className="text-center">
                {r.text}
              </p>
            )
          case 'text':
            return (
              <p key={i} className={r.bold ? 'font-semibold' : ''}>
                {r.text}
              </p>
            )
          case 'pair':
            return (
              <p
                key={i}
                className={`flex justify-between gap-2 ${r.bold ? 'text-[1.15em] font-bold' : ''}`}
              >
                <span className="min-w-0">{r.left}</span>
                <span className="shrink-0 text-right">{r.right}</span>
              </p>
            )
        }
      })}
    </div>
  )
}

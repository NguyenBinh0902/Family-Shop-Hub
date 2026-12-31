import { useEffect, useState } from 'react'

import type { DiscountType, PosOptionGroup, PosProduct } from './api'

/**
 * The till's cart. Quantities are API strings ("2", "0.5"); each line keeps
 * the price shown when it was added, which the server checks (Q1). A
 * serial product has a line per unit, of quantity 1 (UC-18).
 */
export type CartLine = {
  productId: string
  name: string
  unit: string
  unitPrice: number
  quantity: string
  serialUnitId?: string
  serial?: string
  /** UC-10: the options chosen, in the till's order; in unitPrice already. */
  options?: CartOption[]
  /** UC-17: a line saved on an open order keeps its price (M7 Q11). */
  lineNo?: number
}

export type CartOption = { optionId: string; name: string; priceDelta: number }

/**
 * What tells cart lines apart: the unit of a serial line, else the product
 * and its options, in any order (the same dish with other options is
 * another line, M7 plan §6).
 */
export function lineKey(l: CartLine): string {
  if (l.serialUnitId) return l.serialUnitId
  // Two saved lines may be the same dish, after tables are merged.
  return l.lineNo === undefined ? dishKey(l) : `${dishKey(l)}#${String(l.lineNo)}`
}

/** The dish a line is: the product and its options. */
function dishKey(l: CartLine): string {
  const ids = (l.options ?? []).map((o) => o.optionId).sort()
  return ids.length ? `${l.productId}/${ids.join(',')}` : l.productId
}

export type Discount = { type: DiscountType; value: number }

/** Rounds half away from zero, like the server (BR-33). */
export function divRound(num: number, den: number): number {
  const q = Math.trunc(num / den)
  const r = num - q * den
  if (r === 0) return q
  return 2 * Math.abs(r) >= Math.abs(den) ? q + Math.sign(num) * Math.sign(den) : q
}

/** A line's total: quantity × price, rounded to the đồng (BR-33). */
export function lineTotal(l: CartLine): number {
  // Quantities have at most 3 decimals: work in thousandths to stay exact.
  const thousandths = Math.round(Number(l.quantity) * 1000)
  return divRound(thousandths * l.unitPrice, 1000)
}

export function subtotal(lines: CartLine[]): number {
  return lines.reduce((sum, l) => sum + lineTotal(l), 0)
}

/** The discount in đồng; the server has the last word. */
export function discountAmount(sub: number, d: Discount): number {
  if (d.type === 'AMOUNT') return Math.min(d.value, sub)
  if (d.type === 'PERCENT') return divRound(sub * Math.min(d.value, 100), 100)
  return 0
}

/** How many of a product are in the cart, as a number for the tile badge. */
export function countOf(lines: CartLine[], productId: string): number {
  return lines.filter((l) => l.productId === productId).reduce((n, l) => n + Number(l.quantity), 0)
}

/** Adds a unit of a serial product, once (UC-18). */
export function addUnit(
  lines: CartLine[],
  p: PosProduct,
  unit: { id: string; serial: string },
): CartLine[] {
  if (lines.some((l) => l.serialUnitId === unit.id)) return lines
  return [
    ...lines,
    {
      productId: p.id,
      name: p.name,
      unit: p.unit,
      unitPrice: p.sellPrice,
      quantity: '1',
      serialUnitId: unit.id,
      serial: unit.serial,
    },
  ]
}

/** Adds one, as a tap on a tile does, with the options chosen if the dish has any. */
export function addOne(lines: CartLine[], p: PosProduct, options: CartOption[] = []): CartLine[] {
  const line: CartLine = {
    productId: p.id,
    name: p.name,
    unit: p.unit,
    unitPrice: p.sellPrice + options.reduce((sum, o) => sum + o.priceDelta, 0),
    quantity: '1',
    ...(options.length ? { options } : {}),
  }
  // One more of a dish already saved on a table goes on its line.
  const key = dishKey(line)
  const i = lines.findIndex((l) => !l.serialUnitId && dishKey(l) === key)
  if (i < 0) return [...lines, line]
  return setQuantity(lines, lineKey(lines[i]), String(Math.floor(Number(lines[i].quantity)) + 1))
}

/** The options the groups offer, by id, as a cart line keeps them. */
function optionsById(groups: PosOptionGroup[]): Map<string, CartOption> {
  return new Map(
    groups.flatMap((g) =>
      g.options.map((o) => [o.id, { optionId: o.id, name: o.name, priceDelta: o.priceDelta }]),
    ),
  )
}

/** The options chosen in the till's order: by group, then as each group lists them. */
export function chosenOptions(groups: PosOptionGroup[], ids: Set<string>): CartOption[] {
  return [...optionsById(groups).values()].filter((o) => ids.has(o.optionId))
}

/** Sets the quantity of the line with key (lineKey). */
export function setQuantity(lines: CartLine[], key: string, quantity: string): CartLine[] {
  return lines.map((l) => (lineKey(l) === key ? { ...l, quantity } : l))
}

/** Removes the line with key (lineKey). */
export function remove(lines: CartLine[], key: string): CartLine[] {
  return lines.filter((l) => lineKey(l) !== key)
}

/** Takes the catalog's current prices, after the server answered PRICE_CHANGED (Q1). */
export function reprice(lines: CartLine[], products: PosProduct[]): CartLine[] {
  return lines.map((l) => {
    const p = products.find((x) => x.id === l.productId)
    // A saved line keeps the price it was ordered at (M7 Q11).
    if (!p || l.lineNo !== undefined) return l
    // An option no longer offered keeps its old price: the server says why.
    const now = optionsById(p.optionGroups)
    const options = l.options?.map((o) => now.get(o.optionId) ?? o)
    const delta = (options ?? []).reduce((sum, o) => sum + o.priceDelta, 0)
    return { ...l, unitPrice: p.sellPrice + delta, ...(options ? { options } : {}) }
  })
}

/**
 * The cart of one store, kept in sessionStorage so that looking at today's
 * orders and coming back does not empty it. It ends with the browser tab.
 */
export function useCart(storeId: string) {
  const key = `cart:${storeId}`
  const [lines, setLines] = useState<CartLine[]>(() => {
    try {
      return JSON.parse(sessionStorage.getItem(key) ?? '[]') as CartLine[]
    } catch {
      return []
    }
  })
  useEffect(() => {
    sessionStorage.setItem(key, JSON.stringify(lines))
  }, [key, lines])
  return [lines, setLines] as const
}

/** "Đủ tiền" and the next round notes above the amount, e.g. 430.000 → 450.000, 500.000. */
export function cashSuggestions(amount: number): number[] {
  const out = new Set<number>([amount])
  for (const note of [10_000, 50_000, 100_000, 500_000]) {
    const v = Math.ceil(amount / note) * note
    if (v > amount) out.add(v)
  }
  return [...out].sort((a, b) => a - b).slice(0, 4)
}

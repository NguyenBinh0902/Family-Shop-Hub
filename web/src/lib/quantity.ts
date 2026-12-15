/**
 * Quantities travel as decimal strings with up to 3 decimals ("0.5",
 * "2300"), see backend-go.md §7. People type a comma or a dot for the
 * decimal mark; screens show the Vietnamese format "2.300,5".
 */
const quantityPattern = /^\d+([.,]\d{1,3})?$/

/** Turns what was typed into the API form, or undefined if it is not a quantity. */
export function parseQuantityInput(text: string): string | undefined {
  const t = text.trim()
  if (!quantityPattern.test(t)) return undefined
  return t.replace(',', '.')
}

const display = new Intl.NumberFormat('vi-VN', { maximumFractionDigits: 3 })

/** "2300.5" → "2.300,5". The value is exact to 3 decimals, so Number is safe here. */
export function formatQuantity(q: string): string {
  return display.format(Number(q))
}

/** Money typed as digits, dots and spaces allowed: "180.000" → 180000. */
export function parseMoneyInput(text: string): number | undefined {
  const digits = text.replace(/[.\s₫đ]/g, '')
  if (!/^\d+$/.test(digits)) return undefined
  return Number(digits)
}

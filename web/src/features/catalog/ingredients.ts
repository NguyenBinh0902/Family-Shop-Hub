/** An ingredient as typed: the amount stays text until the form is sent. */
export type IngredientRow = { productId: string; quantity: string }

/** The rows as the API takes them, or the index of the first one typed wrong. */
export function ingredientInput(
  rows: IngredientRow[],
  parse: (text: string) => string | undefined,
): { lines: { productId: string; quantity: string }[] } | { bad: number } {
  const lines: { productId: string; quantity: string }[] = []
  for (const [i, r] of rows.entries()) {
    const quantity = parse(r.quantity)
    if (!r.productId || quantity === undefined) return { bad: i }
    lines.push({ productId: r.productId, quantity })
  }
  return { lines }
}

/**
 * Normalizes typed text to Unicode NFC. One device may send "ễ" as a single
 * character and another as a letter plus combining marks; without this the
 * same Vietnamese password would not match (docs/open-questions.md).
 */
export function nfc(value: string): string {
  return value.normalize('NFC')
}

/** Accepts only paths inside this app, so ?next= cannot send people elsewhere. */
export function safeNext(next: string | null): string | null {
  if (!next?.startsWith('/') || next.startsWith('//') || next.startsWith('/\\')) return null
  return next
}

/**
 * Counts characters as the server does (Go's utf8.RuneCountInString counts
 * code points), after NFC, so both sides agree on "at least 8 characters".
 */
export function charCount(value: string): number {
  // Array.from iterates by code point, unlike .length (UTF-16 units).
  return Array.from(nfc(value)).length
}

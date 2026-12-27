/**
 * Normalizes an IMEI or frame number as the server does (M6 plan Q6): no
 * spaces or dashes, upper case. "35 1234-5678" is "3512345678".
 */
export function normalizeSerial(raw: string): string {
  return raw.replace(/[\s-]/g, '').toUpperCase()
}

/** Whether a normalized serial is 4–40 letters and digits. */
export function isSerial(s: string): boolean {
  return /^[A-Z0-9]{4,40}$/.test(s)
}

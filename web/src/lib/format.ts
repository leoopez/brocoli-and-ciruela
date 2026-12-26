/** 0 → "Free", 4000 → "$40", 1550 → "$15.50", in Mexican peso style. */
export function formatPrice(cents: number, currency = 'MXN'): string {
  if (cents === 0) return 'Free'
  const whole = cents % 100 === 0
  return new Intl.NumberFormat('es-MX', {
    style: 'currency',
    currency,
    minimumFractionDigits: whole ? 0 : 2,
    maximumFractionDigits: 2,
  }).format(cents / 100)
}

/** 644 → "640 m", 2992 → "3.0 km", 12400 → "12 km". Never below "10 m". */
export function formatDistance(meters: number): string {
  const rounded = Math.max(10, Math.round(meters / 10) * 10)
  if (rounded < 1000) return `${rounded} m`
  const km = rounded / 1000
  // 9.95 and up would print as "10.0", so switch to whole kilometers there.
  return `${km.toFixed(km < 9.95 ? 1 : 0)} km`
}

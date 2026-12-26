import { expect, it } from 'vitest'
import { formatDistance, formatPrice } from './format'

it('formats distances', () => {
  expect(formatDistance(0)).toBe('10 m')
  expect(formatDistance(644)).toBe('640 m')
  expect(formatDistance(994)).toBe('990 m')
  expect(formatDistance(999)).toBe('1.0 km')
  expect(formatDistance(2992)).toBe('3.0 km')
  expect(formatDistance(9_990)).toBe('10 km')
  expect(formatDistance(12_400)).toBe('12 km')
})

it('formats symbolic prices', () => {
  expect(formatPrice(0)).toBe('Free')
  expect(formatPrice(4000)).toBe('$40')
  expect(formatPrice(1550)).toBe('$15.50')
  expect(formatPrice(100_000)).toBe('$1,000')
})

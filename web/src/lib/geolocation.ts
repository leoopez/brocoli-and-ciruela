export type Position = { lat: number; lng: number }

/** A location problem, with a message a person can act on. */
export class LocationError extends Error {
  constructor(message: string) {
    super(message)
    this.name = 'LocationError'
  }
}

/** Asks the browser for its position, rounded to about 100 m. */
export function locateMe(): Promise<Position> {
  return new Promise((resolve, reject) => {
    if (!('geolocation' in navigator)) {
      reject(new LocationError('Your browser cannot share its location.'))
      return
    }
    navigator.geolocation.getCurrentPosition(
      (pos) => resolve({ lat: round(pos.coords.latitude), lng: round(pos.coords.longitude) }),
      () => reject(new LocationError('Could not get your location. Check that location access is allowed.')),
      { timeout: 10_000, maximumAge: 300_000 },
    )
  })
}

const round = (n: number) => Math.round(n * 1000) / 1000

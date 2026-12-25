// SPDX-License-Identifier: Elastic-2.0

// A day is a string YYYY-MM-DD, as in the API. Arithmetic on it runs in UTC, so that no change of
// the clocks moves a day.

/** Whether the text is a day that exists. */
export function isDay(value: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return false
  const time = Date.parse(`${value}T00:00:00Z`)
  return !Number.isNaN(time) && new Date(time).toISOString().startsWith(value)
}

export function addDays(day: string, count: number): string {
  const date = new Date(`${day}T00:00:00Z`)
  date.setUTCDate(date.getUTCDate() + count)
  return date.toISOString().slice(0, 10)
}

/** The day of a moment in a time zone. An unknown zone falls back to UTC. */
export function dayIn(timeZone: string, moment: Date = new Date()): string {
  let format: Intl.DateTimeFormat
  const options = { year: 'numeric', month: '2-digit', day: '2-digit' } as const
  try {
    format = new Intl.DateTimeFormat('en-US', { ...options, timeZone })
  } catch {
    format = new Intl.DateTimeFormat('en-US', { ...options, timeZone: 'UTC' })
  }
  const parts = Object.fromEntries(format.formatToParts(moment).map((part) => [part.type, part.value]))
  return `${parts.year}-${parts.month}-${parts.day}`
}

/** The IANA zones the browser knows, with the current one and UTC, sorted. */
export function timeZones(current: string): string[] {
  return [...new Set([...Intl.supportedValuesOf('timeZone'), 'UTC', current])].filter(Boolean).sort()
}

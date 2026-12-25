// SPDX-License-Identifier: Elastic-2.0

/** Dates, times and numbers through `Intl` with the active locale, in the time zone of the person. */
export function useFormat() {
  const { locale } = useI18n()
  const session = useSessionStore()

  function format(value: string, options: Intl.DateTimeFormatOptions): string {
    const timeZone = session.me?.time_zone
    let formatter: Intl.DateTimeFormat
    try {
      formatter = new Intl.DateTimeFormat(locale.value, { ...options, timeZone })
    } catch {
      formatter = new Intl.DateTimeFormat(locale.value, options)
    }
    return formatter.format(new Date(value))
  }

  const time = (value: string) => format(value, { timeStyle: 'short' })
  const dateTime = (value: string) => format(value, { dateStyle: 'medium', timeStyle: 'short' })
  /** A day of the API, which has no time zone. */
  const day = (value: string) =>
    new Intl.DateTimeFormat(locale.value, { dateStyle: 'full', timeZone: 'UTC' }).format(
      new Date(`${value}T00:00:00Z`),
    )
  const date = (value: string) => format(value, { dateStyle: 'medium' })
  /** A date of the API, which has no time zone. */
  const calendarDate = (value: string) =>
    new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeZone: 'UTC' }).format(
      new Date(`${value}T00:00:00Z`),
    )
  const number = (value: number) => new Intl.NumberFormat(locale.value).format(value)

  return { time, dateTime, day, date, calendarDate, number }
}

// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { addDays, dayIn, isDay, timeZones } from '../app/utils/dates'

describe('dates', () => {
  it('takes the day of a moment in the time zone of the person', () => {
    const moment = new Date('2026-12-24T23:30:00Z')
    expect(dayIn('Europe/Berlin', moment)).toBe('2026-12-25')
    expect(dayIn('America/New_York', moment)).toBe('2026-12-24')
    expect(dayIn('No/Zone', moment)).toBe('2026-12-24')
  })

  it('goes to the day before and after, across months, years and clock changes', () => {
    expect(addDays('2026-12-31', 1)).toBe('2027-01-01')
    expect(addDays('2026-03-01', -1)).toBe('2026-02-28')
    expect(addDays('2026-03-29', 1)).toBe('2026-03-30')
  })

  it.each(['2026-02-30', '2026-13-01', '26-01-01', 'today', ''])('refuses %j as a day', (value) => {
    expect(isDay(value)).toBe(false)
  })

  it('offers the current zone and UTC', () => {
    expect(timeZones('Europe/Berlin')).toEqual(expect.arrayContaining(['Europe/Berlin', 'UTC']))
  })
})

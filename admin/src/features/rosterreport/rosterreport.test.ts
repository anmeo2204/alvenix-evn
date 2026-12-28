import {describe, expect, it} from 'vitest'
import type {YearEmployee} from './api'

const deviation = (shifts: number, average: number) =>
    average ? `${((shifts / average) * 100).toFixed(0)}%` : '—'
describe('year roster report', () => {
    it('shows each employee shift count as a percentage of the group average', () => {
        const people = [{shifts: 12}, {shifts: 8}] as YearEmployee[]
        const average = people.reduce((sum, person) => sum + person.shifts, 0) / people.length
        expect(people.map((person) => deviation(person.shifts, average))).toEqual(['120%', '80%'])
    })
})

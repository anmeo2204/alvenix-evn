import {describe, expect, it} from 'vitest'
import {parseTsv, shiftColumns, toTsv} from './tsv'

describe('parseTsv', () => {
    it('splits a table pasted from Excel, keeping quoted multi-line cells together', () => {
        const rows = parseTsv('Ngày\t"CA I\nTừ 6h"\tCA II\tCA III\r\n\r\n1 Thg 10\tAn\tBinh\t"Chi ""C"""\n')
        expect(rows).toEqual([
            ['Ngày', 'CA I\nTừ 6h', 'CA II', 'CA III'],
            ['1 Thg 10', 'An', 'Binh', 'Chi "C"'],
        ])
        expect(shiftColumns(rows)).toEqual({header: 0, cols: [1, 2, 3]})
    })
    it('reports no header when the shift columns are missing', () => {
        expect(shiftColumns(parseTsv('An\tBinh\tChi'))).toBeNull()
    })
    it('round-trips through toTsv', () => {
        const rows = [
            ['CA I\nTừ 6h', 'x"y'],
            ['An', 'B\tC'],
        ]
        expect(parseTsv(toTsv(rows))).toEqual(rows)
    })
})

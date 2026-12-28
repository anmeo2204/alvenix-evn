import {render} from '@testing-library/react'
import {describe, expect, it} from 'vitest'
import {SheetModal} from './SheetModal'

const noop = () => {}
const Pair = ({form, confirm}: {form: boolean; confirm: boolean}) => (
    <>
        <SheetModal open={form} onClose={noop}>
            form
        </SheetModal>
        <SheetModal open={confirm} onClose={noop}>
            confirm
        </SheetModal>
    </>
)

describe('SheetModal scroll lock', () => {
    it('unlocks the page once every stacked dialog is closed, whatever the order', () => {
        const {rerender} = render(<Pair form confirm={false} />)
        rerender(<Pair form confirm />)
        expect(document.body.style.overflow).toBe('hidden')
        rerender(<Pair form={false} confirm />) // the form closes first, as after a confirmed import
        expect(document.body.style.overflow).toBe('hidden')
        rerender(<Pair form={false} confirm={false} />)
        expect(document.body.style.overflow).toBe('')
    })
})

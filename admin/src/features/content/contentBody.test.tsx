import {fireEvent, screen, waitFor} from '@testing-library/react'
import {describe, expect, it, vi} from 'vitest'
import {json, renderApp} from '@/test/renderApp'
import {ContentNew} from './ContentForm'

// jsdom cannot drive Tiptap, so the editor is a textarea with the same props contract.
vi.mock('@/components/ui/RichTextEditor', () => ({
    RichTextEditor: (p: {
        value: string
        onChange: (v: string) => void
        disabled?: boolean
        'aria-label'?: string
    }) => (
        <textarea
            aria-label={p['aria-label']}
            disabled={p.disabled}
            value={p.value}
            onChange={(e) => p.onChange(e.target.value)}
        />
    ),
}))

function create(permissions: string[]) {
    return renderApp(<ContentNew />, {
        permissions: permissions as never,
        route: '/contents/new',
        pattern: '/contents/new',
        handler: (path, method) =>
            path === '/contents' && method === 'POST' ? json({id: 'c1'}, 201) : undefined,
    })
}

describe('ContentForm body editor', () => {
    it('normalizes the empty Tiptap document to ""', async () => {
        const {writes} = create(['content.create'])
        fireEvent.change(await screen.findByLabelText('Body'), {target: {value: '<p></p>'}})
        fireEvent.change(screen.getByLabelText('Title'), {target: {value: 'T'}})
        fireEvent.change(screen.getByLabelText('Slug'), {target: {value: 't'}})
        fireEvent.click(screen.getByRole('button', {name: 'Create content'}))
        await waitFor(() => expect(writes).toHaveLength(1))
        expect(writes[0].body).toEqual({title: 'T', slug: 't', body: ''})
    })
    it('sends the editor HTML', async () => {
        const {writes} = create(['content.create'])
        fireEvent.change(await screen.findByLabelText('Body'), {target: {value: '<p>hi</p>'}})
        fireEvent.change(screen.getByLabelText('Title'), {target: {value: 'T'}})
        fireEvent.change(screen.getByLabelText('Slug'), {target: {value: 't'}})
        fireEvent.click(screen.getByRole('button', {name: 'Create content'}))
        await waitFor(() => expect(writes).toHaveLength(1))
        expect((writes[0].body as {body: string}).body).toBe('<p>hi</p>')
    })
})

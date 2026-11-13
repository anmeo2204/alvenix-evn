import {useEffect, useState, type ReactNode} from 'react'
import {EditorContent, useEditor, type Editor} from '@tiptap/react'
import StarterKit from '@tiptap/starter-kit'
import Underline from '@tiptap/extension-underline'
import Link from '@tiptap/extension-link'
import Placeholder from '@tiptap/extension-placeholder'
import TextAlign from '@tiptap/extension-text-align'
import {
    AlignCenter,
    AlignLeft,
    AlignRight,
    Bold,
    Code,
    Heading1,
    Heading2,
    Heading3,
    Italic,
    Link2,
    Link2Off,
    List,
    ListOrdered,
    Quote,
    Redo2,
    RemoveFormatting,
    Strikethrough,
    Underline as UnderlineIcon,
    Undo2,
} from 'lucide-react'
import {Popover} from './Popover'
import {Input} from './Input'
import {Button} from './Button'
import {cn} from '@/lib/cn'

export interface RichTextEditorProps {
    /** Current value as an HTML string. */
    value: string
    onChange: (html: string) => void
    placeholder?: string
    /** Compact toolbar (bold/italic/underline/link/lists) for comments & notes. */
    minimal?: boolean
    disabled?: boolean
    /** View-only: hide the toolbar and lock editing, but render content crisp (no dim). */
    readOnly?: boolean
    invalid?: boolean
    /** Labels for the link popover (add/remove/url/apply). */
    linkLabels?: {add: string; remove: string; url: string; apply: string}
    className?: string
    'aria-label'?: string
}

/** A single token-styled toolbar button. */
function ToolBtn({
    onClick,
    active,
    disabled,
    label,
    children,
}: {
    onClick: () => void
    active?: boolean
    disabled?: boolean
    label: string
    children: ReactNode
}) {
    return (
        <button
            type="button"
            onMouseDown={(e) => e.preventDefault()} // keep the editor selection while clicking
            onClick={onClick}
            disabled={disabled}
            aria-label={label}
            aria-pressed={active}
            title={label}
            className={cn(
                'flex h-8 w-8 items-center justify-center rounded-md transition-colors',
                'disabled:pointer-events-none disabled:opacity-40',
                active
                    ? 'bg-primary/10 text-primary'
                    : 'text-muted-foreground hover:bg-surface-muted hover:text-foreground',
            )}
        >
            {children}
        </button>
    )
}

function Divider() {
    return <span className="mx-0.5 h-5 w-px shrink-0 self-center bg-border" />
}

/** Link add/edit popover anchored to the link toolbar button. */
function LinkControl({
    editor,
    labels,
}: {
    editor: Editor
    labels: NonNullable<RichTextEditorProps['linkLabels']>
}) {
    const [url, setUrl] = useState('')
    const active = editor.isActive('link')

    return (
        <Popover
            align="start"
            portal
            trigger={
                <button
                    type="button"
                    onMouseDown={(e) => e.preventDefault()}
                    onClick={() => setUrl(editor.getAttributes('link').href ?? '')}
                    aria-label={labels.add}
                    aria-pressed={active}
                    title={labels.add}
                    className={cn(
                        'flex h-8 w-8 items-center justify-center rounded-md transition-colors',
                        active
                            ? 'bg-primary/10 text-primary'
                            : 'text-muted-foreground hover:bg-surface-muted hover:text-foreground',
                    )}
                >
                    <Link2 className="h-4 w-4" />
                </button>
            }
        >
            {(close) => (
                <div className="w-64 space-y-2 p-3">
                    <Input
                        autoFocus
                        value={url}
                        onChange={(e) => setUrl(e.target.value)}
                        placeholder={labels.url}
                        onKeyDown={(e) => {
                            if (e.key === 'Enter') {
                                e.preventDefault()
                                if (url)
                                    editor.chain().focus().extendMarkRange('link').setLink({href: url}).run()
                                close()
                            }
                        }}
                    />
                    <div className="flex justify-between gap-2">
                        <Button
                            size="sm"
                            variant="ghost"
                            disabled={!active}
                            onClick={() => {
                                editor.chain().focus().extendMarkRange('link').unsetLink().run()
                                close()
                            }}
                        >
                            <Link2Off className="h-4 w-4" />
                            {labels.remove}
                        </Button>
                        <Button
                            size="sm"
                            onClick={() => {
                                if (url)
                                    editor.chain().focus().extendMarkRange('link').setLink({href: url}).run()
                                close()
                            }}
                        >
                            {labels.apply}
                        </Button>
                    </div>
                </div>
            )}
        </Popover>
    )
}

/**
 * Rich-text editor built on Tiptap (MIT, headless) with a token-styled toolbar so it re-skins and
 * dark-modes like the rest of the app. Controlled via an HTML `value`. Content styling lives in
 * `_editor.scss` (`.rte .ProseMirror`).
 */
export function RichTextEditor({
    value,
    onChange,
    placeholder,
    minimal,
    disabled,
    readOnly,
    invalid,
    linkLabels = {add: 'Add link', remove: 'Remove', url: 'https://example.com', apply: 'Apply'},
    className,
    'aria-label': ariaLabel,
}: RichTextEditorProps) {
    const editor = useEditor({
        immediatelyRender: false,
        editable: !disabled && !readOnly,
        extensions: [
            StarterKit,
            Underline,
            Link.configure({
                openOnClick: false,
                autolink: true,
                HTMLAttributes: {rel: 'noopener noreferrer'},
            }),
            Placeholder.configure({placeholder: placeholder ?? ''}),
            TextAlign.configure({types: ['heading', 'paragraph']}),
        ],
        content: value,
        editorProps: {attributes: {'aria-label': ariaLabel ?? '', role: 'textbox', 'aria-multiline': 'true'}},
        onUpdate: ({editor}) => onChange(editor.getHTML()),
    })

    // Sync external value changes in (won't fire on our own typing — value already equals getHTML).
    useEffect(() => {
        if (editor && value !== editor.getHTML()) editor.commands.setContent(value, false)
    }, [value, editor])

    useEffect(() => {
        editor?.setEditable(!disabled && !readOnly)
    }, [disabled, readOnly, editor])

    if (!editor) return null

    return (
        <div
            className={cn(
                'rte overflow-hidden rounded-lg border bg-surface transition-colors',
                !readOnly && 'focus-within:ring-2 focus-within:ring-ring',
                invalid ? 'border-danger' : 'border-border',
                disabled && 'pointer-events-none opacity-60',
                className,
            )}
        >
            {!readOnly && (
                <div className="flex flex-wrap items-center gap-0.5 border-b border-border bg-surface-muted/50 p-1.5">
                    <ToolBtn
                        label="Bold"
                        active={editor.isActive('bold')}
                        onClick={() => editor.chain().focus().toggleBold().run()}
                    >
                        <Bold className="h-4 w-4" />
                    </ToolBtn>
                    <ToolBtn
                        label="Italic"
                        active={editor.isActive('italic')}
                        onClick={() => editor.chain().focus().toggleItalic().run()}
                    >
                        <Italic className="h-4 w-4" />
                    </ToolBtn>
                    <ToolBtn
                        label="Underline"
                        active={editor.isActive('underline')}
                        onClick={() => editor.chain().focus().toggleUnderline().run()}
                    >
                        <UnderlineIcon className="h-4 w-4" />
                    </ToolBtn>
                    {!minimal && (
                        <ToolBtn
                            label="Strikethrough"
                            active={editor.isActive('strike')}
                            onClick={() => editor.chain().focus().toggleStrike().run()}
                        >
                            <Strikethrough className="h-4 w-4" />
                        </ToolBtn>
                    )}

                    {!minimal && (
                        <>
                            <Divider />
                            <ToolBtn
                                label="Heading 1"
                                active={editor.isActive('heading', {level: 1})}
                                onClick={() => editor.chain().focus().toggleHeading({level: 1}).run()}
                            >
                                <Heading1 className="h-4 w-4" />
                            </ToolBtn>
                            <ToolBtn
                                label="Heading 2"
                                active={editor.isActive('heading', {level: 2})}
                                onClick={() => editor.chain().focus().toggleHeading({level: 2}).run()}
                            >
                                <Heading2 className="h-4 w-4" />
                            </ToolBtn>
                            <ToolBtn
                                label="Heading 3"
                                active={editor.isActive('heading', {level: 3})}
                                onClick={() => editor.chain().focus().toggleHeading({level: 3}).run()}
                            >
                                <Heading3 className="h-4 w-4" />
                            </ToolBtn>
                        </>
                    )}

                    <Divider />
                    <ToolBtn
                        label="Bullet list"
                        active={editor.isActive('bulletList')}
                        onClick={() => editor.chain().focus().toggleBulletList().run()}
                    >
                        <List className="h-4 w-4" />
                    </ToolBtn>
                    {!minimal && (
                        <ToolBtn
                            label="Numbered list"
                            active={editor.isActive('orderedList')}
                            onClick={() => editor.chain().focus().toggleOrderedList().run()}
                        >
                            <ListOrdered className="h-4 w-4" />
                        </ToolBtn>
                    )}
                    {!minimal && (
                        <>
                            <ToolBtn
                                label="Quote"
                                active={editor.isActive('blockquote')}
                                onClick={() => editor.chain().focus().toggleBlockquote().run()}
                            >
                                <Quote className="h-4 w-4" />
                            </ToolBtn>
                            <ToolBtn
                                label="Code block"
                                active={editor.isActive('codeBlock')}
                                onClick={() => editor.chain().focus().toggleCodeBlock().run()}
                            >
                                <Code className="h-4 w-4" />
                            </ToolBtn>
                        </>
                    )}

                    <Divider />
                    <LinkControl editor={editor} labels={linkLabels} />

                    {!minimal && (
                        <>
                            <Divider />
                            <ToolBtn
                                label="Align left"
                                active={editor.isActive({textAlign: 'left'})}
                                onClick={() => editor.chain().focus().setTextAlign('left').run()}
                            >
                                <AlignLeft className="h-4 w-4" />
                            </ToolBtn>
                            <ToolBtn
                                label="Align center"
                                active={editor.isActive({textAlign: 'center'})}
                                onClick={() => editor.chain().focus().setTextAlign('center').run()}
                            >
                                <AlignCenter className="h-4 w-4" />
                            </ToolBtn>
                            <ToolBtn
                                label="Align right"
                                active={editor.isActive({textAlign: 'right'})}
                                onClick={() => editor.chain().focus().setTextAlign('right').run()}
                            >
                                <AlignRight className="h-4 w-4" />
                            </ToolBtn>
                            <ToolBtn
                                label="Clear formatting"
                                onClick={() => editor.chain().focus().unsetAllMarks().clearNodes().run()}
                            >
                                <RemoveFormatting className="h-4 w-4" />
                            </ToolBtn>
                        </>
                    )}

                    <Divider />
                    <ToolBtn
                        label="Undo"
                        disabled={!editor.can().undo()}
                        onClick={() => editor.chain().focus().undo().run()}
                    >
                        <Undo2 className="h-4 w-4" />
                    </ToolBtn>
                    <ToolBtn
                        label="Redo"
                        disabled={!editor.can().redo()}
                        onClick={() => editor.chain().focus().redo().run()}
                    >
                        <Redo2 className="h-4 w-4" />
                    </ToolBtn>
                </div>
            )}

            <EditorContent editor={editor} />
        </div>
    )
}

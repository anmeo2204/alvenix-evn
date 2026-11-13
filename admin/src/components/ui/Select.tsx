import {useMemo} from 'react'
import ReactSelect, {type GroupBase, type MultiValue, type SingleValue, type StylesConfig} from 'react-select'
import type {InputSize} from './Input'
import {cn} from '@/lib/cn'

export interface SelectOption {
    value: string
    label: string
    isDisabled?: boolean
}

interface BaseSelectProps {
    options: SelectOption[]
    placeholder?: string
    invalid?: boolean
    disabled?: boolean
    isSearchable?: boolean
    size?: InputSize
    id?: string
    name?: string
    className?: string
    'aria-label'?: string
}

interface SingleSelectProps extends BaseSelectProps {
    isMulti?: false
    /** Controlled selected value. */
    value?: string
    /** Uncontrolled initial value. */
    defaultValue?: string
    onChange?: (value: string) => void
}

interface MultiSelectProps extends BaseSelectProps {
    isMulti: true
    value?: string[]
    defaultValue?: string[]
    onChange?: (value: string[]) => void
}

export type SelectProps = SingleSelectProps | MultiSelectProps

/**
 * Control height + Emotion font-size per size (font-size must be set via `styles`; see below).
 * Single-selects get an exact height so they line up with inputs/buttons of the same size; multi-selects
 * keep a min-height so the control can grow as tag chips wrap onto new lines.
 */
const SIZE_CONTROL_SINGLE: Record<InputSize, string> = {sm: 'h-8', md: 'h-10', lg: 'h-12'}
const SIZE_CONTROL_MULTI: Record<InputSize, string> = {sm: 'min-h-8', md: 'min-h-10', lg: 'min-h-12'}
const SIZE_FONT: Record<InputSize, string> = {sm: '0.75rem', md: '0.875rem', lg: '1rem'}
/**
 * react-select hard-codes an inline `minHeight: 38px` on the control that survives `unstyled` (only the
 * *visual* styles are stripped), which overrides our Tailwind `h-*`/`min-h-*`. Re-assert the per-size
 * height inline so single-selects match same-size Inputs/Buttons (sm 2rem / md 2.5rem / lg 3rem).
 */
const SIZE_MIN_H: Record<InputSize, string> = {sm: '2rem', md: '2.5rem', lg: '3rem'}

/**
 * `unstyled` + `classNames` handles layout/colors via tokens, but two things need the `styles` prop:
 * the portal z-index, and the font-size — Tailwind v4 emits `text-sm` in an `@layer`, which
 * react-select's *unlayered* Emotion classes override on the portaled menu. Setting `fontSize` here
 * (Emotion, unlayered) wins, so the control and menu options match the theme's field text.
 */
function makeSelectStyles(size: InputSize): StylesConfig<SelectOption, boolean, GroupBase<SelectOption>> {
    const fontSize = SIZE_FONT[size]
    return {
        menuPortal: (base) => ({...base, zIndex: 60}),
        control: (base) => ({...base, fontSize, minHeight: SIZE_MIN_H[size]}),
        menu: (base) => ({...base, fontSize}),
    }
}

/**
 * React-driven select built on `react-select` (no native `<select>`). Fully themed with the design
 * tokens via the `classNames` API + `unstyled`, so it re-skins and dark-modes automatically. The
 * menu is portaled to `<body>` so it isn't clipped inside scrollable containers (e.g. the Modal).
 * Single-select by default; pass `isMulti` for a tag-style multi-select (value/onChange become arrays).
 */
export function Select(props: SelectProps) {
    const {
        options,
        placeholder,
        invalid,
        disabled,
        isSearchable = false,
        size = 'md',
        id,
        name,
        className,
        'aria-label': ariaLabel,
    } = props
    const isMulti = props.isMulti === true
    const selectStyles = useMemo(() => makeSelectStyles(size), [size])

    const resolve = (v: string | string[] | undefined) => {
        if (v === undefined) return undefined
        if (Array.isArray(v)) return options.filter((o) => v.includes(o.value))
        return options.find((o) => o.value === v) ?? null
    }
    const selected = useMemo(() => resolve(props.value), [options, props.value]) // eslint-disable-line react-hooks/exhaustive-deps
    const defaultSelected = useMemo(() => resolve(props.defaultValue), [options, props.defaultValue]) // eslint-disable-line react-hooks/exhaustive-deps

    const handleChange = (opt: MultiValue<SelectOption> | SingleValue<SelectOption>) => {
        if (isMulti) {
            ;(props.onChange as ((v: string[]) => void) | undefined)?.(
                (opt as MultiValue<SelectOption>).map((o) => o.value),
            )
        } else {
            ;(props.onChange as ((v: string) => void) | undefined)?.(
                (opt as SingleValue<SelectOption>)?.value ?? '',
            )
        }
    }

    return (
        <ReactSelect<SelectOption, boolean>
            inputId={id}
            name={name}
            aria-label={ariaLabel}
            aria-invalid={invalid || undefined}
            isMulti={isMulti}
            options={options}
            value={selected}
            defaultValue={defaultSelected}
            onChange={handleChange}
            placeholder={placeholder}
            isDisabled={disabled}
            isSearchable={isSearchable}
            isOptionDisabled={(o) => Boolean(o.isDisabled)}
            unstyled
            menuPortalTarget={typeof document !== 'undefined' ? document.body : undefined}
            menuPlacement="auto"
            styles={selectStyles}
            className={className}
            classNames={{
                control: ({isFocused}) =>
                    cn(
                        'flex cursor-pointer items-center rounded-lg border bg-surface pl-3 pr-2 text-foreground transition-colors',
                        isMulti ? SIZE_CONTROL_MULTI[size] : SIZE_CONTROL_SINGLE[size],
                        isFocused
                            ? 'ring-2 ring-ring ring-offset-2 ring-offset-background'
                            : 'hover:border-muted-foreground/40',
                        invalid ? 'border-danger ring-2 ring-danger/30' : 'border-border',
                    ),
                valueContainer: () => 'gap-1',
                placeholder: () => 'text-muted-foreground',
                singleValue: () => 'text-foreground',
                input: () => 'text-foreground',
                multiValue: () => 'my-0.5 overflow-hidden rounded-md bg-surface-muted',
                multiValueLabel: () => 'px-1.5 py-0.5 text-xs text-foreground',
                multiValueRemove: () =>
                    'px-1 text-muted-foreground transition-colors hover:bg-danger/10 hover:text-danger',
                indicatorSeparator: () => 'hidden',
                dropdownIndicator: () => 'px-1 text-muted-foreground',
                clearIndicator: () => 'px-1 text-muted-foreground hover:text-foreground',
                // `rs-portal` marks the body-portaled menu so useDismiss treats clicks inside it as
                // "inside" — otherwise picking an option inside a Popover/Dropdown closes the parent.
                menuPortal: () => 'rs-portal',
                menu: () => 'mt-2 overflow-hidden rounded-xl border border-border bg-surface shadow-xl',
                menuList: () => 'p-1.5',
                option: ({isFocused, isSelected, isDisabled}) =>
                    cn(
                        'cursor-pointer rounded-lg px-2.5 py-2 text-sm transition-colors',
                        isSelected
                            ? 'bg-primary/10 font-medium text-primary'
                            : isFocused
                              ? 'bg-surface-muted text-foreground'
                              : 'text-foreground',
                        isDisabled && 'cursor-not-allowed opacity-40',
                    ),
                noOptionsMessage: () => 'px-2.5 py-2 text-sm text-muted-foreground',
            }}
        />
    )
}

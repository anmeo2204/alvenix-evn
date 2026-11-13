import {useMemo, useState} from 'react'
import CreatableSelect from 'react-select/creatable'
import type {GroupBase, SingleValue, StylesConfig} from 'react-select'
import {cn} from '@/lib/cn'

export interface ComboboxOption {
    value: string
    label: string
}

export interface ComboboxProps {
    options: ComboboxOption[]
    value?: string
    onChange: (value: string) => void
    placeholder?: string
    /** Prefix shown on the "create new" row, e.g. "Create". */
    createLabel?: string
    invalid?: boolean
    disabled?: boolean
    id?: string
    name?: string
    className?: string
    'aria-label'?: string
}

const comboStyles: StylesConfig<ComboboxOption, false, GroupBase<ComboboxOption>> = {
    menuPortal: (base) => ({...base, zIndex: 60}),
    control: (base) => ({...base, fontSize: '0.875rem'}),
    menu: (base) => ({...base, fontSize: '0.875rem'}),
}

/** Searchable single-select that can also **create** a new option on the fly (autocomplete + add). */
export function Combobox({
    options,
    value,
    onChange,
    placeholder,
    createLabel,
    invalid,
    disabled,
    id,
    name,
    className,
    'aria-label': ariaLabel,
}: ComboboxProps) {
    const [created, setCreated] = useState<ComboboxOption[]>([])
    const all = useMemo(() => [...options, ...created], [options, created])
    const selected = useMemo(() => all.find((o) => o.value === value) ?? null, [all, value])

    return (
        <CreatableSelect<ComboboxOption, false>
            inputId={id}
            name={name}
            aria-label={ariaLabel}
            aria-invalid={invalid || undefined}
            options={all}
            value={selected}
            placeholder={placeholder}
            isDisabled={disabled}
            isClearable
            onChange={(opt: SingleValue<ComboboxOption>) => onChange(opt?.value ?? '')}
            onCreateOption={(label) => {
                const opt = {value: label, label}
                setCreated((c) => [...c, opt])
                onChange(label)
            }}
            formatCreateLabel={(input) => (createLabel ? `${createLabel} "${input}"` : `"${input}"`)}
            unstyled
            menuPortalTarget={typeof document !== 'undefined' ? document.body : undefined}
            menuPlacement="auto"
            styles={comboStyles}
            className={className}
            classNames={{
                control: ({isFocused}) =>
                    cn(
                        'min-h-10 cursor-text rounded-lg border bg-surface pl-3 pr-2 text-foreground transition-colors',
                        isFocused
                            ? 'ring-2 ring-ring ring-offset-2 ring-offset-background'
                            : 'hover:border-muted-foreground/40',
                        invalid ? 'border-danger ring-2 ring-danger/30' : 'border-border',
                    ),
                valueContainer: () => 'gap-1',
                placeholder: () => 'text-muted-foreground',
                singleValue: () => 'text-foreground',
                input: () => 'text-foreground',
                indicatorSeparator: () => 'hidden',
                dropdownIndicator: () => 'px-1 text-muted-foreground',
                clearIndicator: () => 'px-1 text-muted-foreground hover:text-foreground',
                menu: () => 'mt-2 overflow-hidden rounded-xl border border-border bg-surface shadow-xl',
                menuList: () => 'p-1.5',
                option: ({isFocused, isSelected}) =>
                    cn(
                        'cursor-pointer rounded-lg px-2.5 py-2 text-sm transition-colors',
                        isSelected
                            ? 'bg-primary/10 font-medium text-primary'
                            : isFocused
                              ? 'bg-surface-muted text-foreground'
                              : 'text-foreground',
                    ),
                noOptionsMessage: () => 'px-2.5 py-2 text-sm text-muted-foreground',
            }}
        />
    )
}

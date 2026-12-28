import {forwardRef, type ReactNode} from 'react'
import ReactDatePicker from 'react-datepicker'
import {vi} from 'date-fns/locale/vi'
import {useTranslation} from 'react-i18next'
import {Calendar} from 'lucide-react'
import {cn} from '@/lib/cn'

/** Shared fieldBase-styled trigger used by the date/time pickers (react-datepicker `customInput`). */
export const PickerTrigger = forwardRef<
    HTMLButtonElement,
    {
        value?: string
        onClick?: () => void
        placeholder?: string
        disabled?: boolean
        invalid?: boolean
        id?: string
        icon?: ReactNode
        size?: 'sm' | 'md'
    }
>(({value, onClick, placeholder, disabled, invalid, id, icon, size = 'md'}, ref) => (
    <button
        type="button"
        ref={ref}
        id={id}
        onClick={onClick}
        disabled={disabled}
        aria-invalid={invalid || undefined}
        className={cn(
            'flex w-full items-center gap-2 rounded-lg border bg-surface text-left text-foreground transition-colors',
            size === 'sm' ? 'h-8 px-2.5 text-xs' : 'h-10 px-3 text-sm',
            'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background',
            'disabled:pointer-events-none disabled:opacity-50',
            invalid ? 'border-danger' : 'border-border hover:border-muted-foreground/40',
        )}
    >
        {icon}
        <span className={cn('flex-1 truncate', !value && 'text-muted-foreground')}>
            {value || placeholder}
        </span>
    </button>
))
PickerTrigger.displayName = 'PickerTrigger'

/** react-datepicker renders its popper in this body-level portal so it escapes panel/modal
 *  `overflow-hidden` (e.g. the Collapse wrapping panel bodies). The lib creates the node. */
export const DATEPICKER_PORTAL = 'datepicker-portal'

export interface DatePickerProps {
    value: Date | null
    onChange: (date: Date | null) => void
    min?: Date
    max?: Date
    /** date-fns format string; defaults adapt to the variant. */
    dateFormat?: string
    /** Also select a time (date + time). */
    showTime?: boolean
    /** Month/year-only picker. */
    monthYear?: boolean
    /** Render the calendar inline (no trigger input). */
    inline?: boolean
    timeIntervals?: number
    placeholder?: string
    invalid?: boolean
    disabled?: boolean
    id?: string
    className?: string
}

/** Calendar date picker (react-datepicker) themed to design tokens via `_datepicker.scss`. */
export function DatePicker({
    value,
    onChange,
    min,
    max,
    dateFormat,
    showTime,
    monthYear,
    inline,
    timeIntervals = 15,
    placeholder,
    invalid,
    disabled,
    id,
    className,
}: DatePickerProps) {
    const {i18n} = useTranslation()
    const format = dateFormat ?? (monthYear ? 'MMM yyyy' : showTime ? 'PP p' : 'PP')
    return (
        <ReactDatePicker
            selected={value}
            // Month and weekday names follow the UI language (date-fns locale object, no global registration).
            locale={i18n.language.startsWith('vi') ? vi : undefined}
            onChange={onChange}
            minDate={min}
            maxDate={max}
            dateFormat={format}
            showTimeSelect={showTime}
            showMonthYearPicker={monthYear}
            timeIntervals={timeIntervals}
            inline={inline}
            disabled={disabled}
            placeholderText={placeholder}
            portalId={inline ? undefined : DATEPICKER_PORTAL}
            popperPlacement="bottom-start"
            popperClassName="dp-popper"
            wrapperClassName={cn('block w-full', className)}
            customInput={
                inline ? undefined : (
                    <PickerTrigger
                        placeholder={placeholder}
                        invalid={invalid}
                        id={id}
                        icon={<Calendar className="h-4 w-4 shrink-0 text-muted-foreground" />}
                    />
                )
            }
        />
    )
}

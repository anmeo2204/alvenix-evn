import ReactDatePicker from 'react-datepicker'
import {CalendarRange} from 'lucide-react'
import {DATEPICKER_PORTAL, PickerTrigger} from './DatePicker'
import {cn} from '@/lib/cn'

export type DateRange = [Date | null, Date | null]

export interface DateRangePickerProps {
    value: DateRange
    onChange: (range: DateRange) => void
    min?: Date
    max?: Date
    dateFormat?: string
    monthsShown?: number
    placeholder?: string
    invalid?: boolean
    disabled?: boolean
    id?: string
    className?: string
    size?: 'sm' | 'md'
}

/** Start–end date range picker (react-datepicker `selectsRange`), themed via `_datepicker.scss`. */
export function DateRangePicker({
    value,
    onChange,
    min,
    max,
    dateFormat = 'PP',
    monthsShown = 2,
    placeholder,
    invalid,
    disabled,
    id,
    className,
    size = 'md',
}: DateRangePickerProps) {
    const [start, end] = value
    return (
        <ReactDatePicker
            selectsRange
            startDate={start ?? undefined}
            endDate={end ?? undefined}
            onChange={(range) => onChange(range as DateRange)}
            minDate={min}
            maxDate={max}
            dateFormat={dateFormat}
            monthsShown={monthsShown}
            disabled={disabled}
            placeholderText={placeholder}
            portalId={DATEPICKER_PORTAL}
            popperPlacement="bottom-start"
            popperClassName="dp-popper"
            wrapperClassName={cn('block w-full', className)}
            customInput={
                <PickerTrigger
                    placeholder={placeholder}
                    invalid={invalid}
                    id={id}
                    size={size}
                    icon={<CalendarRange className="h-4 w-4 shrink-0 text-muted-foreground" />}
                />
            }
        />
    )
}

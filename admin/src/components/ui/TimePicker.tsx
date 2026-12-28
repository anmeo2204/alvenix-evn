import ReactDatePicker from 'react-datepicker'
import {Clock} from 'lucide-react'
import {DATEPICKER_PORTAL, PickerTrigger} from './DatePicker'
import {cn} from '@/lib/cn'

export interface TimePickerProps {
    value: Date | null
    onChange: (date: Date | null) => void
    /** Minutes between options (react-datepicker `timeIntervals`). */
    minuteStep?: number
    /** date-fns time format (default localized "p", e.g. "2:30 PM"). */
    timeFormat?: string
    placeholder?: string
    invalid?: boolean
    disabled?: boolean
    id?: string
    className?: string
}

/** Time-only picker (react-datepicker), themed via `_datepicker.scss`. */
export function TimePicker({
    value,
    onChange,
    minuteStep = 15,
    timeFormat = 'p',
    placeholder = '--:--',
    invalid,
    disabled,
    id,
    className,
}: TimePickerProps) {
    return (
        <ReactDatePicker
            selected={value}
            onChange={onChange}
            showTimeSelect
            showTimeSelectOnly
            timeIntervals={minuteStep}
            dateFormat={timeFormat}
            disabled={disabled}
            placeholderText={placeholder}
            portalId={DATEPICKER_PORTAL}
            popperPlacement="bottom-start"
            popperClassName="dp-popper dp-time-only"
            wrapperClassName={cn('block w-full', className)}
            customInput={
                <PickerTrigger
                    placeholder={placeholder}
                    invalid={invalid}
                    id={id}
                    icon={<Clock className="h-4 w-4 shrink-0 text-muted-foreground" />}
                />
            }
        />
    )
}

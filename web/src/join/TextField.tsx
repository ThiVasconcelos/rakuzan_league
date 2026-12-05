import type { InputHTMLAttributes } from 'react'

interface Props extends Omit<InputHTMLAttributes<HTMLInputElement>, 'id' | 'value' | 'onChange'> {
  id: string
  label: string
  value: string
  onChange: (value: string) => void
  hint?: string
  error?: string | null // replaces the hint while set
}

// A labelled text input with its hint, or the error that replaces it, linked
// with aria-describedby (design-manual → Form controls).
export function TextField({ id, label, value, onChange, hint, error, ...input }: Props) {
  const note = error ?? hint
  return (
    <div className="field">
      <label className="field__label" htmlFor={id}>
        {label}
      </label>
      <input
        {...input}
        className="input"
        id={id}
        value={value}
        aria-invalid={error ? true : undefined}
        aria-describedby={note ? `${id}-note` : undefined}
        onChange={(event) => onChange(event.target.value)}
      />
      {note && (
        <span className={error ? 'field__error' : 'field__hint'} id={`${id}-note`} role={error ? 'alert' : undefined}>
          {note}
        </span>
      )}
    </div>
  )
}

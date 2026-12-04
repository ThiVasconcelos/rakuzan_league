// The calendar's game-day marker: our own drawing (design-manual → Basketball).
// Always decorative — the element it sits in carries the text.
export function Basketball({ size }: { size?: 'sm' | 'lg' }) {
  return (
    <svg className={size ? `ball ball--${size}` : 'ball'} viewBox="0 0 24 24" aria-hidden="true">
      <circle className="ball__body" cx="12" cy="12" r="11" />
      <path className="ball__seam" d="M12 1v22M1 12h22M4.2 4.2c4 3.8 4 11.8 0 15.6M19.8 4.2c-4 3.8-4 11.8 0 15.6" />
      <circle className="ball__seam" cx="12" cy="12" r="11" />
    </svg>
  )
}

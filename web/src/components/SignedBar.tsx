import { tone } from '../format'

export function SignedBar({
  value,
  max,
  inverse = false,
}: {
  value: number
  max: number
  inverse?: boolean
}) {
  const width = Math.min(50, max > 0 ? (Math.abs(value) / max) * 50 : 0)
  const valueTone = inverse ? (value > 0 ? 'neg' : value < 0 ? 'pos' : 'flat') : tone(value)
  return (
    <span className="signed-bar" aria-hidden="true">
      <span className="signed-zero" />
      <span
        className={`signed-fill tone-${valueTone}`}
        style={{ left: value >= 0 ? '50%' : `${50 - width}%`, width: `${width}%` }}
      />
    </span>
  )
}

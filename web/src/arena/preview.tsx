import { useId } from 'react'
import { championIcon } from '../players/card'
import { champColor } from './scene'

// A little animation of the champion's special beside its description in
// the lobby (the user, 2026-12-07: "uma pequena animação mostrando a ult
// dos campeões quando seleciona"): inline SVG, CSS keyframes, the
// champion's colour; under reduced motion it holds the last frame. The
// puppet is the same shape as on the stage: a round body on two feet.

const W = 160
const H = 80

function Puppet({ x, y, color, className, style }: { x: number; y: number; color: string; className?: string; style?: React.CSSProperties }) {
  return (
    <g className={className} style={style} transform={`translate(${x} ${y})`}>
      <circle r="9" fill={color} />
      <rect x="-8" y="8" width="5" height="4" rx="1" fill={color} />
      <rect x="3" y="8" width="5" height="4" rx="1" fill={color} />
    </g>
  )
}

// The caster: the champion's icon as the head (clipped round, rimmed in
// the champion's colour) on the same two feet.
function Hero({ x, y, champion, clip, spin }: { x: number; y: number; champion: string; clip: string; spin?: boolean }) {
  const color = champColor(champion)
  return (
    <g transform={`translate(${x} ${y})`}>
      <rect x="-8" y="8" width="5" height="4" rx="1" fill={color} />
      <rect x="3" y="8" width="5" height="4" rx="1" fill={color} />
      <g className={spin ? 'arena__preview-icon-spin' : undefined} style={{ transformOrigin: '0px 0px' }}>
        <circle r="12" fill={color} />
        <image href={championIcon(champion)} x="-11" y="-11" width="22" height="22" clipPath={`url(#${clip})`} />
      </g>
    </g>
  )
}

// A victim: a grey puppet that keels over and fades when the special
// lands (the keyframes are timed by the scene's class).
function Victim({ x, y, className }: { x: number; y: number; className: string }) {
  return <Puppet x={x} y={y} color="#9aa0a6" className={className} style={{ transformOrigin: `${x}px ${y + 12}px` }} />
}

export function SpecialPreview({ champion }: { champion: string }) {
  const color = champColor(champion)
  const view = `0 0 ${W} ${H}`
  const clip = useId()
  const defs = (
    <defs>
      <clipPath id={clip}>
        <circle r="11" />
      </clipPath>
    </defs>
  )
  switch (champion) {
    case 'Garen':
      // The spin: his icon whirls with a blade ring around it; a
      // boomerang meets the ring and bounces back; a passer-by touches it
      // and drops (the user, 2026-12-07: "o ícone girando e rebatendo
      // boomerang e batendo em alguém e matando").
      return (
        <svg className="arena__preview" viewBox={view} aria-hidden="true">
          {defs}
          <Victim x={140} y={40} className="arena__preview-victim arena__preview-victim--garen" />
          <Hero x={80} y={40} champion={champion} clip={clip} spin />
          <g className="arena__preview-spin" style={{ transformOrigin: '80px 40px' }}>
            <path d="M80 14 L86 28 L80 26 L74 28 Z" fill="#dfe6ff" />
            <path d="M106 40 L92 46 L94 40 L92 34 Z" fill="#dfe6ff" />
            <path d="M80 66 L74 52 L80 54 L86 52 Z" fill="#dfe6ff" />
            <path d="M54 40 L68 34 L66 40 L68 46 Z" fill="#dfe6ff" />
          </g>
          <circle className="arena__preview-boom arena__preview-boom--deflect" cx="16" cy="40" r="4" fill="#ffd27a" />
        </svg>
      )
    case 'Velkoz':
      // The bolt flies out, splits into a T, and the T's arm takes someone
      // standing beside the line.
      return (
        <svg className="arena__preview" viewBox={view} aria-hidden="true">
          {defs}
          <Hero x={24} y={40} champion={champion} clip={clip} />
          <Victim x={112} y={14} className="arena__preview-victim arena__preview-victim--velkoz" />
          <g className="arena__preview-bolt">
            <rect x="38" y="37" width="30" height="6" rx="3" fill={color} />
          </g>
          <g className="arena__preview-split">
            <rect x="109" y="8" width="6" height="64" rx="3" fill={color} />
            <rect x="109" y="37" width="40" height="6" rx="3" fill={color} />
          </g>
        </svg>
      )
    case 'Sivir':
      // The shield blinks on; the boomerang she throws is bigger and bounces back.
      return (
        <svg className="arena__preview" viewBox={view} aria-hidden="true">
          <circle className="arena__preview-shield" cx="40" cy="40" r="18" fill="none" stroke={color} strokeWidth="3" />
          <Puppet x={40} y={40} color={color} />
          <circle className="arena__preview-boom arena__preview-boom--big" cx="40" cy="40" r="7" fill="#ffd27a" />
        </svg>
      )
    case 'Teemo':
      // A shroom pops where she stood; she walks off and fades; someone steps in and it blows.
      return (
        <svg className="arena__preview" viewBox={view} aria-hidden="true">
          <g className="arena__preview-shroom" style={{ transformOrigin: '40px 50px' }}>
            <rect x="36" y="42" width="8" height="10" rx="2" fill="#f1e4c8" />
            <ellipse cx="40" cy="42" rx="12" ry="7" fill="#d23c3c" />
            <circle cx="35" cy="40" r="2" fill="#fff" />
            <circle cx="45" cy="41" r="2" fill="#fff" />
          </g>
          <Puppet x={40} y={40} color={color} className="arena__preview-walker" />
          <Puppet x={130} y={40} color="#9aa0a6" className="arena__preview-victim" />
          <circle className="arena__preview-blast" cx="40" cy="44" r="4" fill="#ff8a3d" style={{ transformOrigin: '40px 44px' }} />
        </svg>
      )
    case 'Jinx':
      // The rocket crosses, blows, and the ground burns.
      return (
        <svg className="arena__preview" viewBox={view} aria-hidden="true">
          <Puppet x={24} y={40} color={color} />
          <g className="arena__preview-rocket">
            <rect x="34" y="37" width="16" height="6" rx="3" fill="#ff6ad5" />
            <path d="M50 34 L58 40 L50 46 Z" fill="#ffd27a" />
          </g>
          <circle className="arena__preview-blast arena__preview-blast--rocket" cx="124" cy="40" r="6" fill="#ff8a3d" style={{ transformOrigin: '124px 40px' }} />
          <ellipse className="arena__preview-fire" cx="124" cy="52" rx="22" ry="6" fill="#ff5a2a" />
        </svg>
      )
    case 'Kaisa':
      // She fades to a shimmer and walks unseen; the shield ring goes with her.
      return (
        <svg className="arena__preview" viewBox={view} aria-hidden="true">
          <g className="arena__preview-stealth">
            <circle cx="0" cy="0" r="16" fill="none" stroke={color} strokeWidth="2" style={{ transform: 'translate(40px, 40px)' }} />
            <Puppet x={40} y={40} color={color} />
          </g>
          <Puppet x={130} y={40} color="#9aa0a6" />
          <text className="arena__preview-question" x="130" y="18" textAnchor="middle" fill="#9aa0a6" fontSize="14">
            ?
          </text>
        </svg>
      )
    default:
      return null
  }
}

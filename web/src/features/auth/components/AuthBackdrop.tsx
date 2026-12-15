import { motion, useReducedMotion } from 'motion/react'

/*
 * The sign-in backdrop: a faint schematic of a small fleet (servers, VMs,
 * containers drawn with the logo's vocabulary) on the graticule, with a
 * signal travelling along the links. Decorative only.
 */

type NodeKind = 'server' | 'vm' | 'container'
interface SchematicNode {
  x: number
  y: number
  kind: NodeKind
  status?: 'up' | 'degraded'
}

const NODES: SchematicNode[] = [
  { x: 150, y: 170, kind: 'server', status: 'up' },
  { x: 270, y: 300, kind: 'vm', status: 'up' },
  { x: 370, y: 380, kind: 'container' },
  { x: 270, y: 470, kind: 'vm', status: 'up' },
  { x: 370, y: 540, kind: 'container' },
  { x: 270, y: 650, kind: 'vm', status: 'up' },
  { x: 370, y: 720, kind: 'container' },
  { x: 1290, y: 230, kind: 'server', status: 'up' },
  { x: 1170, y: 360, kind: 'vm', status: 'up' },
  { x: 1070, y: 440, kind: 'container' },
  { x: 1170, y: 540, kind: 'vm', status: 'degraded' },
  { x: 1070, y: 620, kind: 'container' },
  { x: 1070, y: 700, kind: 'container' },
]

/** Orthogonal links with 8px rounded corners. */
const LINKS = [
  'M150 150 V96 Q150 88 158 88 H1282 Q1290 88 1290 96 V210',
  'M150 190 V292 Q150 300 158 300 H254',
  'M150 300 V462 Q150 470 158 470 H254',
  'M150 470 V642 Q150 650 158 650 H254',
  'M270 316 V372 Q270 380 278 380 H361',
  'M270 486 V532 Q270 540 278 540 H361',
  'M270 666 V712 Q270 720 278 720 H361',
  'M1290 250 V352 Q1290 360 1282 360 H1186',
  'M1290 360 V532 Q1290 540 1282 540 H1186',
  'M1170 376 V432 Q1170 440 1162 440 H1079',
  'M1170 556 V612 Q1170 620 1162 620 H1079',
  'M1170 620 V692 Q1170 700 1162 700 H1079',
  'M1290 540 V812 Q1290 820 1282 820 H158 Q150 820 150 812 V650',
]

/** Links carrying a travelling signal: [link index, duration s, delay s]. */
const SIGNALS: [number, number, number][] = [
  [0, 9, 0],
  [2, 6, 1.5],
  [8, 7, 3],
  [12, 12, 5],
]

const SIZES: Record<NodeKind, number> = { server: 40, vm: 32, container: 18 }

function NodeGlyph({ node }: { node: SchematicNode }) {
  const s = SIZES[node.kind]
  const x = node.x - s / 2
  const y = node.y - s / 2
  return (
    <g>
      {node.kind === 'server' ? (
        <>
          <rect
            x={x}
            y={y}
            width={s}
            height={s}
            rx={7}
            className="fill-surface-2 stroke-line-strong"
            strokeWidth={1.25}
          />
          <rect x={x + 9} y={y + 11} width={s - 18} height={3} rx={1.5} className="fill-fg-faint" />
          <rect x={x + 9} y={y + 19} width={s - 18} height={3} rx={1.5} className="fill-fg-faint" />
          <rect x={x + 9} y={y + 27} width={s - 26} height={3} rx={1.5} className="fill-fg-faint" />
        </>
      ) : node.kind === 'vm' ? (
        <rect
          x={x}
          y={y}
          width={s}
          height={s}
          rx={6}
          className="fill-bg stroke-line-strong"
          strokeWidth={1.25}
        />
      ) : (
        <rect x={x} y={y} width={s} height={s} rx={4} className="fill-line-strong" />
      )}
      {node.status ? (
        <circle
          cx={x + s + 7}
          cy={y + 4}
          r={2.5}
          className={node.status === 'up' ? 'fill-up-solid' : 'fill-degraded-solid'}
        />
      ) : null}
    </g>
  )
}

/** Full-bleed decorative background for the auth pages. */
export function AuthBackdrop() {
  const reduce = useReducedMotion()
  return (
    <div aria-hidden className="pointer-events-none absolute inset-0 overflow-hidden select-none">
      <div className="absolute inset-0 bg-graticule mask-fade-radial opacity-70" />
      <svg
        className="absolute inset-0 size-full"
        viewBox="0 0 1440 900"
        preserveAspectRatio="xMidYMid slice"
        fill="none"
        style={{
          maskImage: 'radial-gradient(ellipse 34% 46% at 50% 50%, transparent 35%, black 100%)',
        }}
      >
        <g className="stroke-line-strong" strokeWidth={1.25} strokeLinecap="round">
          {LINKS.map((d, i) => (
            <motion.path
              key={d}
              d={d}
              initial={reduce ? false : { pathLength: 0, opacity: 0 }}
              animate={{ pathLength: 1, opacity: 1 }}
              transition={{ duration: 1.6, delay: 0.15 + i * 0.05, ease: [0.22, 1, 0.36, 1] }}
            />
          ))}
        </g>
        <g className="stroke-accent motion-reduce:hidden" strokeWidth={1.75} strokeLinecap="round">
          {SIGNALS.map(([index, duration, delay]) => (
            <path
              key={index}
              d={LINKS[index]}
              pathLength={1000}
              strokeDasharray="22 978"
              className="animate-signal"
              style={{
                animationDuration: `${duration}s`,
                animationDelay: `${delay + 1.6}s`,
                strokeDashoffset: 30,
              }}
            />
          ))}
        </g>
        <motion.g
          initial={reduce ? false : { opacity: 0 }}
          animate={{ opacity: 1 }}
          transition={{ duration: 0.8, delay: 0.4 }}
        >
          {NODES.map((n) => (
            <NodeGlyph key={`${n.x}-${n.y}`} node={n} />
          ))}
        </motion.g>
      </svg>
      <div className="absolute inset-x-0 bottom-0 h-40 bg-linear-to-t from-bg to-transparent" />
    </div>
  )
}

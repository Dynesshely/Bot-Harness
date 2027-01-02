<script setup lang="ts">
import { computed } from 'vue'

/**
 * 雷达图：把一组 0–max 的数值画成多边形，可叠加一条基线多边形。
 *
 * 纯手写 SVG（零图表依赖）。轴数不固定（情绪是 5 维），标签放在外圈，
 * 文字用 text-anchor 按角度对齐，避免和轴线打架。
 */
export interface RadarAxis {
  key: string
  label: string
  value: number
  /** 基线值（可选）：没有就不画基线多边形。 */
  baseline?: number
  max?: number
}

const props = withDefaults(defineProps<{ axes: RadarAxis[]; label?: string }>(), {
  label: '雷达图',
})

const SIZE = 240
const CX = SIZE / 2
const CY = SIZE / 2
const R = 84
const LABEL_R = R + 18
const RINGS = [0.25, 0.5, 0.75, 1]

function clamp01(value: number): number {
  if (!Number.isFinite(value)) return 0
  return Math.max(0, Math.min(1, value))
}

/** 第 index 条轴上、离中心 ratio（0–1）处的坐标。 */
function point(index: number, ratio: number): [number, number] {
  const count = props.axes.length || 1
  const angle = -Math.PI / 2 + (index / count) * Math.PI * 2
  return [CX + Math.cos(angle) * R * ratio, CY + Math.sin(angle) * R * ratio]
}

function polygon(ratios: number[]): string {
  return ratios
    .map((ratio, index) => point(index, ratio).map((value) => value.toFixed(1)).join(','))
    .join(' ')
}

const rings = computed(() => RINGS.map((ratio) => polygon(props.axes.map(() => ratio))))

const spokes = computed(() => props.axes.map((_, index) => point(index, 1)))

const valuePoints = computed(() =>
  props.axes.map((axis, index) => point(index, clamp01(axis.value / (axis.max ?? 100)))),
)

const valuePolygon = computed(() => valuePoints.value.map(([x, y]) => `${x.toFixed(1)},${y.toFixed(1)}`).join(' '))

const hasBaseline = computed(() => props.axes.some((axis) => typeof axis.baseline === 'number'))

const baselinePolygon = computed(() =>
  polygon(props.axes.map((axis) => clamp01((axis.baseline ?? 0) / (axis.max ?? 100)))),
)

const labels = computed(() =>
  props.axes.map((axis, index) => {
    const count = props.axes.length || 1
    const angle = -Math.PI / 2 + (index / count) * Math.PI * 2
    const x = CX + Math.cos(angle) * LABEL_R
    const y = CY + Math.sin(angle) * LABEL_R
    const cos = Math.cos(angle)
    const anchor = Math.abs(cos) < 0.2 ? 'middle' : cos > 0 ? 'start' : 'end'
    return { key: axis.key, label: axis.label, x, y: y + 3, anchor }
  }),
)
</script>

<template>
  <svg
    :viewBox="`0 0 ${SIZE} ${SIZE}`"
    class="h-auto w-full"
    role="img"
    :aria-label="label"
  >
    <polygon
      v-for="(ring, index) in rings"
      :key="`ring-${index}`"
      :points="ring"
      class="fill-none stroke-slate-800"
      stroke-width="1"
    />
    <line
      v-for="(spoke, index) in spokes"
      :key="`spoke-${index}`"
      :x1="CX"
      :y1="CY"
      :x2="spoke[0]"
      :y2="spoke[1]"
      class="stroke-slate-800"
      stroke-width="1"
    />
    <polygon
      v-if="hasBaseline"
      :points="baselinePolygon"
      class="fill-none stroke-slate-500"
      stroke-width="1"
      stroke-dasharray="3 3"
    />
    <polygon
      :points="valuePolygon"
      class="fill-sky-500/20 stroke-sky-400"
      stroke-width="2"
      stroke-linejoin="round"
    />
    <circle
      v-for="(dot, index) in valuePoints"
      :key="`dot-${index}`"
      :cx="dot[0]"
      :cy="dot[1]"
      r="3"
      class="fill-sky-300 stroke-slate-900"
      stroke-width="1"
    />
    <text
      v-for="item in labels"
      :key="`label-${item.key}`"
      :x="item.x"
      :y="item.y"
      :text-anchor="item.anchor"
      class="fill-slate-400 text-[10px]"
    >
      {{ item.label }}
    </text>
  </svg>
</template>

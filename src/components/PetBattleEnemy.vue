<script setup lang="ts">
defineProps<{ kind: 'null' | 'leak' | 'glitch' | 'crawler' | 'buffer'; hp: number; maxHp: number; frozen?: boolean }>()
</script>

<template>
  <div class="pet-enemy" :class="[`pet-enemy--${kind}`, { 'is-frozen': frozen }]" aria-hidden="true">
    <svg viewBox="0 0 96 88">
      <g v-if="kind === 'null'">
        <path d="M27 29 18 13l16 8m28 8 15-16-2 21" fill="none" stroke="#7665bd" stroke-width="5" stroke-linecap="round" stroke-linejoin="round"/>
        <path d="M17 49c0-19 13-31 31-31s31 12 31 31c0 18-13 29-31 29S17 67 17 49Z" fill="#6554a9" stroke="#44377e" stroke-width="3"/>
        <path d="M24 49c6-11 13-16 24-16s18 5 24 16c-6 11-13 16-24 16S30 60 24 49Z" fill="#8272ca"/>
        <ellipse cx="37" cy="48" rx="5" ry="7" fill="#b9f4f0"/><ellipse cx="59" cy="48" rx="5" ry="7" fill="#b9f4f0"/>
        <circle cx="38" cy="49" r="2.5" fill="#26324c"/><circle cx="60" cy="49" r="2.5" fill="#26324c"/>
        <path d="M42 63q6 4 12 0" fill="none" stroke="#352d65" stroke-width="2.5" stroke-linecap="round"/>
        <path d="m13 36-7-4m78 7 7-5M20 72l-6 5m62-4 7 5" stroke="#b6a8f3" stroke-width="3" stroke-linecap="round"/>
      </g>
      <g v-else-if="kind === 'leak'">
        <path d="M19 48c0-18 12-29 29-29s29 11 29 29c0 17-11 28-29 28S19 65 19 48Z" fill="#73a77d" stroke="#477b59" stroke-width="3"/>
        <path d="M27 29 21 17l15 7m24 3 12-13 1 19" fill="#8fc59a" stroke="#477b59" stroke-width="3" stroke-linejoin="round"/>
        <path d="M27 55q5-13 21-13t21 13q-7 12-21 12T27 55Z" fill="#a8d7a8"/>
        <ellipse cx="38" cy="45" rx="4" ry="6" fill="#f3edc4"/><ellipse cx="58" cy="45" rx="4" ry="6" fill="#f3edc4"/>
        <circle cx="39" cy="46" r="2" fill="#344b3b"/><circle cx="59" cy="46" r="2" fill="#344b3b"/>
        <path d="M43 60q5-3 10 0" fill="none" stroke="#477b59" stroke-width="2.5" stroke-linecap="round"/>
        <rect x="4" y="58" width="12" height="12" rx="3" fill="#d2a85e"/><rect x="79" y="22" width="11" height="11" rx="2" fill="#d2a85e"/>
        <path d="M10 61v6m-3-3h6m71-40v7m-3-3h6" stroke="#fff0bd" stroke-width="1.5"/>
      </g>
      <g v-else-if="kind === 'crawler'">
        <path d="M17 57 5 69m18-8-7 15m55-19 13 12m-27-8 9 15" stroke="#4d6872" stroke-width="6" stroke-linecap="round"/>
        <path d="M17 48c0-17 13-27 31-27s31 10 31 27-13 28-31 28S17 65 17 48Z" fill="#6f9ca5" stroke="#42616b" stroke-width="3"/>
        <path d="M25 42q23-19 46 0" fill="none" stroke="#b9e2df" stroke-width="5"/>
        <circle cx="38" cy="49" r="5" fill="#f7e6a8"/><circle cx="59" cy="49" r="5" fill="#f7e6a8"/>
        <path d="M42 64h12" stroke="#29464f" stroke-width="3" stroke-linecap="round"/>
      </g>
      <g v-else-if="kind === 'buffer'">
        <path d="M20 53V35q0-14 14-14h28q14 0 14 14v18q0 24-28 24T20 53Z" fill="#c18c62" stroke="#815c43" stroke-width="3"/>
        <path d="M30 30h36M29 38h38" stroke="#e8c69b" stroke-width="4" stroke-linecap="round"/>
        <rect x="34" y="46" width="9" height="12" rx="4" fill="#fff0c9"/><rect x="54" y="46" width="9" height="12" rx="4" fill="#fff0c9"/>
        <path d="M42 66q6-5 12 0" fill="none" stroke="#815c43" stroke-width="3" stroke-linecap="round"/>
      </g>
      <g v-else>
        <path d="m22 30-10-15 22 8m30 7 17-15-3 24" fill="#bd6f9e" stroke="#87436f" stroke-width="3" stroke-linejoin="round"/>
        <path d="M16 48c0-18 13-30 32-30s32 12 32 30c0 18-13 29-32 29S16 66 16 48Z" fill="#b85d91" stroke="#87436f" stroke-width="3"/>
        <path d="m23 39 15 4-6 13-12-5m43-12-15 4 6 13 12-5" fill="#d98bb2"/>
        <path d="m31 46 12 3-9 8Zm34 0-12 3 9 8Z" fill="#f9d77c"/>
        <circle cx="37" cy="50" r="2" fill="#49334b"/><circle cx="59" cy="50" r="2" fill="#49334b"/>
        <path d="m42 64 6-5 6 5-6 3Z" fill="#633b64"/>
        <path d="m8 41-5-5m83 5 7-5M12 70l-6 4m75-4 7 4" stroke="#e9a6c8" stroke-width="3" stroke-linecap="round"/>
      </g>
    </svg>
    <div class="pet-enemy__name">{{ kind === 'null' ? 'Null' : kind === 'leak' ? 'Memory Leak' : kind === 'glitch' ? 'The Glitch' : kind === 'crawler' ? 'Crawler' : 'Buffer' }}</div>
    <div class="pet-enemy__health"><i :style="{ width: `${Math.max(0, hp) / maxHp * 100}%` }" /></div>
  </div>
</template>

<style scoped>
.pet-enemy{position:absolute;top:0;left:0;width:88px;display:grid;justify-items:center;gap:2px;pointer-events:none;will-change:transform;filter:drop-shadow(0 7px 7px rgb(0 0 0/.16))}
.pet-enemy svg{width:88px;height:80px;overflow:visible;animation:pet-enemy-bob 1.15s ease-in-out infinite}
.pet-enemy__name{padding:2px 6px;border-radius:5px;background:var(--background);color:var(--foreground);font:600 8px/1.2 Inter,system-ui,sans-serif;white-space:nowrap;box-shadow:0 2px 8px rgb(0 0 0/.1)}
.pet-enemy__health{width:66px;height:4px;border-radius:9px;background:var(--border);overflow:hidden}
.pet-enemy__health i{display:block;height:100%;border-radius:inherit;background:#d66f70;transition:width .18s}
.pet-enemy--null svg{animation-duration:.9s}
.pet-enemy--glitch svg{animation:pet-enemy-glitch .28s steps(2,end) infinite}
.pet-enemy.is-frozen svg{filter:hue-rotate(145deg) saturate(.55);animation-play-state:paused}
.pet-enemy.is-frozen:after{content:'';position:absolute;inset:8px 12px 19px;border:2px solid #a9eaff;border-radius:45%;box-shadow:0 0 12px #72d9ff;pointer-events:none}
@keyframes pet-enemy-bob{50%{transform:translateY(-5px) rotate(2deg)}}
@keyframes pet-enemy-glitch{0%,100%{transform:translate(0,0)}50%{transform:translate(2px,-3px) skewX(-3deg)}}
@media(prefers-reduced-motion:reduce){.pet-enemy svg{animation:none}}
</style>

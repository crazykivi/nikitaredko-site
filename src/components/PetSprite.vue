<script setup lang="ts">
import { computed, useId, type CSSProperties } from 'vue'

export type PetMode = 'idle' | 'walk' | 'zoomies' | 'sit' | 'sleep' | 'play' | 'scruff' | 'thrown' | 'dizzy' | 'landing' | 'attack' | 'defend' | 'cast' | 'exhausted'
export type PetFace = 'happy' | 'neutral' | 'sad' | 'sleep' | 'surprised' | 'dizzy'
export type PetClassLook = 'guardian' | 'mage' | 'psionic' | 'bandit'
export type PetFurColor = 'cream' | 'ginger' | 'gray' | 'black' | 'lavender' | 'mint'
export type PetOutfit = 'none' | 'scarf' | 'cape' | 'crown' | 'flower'

const props = withDefaults(defineProps<{ mode: PetMode; facingRight?: boolean; speed?: number; face?: PetFace; petClass?: PetClassLook; magePath?: 'fire' | 'water'; level?: number; furColor?: PetFurColor; outfit?: PetOutfit }>(), {
  facingRight: true,
  speed: 1,
  face: 'neutral',
  petClass: 'guardian', magePath: 'fire', level: 1, furColor: 'cream', outfit: 'none'
})
const uid = `pet-${useId().replace(/:/g, '')}`
const fur = computed(() => ({
  cream: ['#fff0d8', '#d7b994', '#9b785e'], ginger: ['#ffd09a', '#df9254', '#9b5631'], gray: ['#e1e7eb', '#9baab4', '#596b78'], black: ['#9a9ba8', '#555663', '#292a35'], lavender: ['#f1e7ff', '#c4a9df', '#80659e'], mint: ['#d9f1df', '#91bca1', '#527b67']
})[props.furColor])
const style = computed<CSSProperties>(() => ({
  transform: 'scaleX(var(--pet-direction, 1))',
  '--pet-speed': String(Math.max(.35, Math.min(2.5, props.speed)))
} as CSSProperties))
</script>

<template>
  <div class="pet-art" :class="`pet-art--${mode}`" :style="{ ...style, '--pet-direction': facingRight ? '1' : '-1' }" aria-hidden="true">
    <svg viewBox="0 0 160 142" role="presentation">
      <defs>
        <linearGradient :id="`${uid}-cat-fur`" x1="0" y1="0" x2="1" y2="1"><stop offset="0" :stop-color="fur[0]"/><stop offset=".58" :stop-color="fur[1]"/><stop offset="1" :stop-color="fur[2]"/></linearGradient>
        <linearGradient :id="`${uid}-cat-light`" x1="0" y1="0" x2="0" y2="1"><stop stop-color="#fff0d6"/><stop offset="1" stop-color="#f6c995"/></linearGradient>
        <linearGradient :id="`${uid}-cat-ear`" x1="0" y1="0" x2="0" y2="1"><stop stop-color="#f6a0a4"/><stop offset="1" stop-color="#df777f"/></linearGradient>
        <filter :id="`${uid}-cat-shadow`" x="-30%" y="-30%" width="160%" height="180%"><feGaussianBlur stdDeviation="3"/></filter>
      </defs>
      <ellipse cx="79" cy="130" rx="43" ry="6" fill="#171717" opacity=".16" :filter="`url(#${uid}-cat-shadow)`"/>
      <g class="cat-tail"><path d="M43 91C17 93 13 73 22 58c5-9 14-9 17-2 2 5-2 9-6 8" fill="none" :stroke="fur[2]" stroke-width="13" stroke-linecap="round"/><path d="M43 91C17 93 13 73 22 58c5-9 14-9 17-2 2 5-2 9-6 8" fill="none" :stroke="fur[0]" stroke-width="8" stroke-linecap="round"/></g>
      <g v-if="petClass === 'bandit'" class="class-gear class-gear--bandit-bandana">
        <path d="M50 96Q80 104 110 96L107 102Q80 110 53 102Z" fill="#9e3f4e" stroke="#612b39" stroke-width="2.2"/>
        <path d="M105 98 118 105 109 110" fill="#9e3f4e" stroke="#612b39" stroke-width="2.2" stroke-linejoin="round"/>
      </g>
      <g v-if="outfit === 'cape'" class="pet-cape-back"><path d="M47 70Q80 82 113 70L130 126Q80 145 30 126Z" fill="#526b9d" stroke="#34466e" stroke-width="3"/><path d="M49 78Q80 91 111 78" fill="none" stroke="#a8b8df" stroke-width="3"/><path d="M42 117Q80 133 118 117" fill="none" stroke="#34466e" stroke-width="2" opacity=".55"/></g>
      <g class="cat-body">
        <ellipse cx="79" cy="91" rx="43" ry="31" :fill="`url(#${uid}-cat-fur)`"/>
        <ellipse cx="83" cy="98" rx="24" ry="20" :fill="`url(#${uid}-cat-light)`" opacity=".96"/>
        <path d="M54 77c5 7 5 13 1 19M68 68c5 8 5 15 1 22M104 76c7 5 11 12 12 20" fill="none" :stroke="fur[2]" stroke-width="4" stroke-linecap="round" opacity=".6"/>
      </g>
      <g class="cat-legs">
        <g class="leg leg-back-left"><path d="M49 103v20q0 7 9 7t9-7v-15" :fill="`url(#${uid}-cat-fur)`" :stroke="fur[2]" stroke-width="1.5"/><path d="M48 124q9 4 19 0" fill="none" stroke="#fff0d6" stroke-width="2.5" stroke-linecap="round"/></g>
        <g class="leg leg-back-right"><path d="M91 103v20q0 7 9 7t9-7v-15" :fill="`url(#${uid}-cat-fur)`" :stroke="fur[2]" stroke-width="1.5"/><path d="M90 124q9 4 19 0" fill="none" stroke="#fff0d6" stroke-width="2.5" stroke-linecap="round"/></g>
        <g class="leg leg-front-left"><path d="M58 103v18q0 7 9 7t9-7v-17" :fill="`url(#${uid}-cat-fur)`" :stroke="fur[2]" stroke-width="1.5"/></g>
        <g class="leg leg-front-right"><path d="M96 103v18q0 7 9 7t9-7v-17" :fill="`url(#${uid}-cat-fur)`" :stroke="fur[2]" stroke-width="1.5"/></g>
      </g>
      <g v-if="petClass === 'bandit'" class="class-gear class-gear--bandit">
        <path d="M49 81Q58 76 68 80L64 105 53 102Z" fill="#59404a" stroke="#30252d" stroke-width="2.5"/>
        <path d="M111 81Q102 76 92 80L96 105 107 102Z" fill="#59404a" stroke="#30252d" stroke-width="2.5"/>
        <path d="M54 84 62 87M98 87 106 84" stroke="#b77b64" stroke-width="2.5" stroke-linecap="round"/>
        <path d="M62 112 57 121M98 112 103 121" stroke="#9e3f4e" stroke-width="4" stroke-linecap="round"/>
      </g>
      <g class="cat-head">
        <path d="M43 48 39 15q-1-8 7-3l27 21M89 33l25-22q7-6 8 3l-1 35" :fill="`url(#${uid}-cat-fur)`" :stroke="fur[2]" stroke-width="2" stroke-linejoin="round"/>
        <path d="m48 33-2-12 16 15M98 35l17-15-1 18" :fill="`url(#${uid}-cat-ear)`"/>
        <path d="M42 54c0-25 17-39 39-39s39 14 39 39c0 25-17 42-39 42S42 79 42 54Z" :fill="`url(#${uid}-cat-fur)`" :stroke="fur[2]" stroke-width="2"/>
        <path d="M55 70q-1 13 12 14 10 0 15-10 5 10 16 10 13-1 12-14-1-13-15-14H70Q56 56 55 70Z" :fill="`url(#${uid}-cat-light)`"/>
        <g class="cat-eyes">
          <g v-if="face === 'sleep'"><path d="M61 56h10m20 0h10" stroke="#49352c" stroke-width="2.5" stroke-linecap="round"/></g>
          <g v-else-if="face === 'dizzy'"><path d="m61 50 10 10m0-10L61 60m31-10 10 10m0-10L92 60" stroke="#49352c" stroke-width="2.5" stroke-linecap="round"/></g>
          <g v-else-if="face === 'happy'"><path d="M61 57q5-7 10 0m20 0q5-7 10 0" fill="none" stroke="#49352c" stroke-width="2.5" stroke-linecap="round"/></g>
          <g v-else-if="face === 'surprised'"><ellipse cx="66" cy="55" rx="5.3" ry="7" fill="#fff"/><ellipse cx="98" cy="55" rx="5.3" ry="7" fill="#fff"/><circle cx="66" cy="55" r="2.7" fill="#49352c"/><circle cx="98" cy="55" r="2.7" fill="#49352c"/></g>
          <g v-else><ellipse cx="66" cy="55" rx="5.3" ry="7" fill="#49352c"/><ellipse cx="98" cy="55" rx="5.3" ry="7" fill="#49352c"/><circle cx="68" cy="52" r="1.8" fill="#fff"/><circle cx="100" cy="52" r="1.8" fill="#fff"/></g>
        </g>
        <path d="M78 69q3-4 6 0l-3 4Z" fill="#d97882"/><path d="M81 73q-4 5-8 1m8-1q4 5 8 1" fill="none" stroke="#805348" stroke-width="1.7" stroke-linecap="round"/>
        <path d="M56 69 37 66m20 9-17 4m68-10 19-3m-19 9 17 4" fill="none" stroke="#a76b43" stroke-width="1.5" stroke-linecap="round" opacity=".8"/>
        <ellipse cx="55" cy="65" rx="6" ry="3" fill="#ee9291" opacity=".48"/><ellipse cx="108" cy="65" rx="6" ry="3" fill="#ee9291" opacity=".48"/>
      </g>
      <g v-if="outfit === 'scarf'" class="pet-outfit"><path d="M48 82Q80 98 113 82L108 94Q80 108 52 94Z" fill="#d95f62" stroke="#8f373e" stroke-width="2.5"/><path d="M101 91 108 116 96 119 91 96Z" fill="#d95f62" stroke="#8f373e" stroke-width="2"/></g>
      <g v-else-if="outfit === 'crown'" class="pet-outfit"><path d="m55 35 5-20 15 13 10-17 11 18 12-12 3 22Z" fill="#e9bd55" stroke="#9b7028" stroke-width="2.5"/><path d="M58 34h50" stroke="#fff0ad" stroke-width="3"/></g>
      <g v-else-if="outfit === 'flower'" class="pet-outfit"><g transform="translate(111 29)"><circle cy="-7" r="6" fill="#f28ca7"/><circle cx="7" r="6" fill="#f28ca7"/><circle cy="7" r="6" fill="#f28ca7"/><circle cx="-7" r="6" fill="#f28ca7"/><circle r="4" fill="#f6d46e"/></g></g>
      <g v-if="petClass === 'guardian'" class="class-gear class-gear--guardian">
        <path d="M67 17 80 9 93 17 90 29H70Z" fill="#d7e2e8" stroke="#596b78" stroke-width="2.5"/>
        <path d="M80 13V27" stroke="#718a98" stroke-width="3"/>
        <path d="M101 82 121 76 139 84V101Q135 117 120 126Q105 117 101 101Z" fill="#7893a1" stroke="#3e5968" stroke-width="3"/>
        <path d="M120 83V117M106 96H134" stroke="#e2edf0" stroke-width="3"/>
      </g>
      <g v-else-if="petClass === 'mage'" class="class-gear class-gear--mage">
        <path d="M45 39Q51 16 80 13Q109 16 115 39L108 46H52Z" fill="#54416f" stroke="#342748" stroke-width="3"/>
        <path d="M49 37Q80 31 112 37L115 45Q80 52 46 45Z" fill="#b9a2d8" stroke="#54416f" stroke-width="2"/>
        <path d="M79 19 83 28 93 31 83 35 79 44 75 35 65 31 75 28Z" fill="#f3d58c"/>
        <path d="M116 112 132 66" stroke="#765638" stroke-width="5" stroke-linecap="round"/>
        <circle cx="134" cy="59" r="9" :fill="magePath === 'fire' ? '#ff8b45' : '#80d8f4'" :stroke="magePath === 'fire' ? '#c34e29' : '#3988bd'" stroke-width="3"/>
        <circle cx="134" cy="59" r="4" fill="#fff" opacity=".9"/>
      </g>
      <g v-else-if="petClass === 'psionic'" class="class-gear class-gear--psionic">
        <path d="M48 34Q48 8 80 7Q112 8 112 34" fill="none" stroke="#8b78d6" stroke-width="3.5" stroke-linecap="round" opacity=".9"/>
        <path d="M80 5 85 15 96 17 85 21 80 32 75 21 64 17 75 15Z" fill="#b9a7ff" stroke="#7660c4" stroke-width="1.5"/>
        <path d="M27 67 31 58 35 67 44 71 35 75 31 84 27 75 18 71Z" fill="#9bdcf5" stroke="#5d9ec5" stroke-width="1.5"/>
        <path d="M122 82 126 73 130 82 139 86 130 90 126 99 122 90 113 86Z" fill="#b9a7ff" stroke="#7660c4" stroke-width="1.5"/>
        <circle cx="31" cy="71" r="2.5" fill="#fff"/>
        <circle cx="126" cy="86" r="2.5" fill="#fff"/>
      </g>

      <g class="pet-sparkles" fill="#f3bd61"><path d="m23 31 2 6 6 2-6 2-2 6-2-6-6-2 6-2Z"/><path d="m135 61 1.5 4.5L141 67l-4.5 1.5L135 73l-1.5-4.5L129 67l4.5-1.5Z"/></g>
      <g class="pet-stars" fill="#f3bd61"><path d="m29 23 3 8 8 3-8 3-3 8-3-8-8-3 8-3Z"/><path d="m131 25 2 6 6 2-6 2-2 6-2-6-6-2 6-2Z"/></g>
      <g class="pet-zzz" fill="#9ca3af" font-family="system-ui" font-weight="800"><text x="121" y="35" font-size="12">Z</text><text x="132" y="21" font-size="9">z</text></g>
      <g class="pet-play-toy"><circle cx="24" cy="112" r="8" fill="#d97882"/><path d="M18 109q6 4 12 0m-12 6q6-4 12 0" stroke="#fff0d6" stroke-width="1.5" fill="none"/></g>
    </svg>
  </div>
</template>

<style scoped>
.pet-art{position:relative;width:100%;height:100%;transform-origin:50% 85%;filter:drop-shadow(0 8px 8px rgb(0 0 0/.12));--speed:var(--pet-speed,1)}
.pet-art svg{width:100%;height:100%;overflow:visible}
.class-gear{transform-box:fill-box;transform-origin:50% 50%}
.pet-outfit,.pet-cape-back{transform-box:fill-box;transform-origin:50% 50%}
.pet-art--cast .class-gear--psionic{animation:psi-focus .8s ease-in-out infinite alternate}
.pet-art--cast .class-gear--mage{animation:magic-cast .42s ease-in-out}
.pet-art--attack .class-gear--guardian{animation:shield-guard .38s ease-in-out}
.cat-tail,.cat-body,.cat-head,.leg,.pet-stars,.pet-play-toy{transform-box:fill-box}
.cat-tail{transform-origin:100% 80%;animation:tail-sway calc(2.8s / var(--speed)) ease-in-out infinite}
.cat-body{transform-origin:50% 100%;animation:cat-breathe calc(3s / var(--speed)) ease-in-out infinite}
.cat-head{transform-origin:50% 90%;animation:cat-look calc(7s / var(--speed)) ease-in-out infinite}
.cat-eyes{transform-box:fill-box;transform-origin:center;animation:blink calc(5s / var(--speed)) infinite}
.leg{transform-origin:50% 8%}
.pet-art--walk .leg-back-left,.pet-art--walk .leg-front-right{animation:leg-a calc(.42s / var(--speed)) ease-in-out infinite}
.pet-art--walk .leg-back-right,.pet-art--walk .leg-front-left{animation:leg-b calc(.42s / var(--speed)) ease-in-out infinite}
.pet-art--walk .cat-body{animation:walk-bob calc(.21s / var(--speed)) ease-in-out infinite alternate}
.pet-art--walk .cat-head{animation:walk-head calc(.42s / var(--speed)) ease-in-out infinite}
.pet-art--zoomies .leg-back-left,.pet-art--zoomies .leg-front-right{animation:leg-a calc(.22s / var(--speed)) ease-in-out infinite}
.pet-art--zoomies .leg-back-right,.pet-art--zoomies .leg-front-left{animation:leg-b calc(.22s / var(--speed)) ease-in-out infinite}
.pet-art--zoomies .cat-body{animation:zoomies-bob calc(.16s / var(--speed)) ease-in-out infinite alternate}
.pet-art--zoomies .cat-tail{animation:zoom-tail calc(.25s / var(--speed)) ease-in-out infinite alternate}
.pet-art--sleep .cat-body{animation:sleep-breathe calc(2.8s / var(--speed)) ease-in-out infinite}
.pet-art--sleep .cat-head{animation:sleep-head calc(3s / var(--speed)) ease-in-out infinite}
.pet-art--sleep .pet-zzz{animation:zzz-float calc(1.8s / var(--speed)) ease-in-out infinite;transform-box:fill-box;transform-origin:center}
.pet-art--sit .cat-body{animation:sit-breathe calc(3s / var(--speed)) ease-in-out infinite}
.pet-art--sit .cat-tail{animation:sit-tail calc(4s / var(--speed)) ease-in-out infinite}
.pet-art--play .cat-head{animation:play-look calc(1.4s / var(--speed)) ease-in-out infinite}
.pet-art--play .leg-front-right{animation:play-paw calc(1.4s / var(--speed)) ease-in-out infinite}
.pet-art--play .pet-play-toy{animation:toy-roll calc(1.4s / var(--speed)) ease-in-out infinite;transform-origin:center}
.pet-art--scruff .cat-body{animation:scruff-sway calc(.7s / var(--speed)) ease-in-out infinite alternate}
.pet-art--scruff .leg{animation:dangle calc(.35s / var(--speed)) ease-in-out infinite alternate}
.pet-art--thrown .cat-body{animation:thrown-flutter calc(.18s / var(--speed)) ease-in-out infinite alternate}
.pet-art--thrown .leg-back-left{transform:rotate(-28deg)}.pet-art--thrown .leg-back-right{transform:rotate(28deg)}.pet-art--thrown .leg-front-left{transform:rotate(35deg)}.pet-art--thrown .leg-front-right{transform:rotate(-35deg)}
.pet-art--thrown .cat-tail{transform:rotate(-25deg)}
.pet-art--dizzy .cat-head{animation:dizzy-head calc(.7s / var(--speed)) ease-in-out infinite alternate}
.pet-art--dizzy .pet-stars{animation:stars-orbit calc(2s / var(--speed)) linear infinite;transform-origin:center}
.pet-art--dizzy .cat-eyes{animation:none}
.pet-art--happy .cat-head{animation:cat-happy calc(.45s / var(--speed)) ease-in-out 3}
.pet-art--attack .cat-head{animation:cat-happy calc(.22s / var(--speed)) ease-in-out 2}
.pet-art--defend .cat-body{animation:sit-breathe calc(1.2s / var(--speed)) ease-in-out infinite}
.pet-art--cast .cat-head{animation:cat-happy calc(.32s / var(--speed)) ease-in-out 2}
.pet-art--defend .cat-shield{transform-origin:43px 96px;animation:shield-guard .8s ease-in-out infinite alternate}
.pet-art--attack .leg-front-right{animation:play-paw calc(.35s / var(--speed)) ease-in-out 2}
.pet-art--happy .pet-sparkles{opacity:1;animation:sparkle calc(1.2s / var(--speed)) ease-in-out infinite}
.pet-art--landing .cat-body{animation:land-squash .28s ease-out}
.pet-art--exhausted .cat-body{transform-origin:50% 100%;animation:exhausted-collapse .55s ease-out forwards}
.pet-art--exhausted .cat-head{animation:exhausted-head .55s ease-out forwards}
.pet-art--exhausted .leg{animation:dangle .55s ease-out forwards}
.pet-sparkles,.pet-stars,.pet-zzz,.pet-play-toy{opacity:0}
.pet-art--sleep .pet-zzz,.pet-art--dizzy .pet-stars,.pet-art--play .pet-play-toy{opacity:1}
@keyframes blink{0%,91%,100%{transform:scaleY(1)}94%,97%{transform:scaleY(.12)}}
@keyframes tail-sway{0%,100%{transform:rotate(-8deg)}50%{transform:rotate(13deg)}}
@keyframes cat-breathe{0%,100%{transform:scaleY(1)}50%{transform:scaleY(1.025)}}
@keyframes cat-look{0%,72%,100%{transform:rotate(0)}80%,90%{transform:rotate(5deg)}}
@keyframes leg-a{0%,100%{transform:rotate(24deg)}50%{transform:rotate(-24deg)}}
@keyframes leg-b{0%,100%{transform:rotate(-24deg)}50%{transform:rotate(24deg)}}
@keyframes walk-bob{to{transform:translateY(-3px)}}
@keyframes walk-head{50%{transform:translateY(-2px) rotate(2deg)}}
@keyframes zoomies-bob{to{transform:translateY(-5px) scaleY(.97)}}
@keyframes zoom-tail{to{transform:rotate(28deg)}}
@keyframes sleep-breathe{50%{transform:scale(1.035,1.055)}}
@keyframes sleep-head{50%{transform:rotate(-3deg) translateY(2px)}}
@keyframes zzz-float{50%{transform:translateY(-7px);opacity:.45}}
@keyframes sit-breathe{50%{transform:scaleY(1.035)}}
@keyframes sit-tail{0%,75%,100%{transform:rotate(0)}85%{transform:rotate(-12deg)}92%{transform:rotate(6deg)}}
@keyframes play-look{0%,100%{transform:rotate(0)}40%{transform:rotate(8deg)}70%{transform:rotate(-5deg)}}
@keyframes play-paw{0%,25%,100%{transform:rotate(0)}48%{transform:rotate(55deg)}65%{transform:rotate(-15deg)}}
@keyframes toy-roll{0%,35%,100%{transform:translate(0,0) rotate(0)}60%{transform:translate(-24px,-5px) rotate(180deg)}}
@keyframes scruff-sway{to{transform:rotate(5deg)}}
@keyframes dangle{to{transform:rotate(15deg)}}
@keyframes thrown-flutter{to{transform:rotate(3deg) scale(1.03,.97)}}
@keyframes dizzy-head{to{transform:rotate(7deg)}}
@keyframes stars-orbit{to{transform:rotate(360deg)}}
@keyframes cat-happy{50%{transform:rotate(-8deg) translateY(-4px)}}
@keyframes shield-guard{to{transform:translateY(-3px) rotate(-4deg)}}
@keyframes weapon-strike{0%,100%{transform:rotate(0)}45%{transform:rotate(-34deg) translate(-3px,-5px)}}
@keyframes psi-focus{to{transform:translateY(-5px) scale(1.04)}}
@keyframes magic-cast{0%,100%{transform:translateY(0)}45%{transform:translateY(-5px) scale(1.05)}}
@keyframes sparkle{0%,100%{transform:scale(.6);opacity:0}40%,70%{transform:scale(1);opacity:1}}
@keyframes land-squash{0%{transform:scale(1.18,.78)}65%{transform:scale(.92,1.08)}100%{transform:scale(1)}}
@keyframes exhausted-collapse{to{transform:translateY(12px) scale(1.12,.72)}}
@keyframes exhausted-head{to{transform:translateY(12px) rotate(16deg)}}
@media(prefers-reduced-motion:reduce){.pet-art *{animation:none!important;transition:none!important}}
</style>

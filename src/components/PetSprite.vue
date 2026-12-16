<script setup lang="ts">
import type { CSSProperties } from 'vue'

withDefaults(defineProps<{ mode: 'idle' | 'walk' | 'sleep' | 'happy'; facingRight?: boolean }>(), { facingRight: true })
const style: CSSProperties = { transform: 'scaleX(var(--pet-direction, 1))' }
</script>

<template>
  <div class="pet-art" :class="`pet-art--${mode}`" :style="{ ...style, '--pet-direction': facingRight ? '1' : '-1' }" aria-hidden="true">
    <svg viewBox="0 0 160 142" role="presentation">
      <defs>
        <linearGradient id="cat-fur" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#ffd18a"/><stop offset=".58" stop-color="#f2a64e"/><stop offset="1" stop-color="#d97935"/></linearGradient>
        <linearGradient id="cat-light" x1="0" y1="0" x2="0" y2="1"><stop stop-color="#fff0d6"/><stop offset="1" stop-color="#f6c995"/></linearGradient>
        <linearGradient id="cat-ear" x1="0" y1="0" x2="0" y2="1"><stop stop-color="#f6a0a4"/><stop offset="1" stop-color="#df777f"/></linearGradient>
        <filter id="cat-shadow" x="-30%" y="-30%" width="160%" height="180%"><feGaussianBlur stdDeviation="3"/></filter>
      </defs>
      <ellipse cx="79" cy="130" rx="43" ry="6" fill="#171717" opacity=".16" filter="url(#cat-shadow)"/>
      <g class="cat-tail"><path d="M43 91C17 93 13 73 22 58c5-9 14-9 17-2 2 5-2 9-6 8" fill="none" stroke="#cf7838" stroke-width="13" stroke-linecap="round"/><path d="M43 91C17 93 13 73 22 58c5-9 14-9 17-2 2 5-2 9-6 8" fill="none" stroke="#f4b568" stroke-width="8" stroke-linecap="round"/></g>
      <g class="cat-body">
        <ellipse cx="79" cy="91" rx="43" ry="31" fill="url(#cat-fur)"/>
        <ellipse cx="83" cy="98" rx="24" ry="20" fill="url(#cat-light)" opacity=".96"/>
        <path d="M54 77c5 7 5 13 1 19M68 68c5 8 5 15 1 22" fill="none" stroke="#d9853e" stroke-width="4" stroke-linecap="round" opacity=".65"/>
        <path d="M104 76c7 5 11 12 12 20" fill="none" stroke="#d9853e" stroke-width="4" stroke-linecap="round" opacity=".55"/>
      </g>
      <g class="cat-legs">
        <path d="M49 105v18q0 7 9 7t9-7v-15M96 106v17q0 7 9 7t9-7v-20" fill="url(#cat-fur)" stroke="#d9853e" stroke-width="1.5"/>
        <path d="M48 124q9 4 19 0M95 124q10 4 20 0" fill="none" stroke="#fff0d6" stroke-width="2.5" stroke-linecap="round"/>
      </g>
      <g class="cat-head">
        <path d="M43 48 39 15q-1-8 7-3l27 21M89 33l25-22q7-6 8 3l-1 35" fill="url(#cat-fur)" stroke="#d9853e" stroke-width="2" stroke-linejoin="round"/>
        <path d="m48 33-2-12 16 15M98 35l17-15-1 18" fill="url(#cat-ear)"/>
        <path d="M42 54c0-25 17-39 39-39s39 14 39 39c0 25-17 42-39 42S42 79 42 54Z" fill="url(#cat-fur)" stroke="#d9853e" stroke-width="2"/>
        <path d="M55 70q-1 13 12 14 10 0 15-10 5 10 16 10 13-1 12-14-1-13-15-14H70Q56 56 55 70Z" fill="url(#cat-light)"/>
        <g class="cat-eyes"><ellipse cx="66" cy="55" rx="5.3" ry="7" fill="#49352c"/><ellipse cx="98" cy="55" rx="5.3" ry="7" fill="#49352c"/><circle cx="68" cy="52" r="1.8" fill="#fff"/><circle cx="100" cy="52" r="1.8" fill="#fff"/></g>
        <path d="M78 69q3-4 6 0l-3 4Z" fill="#d97882"/><path d="M81 73q-4 5-8 1m8-1q4 5 8 1" fill="none" stroke="#805348" stroke-width="1.7" stroke-linecap="round"/>
        <path d="M56 69 37 66m20 9-17 4m68-10 19-3m-19 9 17 4" fill="none" stroke="#a76b43" stroke-width="1.5" stroke-linecap="round" opacity=".8"/>
        <ellipse cx="55" cy="65" rx="6" ry="3" fill="#ee9291" opacity=".48"/><ellipse cx="108" cy="65" rx="6" ry="3" fill="#ee9291" opacity=".48"/>
      </g>
      <g class="pet-sparkles" fill="#f3bd61"><path d="m23 31 2 6 6 2-6 2-2 6-2-6-6-2 6-2Z"/><path d="m135 61 1.5 4.5L141 67l-4.5 1.5L135 73l-1.5-4.5L129 67l4.5-1.5Z"/></g>
    </svg>
  </div>
</template>

<style scoped>
.pet-art{width:100%;height:100%;transform-origin:50% 85%;filter:drop-shadow(0 8px 8px rgb(0 0 0/.12))}
.pet-art svg{width:100%;height:100%;overflow:visible}
.cat-tail{transform-box:fill-box;transform-origin:100% 80%;animation:tail-sway 2.8s ease-in-out infinite}
.cat-body{transform-box:fill-box;transform-origin:50% 100%;animation:cat-breathe 3s ease-in-out infinite}
.cat-head{transform-box:fill-box;transform-origin:50% 90%;animation:cat-look 7s ease-in-out infinite}
.cat-legs{transform-box:fill-box;transform-origin:50% 0}
.pet-art--walk .cat-legs{animation:cat-step .34s ease-in-out infinite alternate}
.pet-art--walk .cat-body{animation:cat-bounce .34s ease-in-out infinite alternate}
.pet-art--happy .cat-head{animation:cat-happy .45s ease-in-out 3}
.pet-art--sleep .cat-eyes{transform:scaleY(.12);transform-origin:center}
.pet-art--sleep .cat-body{animation:cat-breathe 4s ease-in-out infinite}
.pet-sparkles{opacity:0;animation:sparkle 3s ease-in-out infinite}
.pet-art--happy .pet-sparkles{opacity:1}
@keyframes tail-sway{0%,100%{transform:rotate(-8deg)}50%{transform:rotate(13deg)}}
@keyframes cat-breathe{0%,100%{transform:scaleY(1)}50%{transform:scaleY(1.025)}}
@keyframes cat-look{0%,72%,100%{transform:rotate(0)}80%,90%{transform:rotate(5deg)}}
@keyframes cat-step{to{transform:translateY(-3px) rotate(4deg)}}
@keyframes cat-bounce{to{transform:translateY(-3px)}}
@keyframes cat-happy{50%{transform:rotate(-8deg) translateY(-4px)}}
@keyframes sparkle{0%,100%{opacity:0;transform:scale(.6)}40%,70%{opacity:1;transform:scale(1)}}
@media(prefers-reduced-motion:reduce){.pet-art *{animation:none!important}}
</style>
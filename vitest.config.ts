import { readFileSync } from 'node:fs'
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'

// Зеркалит define из vite.config.ts, чтобы __APP_VERSION__ был доступен в тестах.
const pkg = JSON.parse(readFileSync(new URL('./package.json', import.meta.url), 'utf-8'))

export default defineConfig({
  define: {
    __APP_VERSION__: JSON.stringify(pkg.version),
  },
  plugins: [vue()],
  test: {
    environment: 'happy-dom',
    globals: true,
    setupFiles: ['./vitest.setup.ts'],
    coverage: {
      provider: 'v8',
      reporter: ['text', 'lcov'],
      all: true,
      include: ['src/**/*.{ts,vue}'],
      exclude: [
        'src/**/__tests__/**',
        'src/**/*.d.ts',
        'src/types',
        'src/utils/mcSounds.ts',
        'src/utils/digSound.ts',
        'src/utils/mcTransition.ts',
        'src/components/BlockBreakOverlay.vue',
        'src/components/MinecraftDepthBackground.vue',
      ],
    },
  },
})

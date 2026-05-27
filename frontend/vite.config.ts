import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import path from 'path'

// https://vite.dev/config/
export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  build: {
    chunkSizeWarningLimit: 600,
    rollupOptions: {
      output: {
        manualChunks(id) {
          const normalizedId = id.replace(/\\/g, '/')

          if (normalizedId.includes('/node_modules/echarts/')) return 'echarts'
          if (normalizedId.includes('/node_modules/zrender/')) return 'zrender'
          if (normalizedId.includes('/node_modules/vue-echarts/')) return 'vue-echarts'

          if (
            normalizedId.includes('/node_modules/vue/') ||
            normalizedId.includes('/node_modules/vue-router/') ||
            normalizedId.includes('/node_modules/pinia/')
          ) return 'vue-vendor'

          if (
            normalizedId.includes('/node_modules/reka-ui/') ||
            normalizedId.includes('/node_modules/@vueuse/core/')
          ) return 'ui-vendor'

          if (normalizedId.includes('/node_modules/lucide-vue-next/')) return 'icons'

          if (
            normalizedId.includes('/node_modules/axios/') ||
            normalizedId.includes('/node_modules/clsx/') ||
            normalizedId.includes('/node_modules/tailwind-merge/') ||
            normalizedId.includes('/node_modules/class-variance-authority/')
          ) return 'utils'
        },
      },
    },
  },
  server: {
    proxy: {
      '/auth': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
      '/client': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
      '/public': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
      '/install': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
      '/payment': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
      '/ping': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
    },
  },
})

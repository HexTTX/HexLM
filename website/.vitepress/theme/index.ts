import type { Theme } from 'vitepress'
import DefaultTheme from 'vitepress/theme'
import ScreenshotGallery from './components/ScreenshotGallery.vue'
import './custom.css'

export default {
  extends: DefaultTheme,
  enhanceApp({ app }) {
    app.component('ScreenshotGallery', ScreenshotGallery)
  },
} satisfies Theme

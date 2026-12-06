import type { Theme } from 'vitepress'
import DefaultTheme from 'vitepress/theme'
import ChangelogTimeline from './components/ChangelogTimeline.vue'
import DemoCredentialsCard from './components/DemoCredentialsCard.vue'
import HomeLanding from './components/HomeLanding.vue'
import './custom.css'

export default {
  extends: DefaultTheme,
  enhanceApp({ app }) {
    app.component('HomeLanding', HomeLanding)
    app.component('DemoCredentialsCard', DemoCredentialsCard)
    app.component('ChangelogTimeline', ChangelogTimeline)
  },
} satisfies Theme

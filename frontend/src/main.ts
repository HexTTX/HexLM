import { createApp } from 'vue'
import { createPinia } from 'pinia'
import './style.css'
import './theme-palettes.css'
import App from './App.vue'
import router from './router'
import { setAuthRedirectHandler } from './lib/axios'
import { getCurrentThemeBrandMark } from './composables/useThemePalette'
import { installBrandMarkObserver } from './lib/theme-brand-mark'

const pinia = createPinia()
const app = createApp(App)

setAuthRedirectHandler(() => router.push('/login'))

installBrandMarkObserver(getCurrentThemeBrandMark)

app.use(pinia)
app.use(router)
app.mount('#app')

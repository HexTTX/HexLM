import { createApp } from 'vue'
import { createPinia } from 'pinia'
import './style.css'
import './theme-palettes.css'
import App from './App.vue'
import router from './router'
import { setAuthRedirectHandler } from './lib/axios'

const pinia = createPinia()
const app = createApp(App)

setAuthRedirectHandler(() => router.push('/login'))

app.use(pinia)
app.use(router)
app.mount('#app')

/******************************************************************************
 *  File: frontend/src/main.ts
 *  Description: Frontend module for main, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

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

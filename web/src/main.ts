import { createApp } from 'vue'
import './ui.css'

const page = location.pathname === '/admin' ? import('./Admin.vue') : import('./App.vue')
page.then(({ default: App }) => createApp(App).mount('#app'))

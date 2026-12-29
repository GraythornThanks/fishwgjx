import { createApp } from 'vue'
import './ui.css'

const path = location.pathname
const page =
  path === '/admin'
    ? import('./Admin.vue')
    : path === '/login' || path === '/register'
      ? import('./Auth.vue')
      : import('./App.vue')
page.then(({ default: App }) => createApp(App).mount('#app'))

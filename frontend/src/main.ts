import { createApp } from 'vue'
import 'nes.css/css/nes.min.css'
import './style.css'
import App from './App.vue'
import { router } from './router'

const app = createApp(App)
app.use(router)
void router.isReady().then(() => app.mount('#app'))

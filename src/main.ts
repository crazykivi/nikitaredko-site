import { createApp } from 'vue'
import { createHead } from '@unhead/vue/client'
import './styles/style.css'
import './styles/minecraft.css'
import './styles/markdown.css'
import App from './App.vue'
import router from './router'
import { installPreloadErrorHandler } from './utils/preloadError'

installPreloadErrorHandler()

const app = createApp(App)
const head = createHead()

app.use(head)
app.use(router)

app.mount('#app')

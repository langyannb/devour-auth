import { createApp } from 'vue'
import App from './App.vue'
import router from './router'
import './components/dv/theme.css'
import './dv-page.css'

createApp(App).use(router).mount('#app')

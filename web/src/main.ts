import { createApp, h } from 'vue'
import UpdateGate from './UpdateGate.vue'
import App from './App.vue'
import './style.css'
createApp({ render: () => h(UpdateGate, null, { default: () => h(App) }) }).mount('#app')

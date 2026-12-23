import { createSSRApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import {useSessionStore} from './stores/session'
import { notificationPageMixin } from './utils/notificationPrompt'

export function createApp() {
  const app = createSSRApp(App)
  app.use(createPinia())
  app.mixin({
    onShow() {
      const session=useSessionStore()
      if(!session.token.startsWith('gx_'))return
      const pages=getCurrentPages()
      const route=pages[pages.length-1]?.route
      if(route && !route.startsWith('green/') && route!=='pages/login/login')uni.reLaunch({url:'/green/list'})
    }
  })
  app.mixin(notificationPageMixin)
  return { app }
}

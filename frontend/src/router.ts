import { createRouter, createWebHistory } from 'vue-router'

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'entry', component: {} },
    {
      path: '/rooms/:roomId',
      redirect: (to) => ({ name: 'workspace', params: { roomId: to.params.roomId, menu: 'files' } }),
    },
    {
      path: '/rooms/:roomId/:menu(files|clipboard|devices)',
      name: 'workspace',
      component: {},
    },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})

router.afterEach((to, _from, failure) => {
  if (failure) return
  const titles: Record<string, string> = {
    files: '文件互传',
    clipboard: '共享剪贴板',
    devices: '设备连接',
  }
  const menu = typeof to.params.menu === 'string' ? titles[to.params.menu] : undefined
  document.title = menu
    ? `${menu} · PixelDrop 闪传`
    : 'PixelDrop 闪传 · 多设备文件与文字互传'
})

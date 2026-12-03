export const routes = [
  { path: '/', redirect: '/users', layout: false },
  { path: '/login', component: '@/pages/Login' },
  { path: '/users', component: '@/pages/Users' },
  { path: '/*', redirect: '/users', layout: false }
]

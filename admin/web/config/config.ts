import { defineConfig } from 'umi'
import { routes } from './routes'

// Umi 从环境变量读取开发服务的监听地址。
process.env.HOST ??= '127.0.0.1'
process.env.PORT ??= '5173'

export default defineConfig({
  npmClient: 'pnpm',
  routes,
  title: '方庭管理台',
  metas: [
    { name: 'viewport', content: 'width=device-width, initial-scale=1' },
    { name: 'theme-color', content: '#f6f7f2' }
  ],
  hash: true,
  mfsu: false,
  proxy: {
    '/api': {
      target: process.env.API_TARGET || 'http://127.0.0.1:8088',
      changeOrigin: false
    }
  }
})

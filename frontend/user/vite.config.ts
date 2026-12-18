import { fileURLToPath, URL } from 'node:url'
import { dirname, resolve } from 'node:path'
import { defineConfig, type Plugin } from 'vite'
import vue from '@vitejs/plugin-vue'
import VueI18nPlugin from '@intlify/unplugin-vue-i18n/vite'

const pureMockAuthPlugin = (): Plugin => ({
  name: 'pure-mock-auth',
  apply: 'serve',
  configureServer(server) {
    if (process.env.VITE_PURE_MOCK !== '1') return

    const MOCK_TOKEN = 'pure-mock-token'
    const mockUser = {
      id: 9999,
      email: 'demo@eze.ee',
      nickname: 'viphzz',
      locale: 'zh-CN',
      email_verified_at: '2026-12-01T08:00:00Z',
      total_recharged: '500.00',
      total_spent: '211.50',
      created_at: '2026-11-15T10:00:00Z',
      member_level_id: 0,
    }
    const mockOrders = [
      {
        id: 5001,
        order_no: 'DJ202612080001',
        status: 'completed',
        total_amount: '122.00',
        currency: 'CNY',
        created_at: '2026-12-08T10:15:00Z',
        items: [
          {
            product_id: 1,
            sku_id: 1,
            title: { 'zh-CN': 'ChatGPT Plus/Go官方直冲1个月', 'zh-TW': 'ChatGPT Plus/Go官方直冲1個月', 'en-US': 'ChatGPT Plus/Go 1 Month' },
            sku_name: { 'zh-CN': 'ChatGPT Plus', 'zh-TW': 'ChatGPT Plus', 'en-US': 'ChatGPT Plus' },
            quantity: 1,
            unit_price: '122.00',
            total_price: '122.00',
          },
        ],
      },
      {
        id: 5002,
        order_no: 'DJ202612070002',
        status: 'completed',
        total_amount: '150.00',
        currency: 'CNY',
        created_at: '2026-12-07T18:40:00Z',
        items: [
          {
            product_id: 3,
            sku_id: 6,
            title: { 'zh-CN': 'Claude官方直冲1个月', 'zh-TW': 'Claude官方直冲1個月', 'en-US': 'Claude 1 Month' },
            sku_name: { 'zh-CN': 'Claude Pro', 'zh-TW': 'Claude Pro', 'en-US': 'Claude Pro' },
            quantity: 1,
            unit_price: '150.00',
            total_price: '150.00',
          },
        ],
      },
    ]

    const sendJson = (res: any, payload: unknown, status = 200) => {
      res.statusCode = status
      res.setHeader('Content-Type', 'application/json; charset=utf-8')
      res.end(JSON.stringify(payload))
    }

    server.middlewares.use((req, res, next) => {
      const urlPath = (req.url || '').split('?')[0]

      if (req.method === 'POST' && urlPath === '/api/v1/auth/login') {
        let raw = ''
        req.on('data', (chunk) => { raw += chunk })
        req.on('end', () => {
          try {
            const parsed = JSON.parse(raw || '{}')
            const email = String(parsed.email || parsed.account || '').trim().toLowerCase()
            const password = String(parsed.password || '')
            if (email === 'demo@eze.ee' && password === 'Demo123456') {
              sendJson(res, {
                status_code: 0,
                msg: 'success',
                data: { token: MOCK_TOKEN, user: mockUser },
              })
              return
            }
          } catch {
            /* fall through to proxy */
          }
          next()
        })
        return
      }

      if (req.headers.authorization === `Bearer ${MOCK_TOKEN}` && urlPath.startsWith('/api/v1/')) {
        if (req.method === 'GET' && urlPath === '/api/v1/me') {
          return sendJson(res, { status_code: 0, msg: 'success', data: mockUser })
        }
        if (req.method === 'GET' && urlPath === '/api/v1/wallet') {
          return sendJson(res, { status_code: 0, msg: 'success', data: { balance: '288.50', currency: 'CNY' } })
        }
        if (req.method === 'GET' && urlPath === '/api/v1/wallet/transactions') {
          return sendJson(res, {
            status_code: 0,
            msg: 'success',
            data: [
              { id: 1, type: 'recharge', amount: '500.00', balance_after: '500.00', remark: '在线充值', created_at: '2026-12-06T09:00:00Z' },
              { id: 2, type: 'consume', amount: '-211.50', balance_after: '288.50', remark: '订单消费', created_at: '2026-12-08T10:15:00Z' },
            ],
            pagination: { page: 1, page_size: 20, total: 2, total_page: 1 },
          })
        }
        if (req.method === 'GET' && urlPath === '/api/v1/wallet/recharges') {
          return sendJson(res, { status_code: 0, msg: 'success', data: [], pagination: { page: 1, page_size: 20, total: 0, total_page: 0 } })
        }
        if (req.method === 'GET' && urlPath === '/api/v1/wallet/recharges/stats') {
          return sendJson(res, { status_code: 0, msg: 'success', data: { total_count: 0, paid_count: 0, total_amount: '0.00' } })
        }
        if (req.method === 'GET' && urlPath === '/api/v1/orders') {
          return sendJson(res, { status_code: 0, msg: 'success', data: mockOrders, pagination: { page: 1, page_size: 20, total: 2, total_page: 1 } })
        }
        if (req.method === 'GET' && urlPath === '/api/v1/orders/stats') {
          return sendJson(res, { status_code: 0, msg: 'success', data: { total: 2, completed: 2, pending: 0, paid: 0, canceled: 0 } })
        }
        if (req.method === 'GET' && urlPath === '/api/v1/me/login-logs') {
          return sendJson(res, {
            status_code: 0,
            msg: 'success',
            data: [{ id: 1, ip: '127.0.0.1', location: 'Local Preview', user_agent: 'Browser', status: 'success', created_at: '2026-12-08T10:00:00Z' }],
            pagination: { page: 1, page_size: 20, total: 1, total_page: 1 },
          })
        }
        if (req.method === 'GET' && (urlPath === '/api/v1/me/telegram' || urlPath === '/api/v1/me/google')) {
          return sendJson(res, { status_code: 0, msg: 'success', data: { bound: false } })
        }
        if (req.method === 'GET' && urlPath === '/api/v1/me/2fa/status') {
          return sendJson(res, { status_code: 0, msg: 'success', data: { enabled: false } })
        }
        if (req.method === 'GET' && urlPath === '/api/v1/reseller/profile') {
          return sendJson(res, {
            status_code: 0,
            msg: 'success',
            data: {
              opened: false,
              can_apply: true,
              profile: { status: 'not_opened' },
            },
          })
        }
        if (req.method === 'GET') {
          return sendJson(res, { status_code: 0, msg: 'success', data: [] })
        }
      }

      next()
    })
  },
})

const cfAsyncModuleScriptPlugin = () => ({
  name: 'cfasync-module-script',
  transformIndexHtml(html: string) {
    return html.replace(
      /<script\s+type="module"(?![^>]*data-cfasync)/g,
      '<script data-cfasync="false" type="module"',
    )
  },
})

const proxyTarget = process.env.VITE_PROXY_TARGET || 'http://localhost:8080'
const proxyChangeOrigin = Boolean(process.env.VITE_PROXY_TARGET)

// https://vite.dev/config/
export default defineConfig(({ mode }) => ({
  plugins: [
    vue(),
    pureMockAuthPlugin(),
    // 语言包 JSON 构建期预编译为 AST，运行时无需 message compiler（vue-i18n 走 runtime-only 构建）
    VueI18nPlugin({
      include: [resolve(dirname(fileURLToPath(import.meta.url)), 'src/i18n/locales/**')],
      dropMessageCompiler: true,
    }),
    cfAsyncModuleScriptPlugin(),
  ],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  // vue-i18n 9.x 需显式开启 JIT，runtime 才能解释预编译的 AST 消息（v10+ 默认开启，届时可移除）
  define: {
    __INTLIFY_JIT_COMPILATION__: true,
  },
  esbuild: mode === 'production' ? { drop: ['console', 'debugger'] } : {},
  build: {
    rollupOptions: {
      output: {
        manualChunks: {
          'vendor-qrcode': ['qrcode'],
          'vendor-vue-i18n': ['vue-i18n'],
        },
      },
    },
  },
  server: {
    host: '0.0.0.0', // 监听所有网络接口
    port: 5173,
    strictPort: true,
    // 允许通过分销商子域名(*.dujiao-next.test)访问 dev server，否则 Vite 5.4+ 会拦截非 localhost 的 Host
    allowedHosts: ['.dujiao.test'],
    proxy: {
      // changeOrigin 必须为 false：保留原始子域名 Host，后端才能据此解析分销商租户
      '/api': {
        target: proxyTarget,
        changeOrigin: proxyChangeOrigin,
      },
      '/uploads': {
        target: proxyTarget,
        changeOrigin: proxyChangeOrigin,
      },
      '/sitemap.xml': {
        target: proxyTarget,
        changeOrigin: proxyChangeOrigin,
      },
      '/robots.txt': {
        target: proxyTarget,
        changeOrigin: proxyChangeOrigin,
      },
    }
  },
}))

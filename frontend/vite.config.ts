import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

// The Go backend serves the API on :8080; in dev, Vite proxies /api to it.
export default defineConfig({
  plugins: [react()],
  test: { environment: 'happy-dom' }, // a browser stand-in for the component tests
  server: {
    port: 5173,
    proxy: { '/api': { target: 'http://localhost:8080', changeOrigin: true, timeout: 600000, proxyTimeout: 600000 } },
  },
})

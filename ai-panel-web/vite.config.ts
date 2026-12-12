import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import path from 'path'
import { fileURLToPath } from 'url'

const rootDir = path.dirname(fileURLToPath(import.meta.url))
// Dev proxy target; override with VITE_API_TARGET when the API is not on :8080.
const apiTarget = process.env.VITE_API_TARGET || 'http://127.0.0.1:8080'

export default defineConfig({
  plugins: [
    react(),
    {
      // Cloudflare Rocket Loader rewrites type="module" and breaks the SPA.
      name: 'cf-disable-rocket-loader',
      transformIndexHtml(html) {
        return html.replace(/<script(?![^>]*data-cfasync)/g, '<script data-cfasync="false"')
      },
    },
  ],
  resolve: {
    alias: {
      '@': path.resolve(rootDir, 'src'),
    },
  },
  server: {
    host: '127.0.0.1',
    port: 5173,
    strictPort: true,
    proxy: {
      '^/api/': { target: apiTarget, changeOrigin: true },
      '^/v1/': { target: apiTarget, changeOrigin: true },
    },
  },
  build: {
    outDir: 'dist',
    sourcemap: false,
  },
})

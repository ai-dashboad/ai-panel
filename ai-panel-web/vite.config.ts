import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import path from 'path'
import { fileURLToPath } from 'url'

const rootDir = path.dirname(fileURLToPath(import.meta.url))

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
      '^/api/': { target: 'http://127.0.0.1:8080', changeOrigin: true },
      '^/v1/': { target: 'http://127.0.0.1:8080', changeOrigin: true },
      '^/sentry-tunnel': { target: 'http://127.0.0.1:8080', changeOrigin: true },
    },
  },
  build: {
    outDir: 'dist',
    sourcemap: false,
  },
})

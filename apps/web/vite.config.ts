import { defineConfig, loadEnv } from 'vite'
import type { Plugin, UserConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { VitePWA } from 'vite-plugin-pwa'
import { readFileSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { createBootThemeTags } from './scripts/vite/bootAssets.ts'
import { createDevServerConfig } from './scripts/vite/devServer.ts'
import { normalizeBasePath } from './scripts/vite/env.ts'
import { createDevPwaMiddleware, createManifestLinkTag, createWebManifest, createWorkboxConfig } from './scripts/vite/pwa.ts'

const __dirname = path.dirname(fileURLToPath(import.meta.url))

const readAppVersion = (): string => {
  const packageJsonPath = path.resolve(__dirname, '../../package.json')
  const packageJson = JSON.parse(readFileSync(packageJsonPath, 'utf8')) as { version?: unknown }
  if (typeof packageJson.version !== 'string' || !packageJson.version.trim()) {
    throw new Error(`package.json version must be a non-empty string: ${packageJsonPath}`)
  }
  return packageJson.version.trim()
}

const APP_VERSION = readAppVersion()

const createDevPwaSupportPlugin = (basePath: string): Plugin => ({
  name: 'la-pluma-dev-pwa-support',
  apply: 'serve',
  transformIndexHtml() {
    return [createManifestLinkTag(basePath)]
  },
  configureServer(server) {
    server.middlewares.use(createDevPwaMiddleware(basePath))
  },
})

const createBootAssetsPlugin = (): Plugin => ({
  name: 'la-pluma-boot-assets',
  transformIndexHtml() {
    return createBootThemeTags()
  },
})

const createViteConfig = (basePath: string, env: Record<string, string | undefined> = {}): UserConfig => ({
  base: basePath,
  define: {
    __APP_VERSION__: JSON.stringify(APP_VERSION)
  },
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src')
    },
    dedupe: ['react', 'react-dom']
  },
  optimizeDeps: {
    exclude: ['@tanstack/react-virtual']
  },
  plugins: [
    createDevPwaSupportPlugin(basePath),
    createBootAssetsPlugin(),
    react(),
    tailwindcss(),
    VitePWA({
      registerType: 'autoUpdate',
      devOptions: {
        enabled: false
      },
      includeAssets: ['favicon-graphite.png', 'apple-touch-icon-graphite.png'],
      manifest: createWebManifest(basePath),
      workbox: createWorkboxConfig(basePath)
    })
  ],
  build: {
    rolldownOptions: {
      output: {
        manualChunks(id: string) {
          if (/node_modules\/(react|react-dom|scheduler)\//.test(id)) return 'react-vendor'
          if (/node_modules\/(framer-motion|motion-dom|motion-utils)\//.test(id)) return 'motion-vendor'
          if (/node_modules\/(@base-ui\/react|@base-ui\/utils|sonner|cn|class-variance-authority)\//.test(id)) return 'ui-vendor'
          return undefined
        }
      }
    }
  },
  server: createDevServerConfig(env)
})

export default defineConfig(({ mode, command, isPreview }) => {
  const env = loadEnv(mode, __dirname)
  const devEnv = command === 'serve' && !isPreview ? process.env : {}
  return createViteConfig(normalizeBasePath(env.VITE_BASE_PATH), devEnv)
})

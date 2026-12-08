import { readFileSync } from 'node:fs'
import { Agent } from 'node:https'
import { fileURLToPath } from 'node:url'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vitest/config'

const certificatePath = fileURLToPath(
  new URL('../.local/certs/', import.meta.url),
)

export default defineConfig(({ command }) => ({
  plugins: [vue()],
  server:
    command === 'serve'
      ? {
          port: 5173,
          strictPort: true,
          https: {
            cert: readFileSync(`${certificatePath}server.crt`),
            key: readFileSync(`${certificatePath}server.key`),
          },
          proxy: {
            '/api': {
              target: 'https://localhost:8443',
              agent: new Agent({
                ca: readFileSync(`${certificatePath}ca.crt`),
              }),
              secure: true,
            },
          },
        }
      : undefined,
  test: {
    environment: 'jsdom',
    environmentOptions: { jsdom: { url: 'https://localhost:5173' } },
    restoreMocks: true,
  },
}))

import { svelte } from '@sveltejs/vite-plugin-svelte'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig, type PluginOption } from 'vite'

const fullReloadAlways: PluginOption = {
  name: 'full-reload-always',
  handleHotUpdate({ server }) {
    server.ws.send({ type: "full-reload" })
    return []
  },
} as PluginOption


// https://vite.dev/config/
export default defineConfig({
  plugins: [svelte(), tailwindcss(), fullReloadAlways],
  optimizeDeps: {
    exclude: ['reveal.js']
  }
})

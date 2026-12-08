import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// The design system lives in ../design-manual; the API is the Go server.
export default defineConfig({
  plugins: [react()],
  // The tavern's lazy chunk is mostly three.js (~680 kB); it never loads with the site.
  build: { chunkSizeWarningLimit: 750 },
  server: {
    fs: { allow: ['..'] },
    // ws: the arena's socket (/api/arena/ws) goes through the proxy too.
    proxy: { '/api': { target: process.env.API_URL ?? 'http://127.0.0.1:8080', ws: true } },
  },
})

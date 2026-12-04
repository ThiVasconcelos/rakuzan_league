import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// The design system lives in ../design-manual; the API is the Go server.
export default defineConfig({
  plugins: [react()],
  // The tavern's lazy chunk is mostly three.js (~680 kB); it never loads with the site.
  build: { chunkSizeWarningLimit: 750 },
  server: {
    fs: { allow: ['..'] },
    proxy: { '/api': process.env.API_URL ?? 'http://127.0.0.1:8080' },
  },
})

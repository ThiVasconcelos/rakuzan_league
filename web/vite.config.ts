import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// The design system lives in ../design-manual; the API is the Go server.
export default defineConfig({
  plugins: [react()],
  server: {
    fs: { allow: ['..'] },
    proxy: { '/api': process.env.API_URL ?? 'http://127.0.0.1:8080' },
  },
})

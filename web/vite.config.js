import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      '/create': 'http://localhost:8080',
      '/start': 'http://localhost:8080',
      '/leaderboard': 'http://localhost:8080',
      '/player': 'http://localhost:8080',
      '/ws': { target: 'ws://localhost:8080', ws: true },
      '/spectate': { target: 'ws://localhost:8080', ws: true },
    },
  },
}) 
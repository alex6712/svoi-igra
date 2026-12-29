import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

// Сборка кладётся прямо в Go-пакет internal/web/dist, откуда её вшивает go:embed.
export default defineConfig({
  plugins: [react()],
  build: {
    outDir: '../internal/web/dist',
    emptyOutDir: true,
  },
  server: {
    // В режиме разработки (npm run dev) запросы к /api уходят на локальный Go-сервер.
    proxy: {
      '/api': 'http://127.0.0.1:8080',
    },
  },
});

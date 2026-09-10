import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import path from 'path'

// https://vitejs.dev/config/
export default defineConfig(({ mode }) => ({
  // Tailwind v4 has no implicit build step: without this plugin the
  // `@tailwind utilities` directive that `@import "tailwindcss"` pulls in is
  // never expanded, every utility class in the app silently resolves to
  // nothing, and the UI renders as unstyled HTML flow.
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "./src"),
    },
  },
  build: {
    // Production optimizations
    minify: mode === 'production' ? 'esbuild' : false,
    sourcemap: mode !== 'production',
    rollupOptions: {
      output: {
        manualChunks: {
          // Split vendor chunks for better caching
          vendor: ['react', 'react-dom'],
          ui: ['@radix-ui/react-dialog', '@radix-ui/react-label', '@radix-ui/react-slot', '@radix-ui/react-toast'],
          dnd: ['@dnd-kit/core', '@dnd-kit/sortable', '@dnd-kit/utilities'],
        },
      },
    },
    // Optimize chunk size
    chunkSizeWarningLimit: 1000,
    // Asset handling
    assetsDir: 'assets',
    // Remove console logs in production
    target: 'esnext',
    // Reduce bundle size
    reportCompressedSize: mode === 'production',
  },
  // Performance optimizations for development
  optimizeDeps: {
    include: ['react', 'react-dom', '@wailsio/runtime'],
  },
  // Base path configuration
  base: './',
}))

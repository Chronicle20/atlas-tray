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
    // Vite 8 no longer ships esbuild; selecting it here fails the build with
    // "Cannot find package 'esbuild'". oxc is the bundled default minifier.
    minify: mode === 'production' ? 'oxc' : false,
    sourcemap: mode !== 'production',
    rollupOptions: {
      output: {
        // Split vendor chunks for better caching. Vite 8 bundles with
        // rolldown, which accepts only the function form of manualChunks —
        // the object form throws "manualChunks is not a function" at build.
        manualChunks(id: string) {
          if (!id.includes('node_modules')) return
          if (/node_modules[\\/](react|react-dom|scheduler)[\\/]/.test(id)) return 'vendor'
          if (id.includes('@radix-ui')) return 'ui'
          if (id.includes('@dnd-kit')) return 'dnd'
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

import { ripple } from '@ripple-ts/vite-plugin';
import { defineConfig } from 'vite';
import { resolve } from 'node:path';

export default defineConfig({
  plugins: [ripple({ ssr: false })],
  build: {
    target: 'es2024',
    rollupOptions: { input: {
      home: resolve(import.meta.dirname, 'index.html'),
      install: resolve(import.meta.dirname, 'install/index.html'),
      protocol: resolve(import.meta.dirname, 'protocol/index.html'),
      privacy: resolve(import.meta.dirname, 'privacy/index.html'),
    } },
  },
});

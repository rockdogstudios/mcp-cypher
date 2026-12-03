import { ripple } from '@ripple-ts/vite-plugin';
import { defineConfig } from 'vite';
import { resolve } from 'node:path';

export default defineConfig(({ isSsrBuild }) => ({
  plugins: [ripple()],
  publicDir: isSsrBuild ? false : undefined,
  build: {
    target: 'es2024',
    ...(isSsrBuild ? { rollupOptions: { output: { entryFileNames: 'prerender.mjs' } } } : {
      rollupOptions: { input: {
        home: resolve(import.meta.dirname, 'index.html'),
        install: resolve(import.meta.dirname, 'install/index.html'),
        protocol: resolve(import.meta.dirname, 'protocol/index.html'),
        privacy: resolve(import.meta.dirname, 'privacy/index.html'),
        terms: resolve(import.meta.dirname, 'terms/index.html'),
      } },
    }),
  },
}));

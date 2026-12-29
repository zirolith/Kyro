import { resolve } from 'node:path';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';
import { kyroTestFixtureApi } from './fixtureServer';

export default defineConfig({
  root: resolve(import.meta.dirname, '../..'),
  plugins: [react(), kyroTestFixtureApi()],
});

import { defineConfig, loadEnv } from 'vite';

export default defineConfig(({ mode }) => {
  const local = loadEnv(mode, process.cwd(), 'TUNTASHQ_');
  const target = process.env.TUNTASHQ_API_PROXY ?? local.TUNTASHQ_API_PROXY ?? 'http://127.0.0.1:3000';
  const proxy = { '/api': { target } };
  return {
    server: { proxy, strictPort: true },
    preview: { proxy, strictPort: true },
  };
});

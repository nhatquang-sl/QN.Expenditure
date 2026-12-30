import react from '@vitejs/plugin-react-swc';
import { defineConfig } from 'vite';
import tsconfigPaths from 'vite-tsconfig-paths';

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [react(), tsconfigPaths()],
  server: {
    port: 5174,
    proxy: {
      "/api": "http://localhost:54321",
      // trading_api (go run ./cmd/main.go in golang/trading_api); the prefix is
      // stripped, as nginx does in production.
      "/trading-api": {
        target: "http://localhost:8080",
        rewrite: (path) => path.replace(/^\/trading-api/, ""),
      },
    }
  },
});

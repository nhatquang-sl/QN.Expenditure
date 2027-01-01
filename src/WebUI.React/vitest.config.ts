import { storybookTest } from '@storybook/addon-vitest/vitest-plugin';
import { playwright } from '@vitest/browser-playwright';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { defineConfig, mergeConfig } from 'vitest/config';
import viteConfig from './vite.config';

const dirname = path.dirname(fileURLToPath(import.meta.url));

const chromium = {
  enabled: true,
  headless: true,
  provider: playwright({}),
  instances: [{ browser: 'chromium' as const }],
};

// Vitest reads this file instead of vite.config.ts, so merge the app config in: its plugins (React, tsconfig paths) must apply to stories too.
export default mergeConfig(
  viteConfig,
  defineConfig({
    // Declared up front: a dependency found mid-run makes Vite reload the test, which breaks Vitest.
    optimizeDeps: {
      include: [
        'react',
        'react/jsx-dev-runtime',
        'react-dom/client',
        'react-router-dom',
        '@mui/material',
        '@mui/material/styles',
        '@mui/x-date-pickers',
        '@mui/x-date-pickers/AdapterDayjs',
        '@storybook/react-vite',
        '@storybook/addon-themes',
      ],
    },
    test: {
      projects: [
        {
          // Every story as a test: renders, runs play functions and the accessibility check.
          extends: true,
          plugins: [storybookTest({ configDir: path.join(dirname, '.storybook'), storybookScript: 'npm run storybook -- --no-open' })],
          test: {
            name: 'storybook',
            browser: chromium,
          },
        },
        {
          // Local-only visual tests: screenshot every story and compare it with its committed baseline.
          // Baselines are made on macOS, so CI (Linux) does not run this project.
          extends: true,
          test: {
            name: 'visual',
            include: ['visual-tests/**/*.visual.test.tsx'],
            setupFiles: ['visual-tests/setup.ts'],
            browser: {
              ...chromium,
              viewport: { width: 1024, height: 768 },
              expect: {
                toMatchScreenshot: {
                  comparatorName: 'pixelmatch',
                  comparatorOptions: { threshold: 0.1, allowedMismatchedPixelRatio: 0.001 },
                },
              },
            },
          },
        },
      ],
    },
  }),
);

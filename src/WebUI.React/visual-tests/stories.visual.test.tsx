import type { Meta, StoryFn } from '@storybook/react-vite';
import { composeStories } from '@storybook/react-vite';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, describe, expect, test } from 'vitest';
import { page } from 'vitest/browser';

type StoriesModule = { default: Meta } & Record<string, StoryFn | Meta>;

const modules = import.meta.glob<StoriesModule>('../src/**/*.stories.tsx', { eager: true });

// features/trade/StatisticsCard + LargeNumbers -> features-trade-statisticscard--large-numbers
const baselineName = (file: string, story: string) =>
  `${file.replace(/^\.\.\/src\//, '').replace(/\.stories\.tsx$/, '')}--${story}`
    .replace(/([a-z0-9])([A-Z])/g, '$1-$2')
    .replace(/[^a-zA-Z0-9-]+/g, '-')
    .toLowerCase();

let root: Root | undefined;
let host: HTMLElement | undefined;

afterEach(() => {
  root?.unmount();
  host?.remove();
});

// One screenshot per story, compared with its committed baseline in __screenshots__/.
for (const [file, module] of Object.entries(modules)) {
  describe(file.replace('../src/', ''), () => {
    for (const [name, Story] of Object.entries(composeStories(module))) {
      test(name, async () => {
        host = document.createElement('div');
        host.dataset.testid = 'story-root';
        host.style.display = 'inline-block';
        host.style.minWidth = '360px';
        document.body.appendChild(host);
        root = createRoot(host);
        root.render(<Story />);
        await document.fonts.ready;
        await expect.element(page.getByTestId('story-root')).toMatchScreenshot(baselineName(file, name));
      });
    }
  });
}

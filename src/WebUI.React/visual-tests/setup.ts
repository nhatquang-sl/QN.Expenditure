import { setProjectAnnotations } from '@storybook/react-vite';
import * as preview from '../.storybook/preview';

// Portable stories need the Storybook preview (theme, decorators) applied explicitly.
setProjectAnnotations([preview]);

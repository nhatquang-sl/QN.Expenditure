import type { Meta, StoryObj } from '@storybook/react-vite';
import { StatisticsCard } from './StatisticsCard';

const meta = {
  component: StatisticsCard,
  tags: ['autodocs'],
} satisfies Meta<typeof StatisticsCard>;

export default meta;
type Story = StoryObj<typeof meta>;

// Values are pre-formatted strings, as the trade history page passes them.
export const Buy: Story = {
  args: {
    type: 'BUY',
    stats: { totalFunds: '14917.50', totalFee: '1.2000', totalSize: '0.15600000', avgPrice: '95632.69' },
  },
};

export const Sell: Story = {
  args: {
    type: 'SELL',
    stats: { totalFunds: '16164.69', totalFee: '1.3000', totalSize: '0.16900000', avgPrice: '95656.73' },
  },
};

export const ZeroValues: Story = {
  args: {
    type: 'BUY',
    stats: { totalFunds: '0.00', totalFee: '0.0000', totalSize: '0.00000000', avgPrice: '0.00' },
  },
};

export const LargeNumbers: Story = {
  args: {
    type: 'SELL',
    stats: {
      totalFunds: '12345678901.23',
      totalFee: '98765.4321',
      totalSize: '0.00012345',
      avgPrice: '123456789.99',
    },
  },
};

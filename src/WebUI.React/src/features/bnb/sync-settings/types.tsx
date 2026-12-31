import { Dayjs } from 'dayjs';
import { SpotOrderSyncSettingDto } from 'store/api-client';
import { z } from 'zod';

export type OnChangeCallback = (syncSetting: SpotOrderSyncSettingDto) => void;

export const UpdateSpotOrderSchema = z.object({
  lastSyncAt: z.custom<Dayjs>(),
});

export const CreateSpotOrderSchema = UpdateSpotOrderSchema.extend({
  symbol: z
    .string()
    .trim()
    .toUpperCase()
    .min(6, { message: 'Symbol must be at least 6 characters.' })
    .max(10, { message: 'Symbol has reached a maximum of 10 characters.' }),
});

export type UpdateSpotOrderData = z.infer<typeof UpdateSpotOrderSchema>;
export type CreateSpotOrderData = z.infer<typeof CreateSpotOrderSchema>;

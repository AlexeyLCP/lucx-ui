// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import { z } from 'zod';

export const MrttInboundSettingsSchema = z
  .object({
    subHost: z.string().default(''),
    dns: z.string().default('8.8.8.8'),
    tunAddr: z.string().default('10.66.68.0/24'),
    configDir: z.string().optional(),
    routeThroughXray: z.boolean().default(false),
    outboundTag: z.string().default(''),
  })
  .loose();
export type MrttInboundSettings = z.infer<typeof MrttInboundSettingsSchema>;

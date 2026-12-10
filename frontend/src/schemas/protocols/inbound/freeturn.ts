// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import { z } from 'zod';

import { NaiveClientSchema } from './naive';

export const FreeTurnInboundSettingsSchema = z
  .object({
    mode: z.enum(['tcp', 'udp']).default('tcp'),
    connect: z.string().trim().min(1).default('127.0.0.1:10000'),
    provider: z.enum(['vk', 'direct']).default('vk'),
    obfProfile: z.enum(['none', 'rtpopus', 'rtpopus2', 'rtpopus3']).default('none'),
    obfKey: z.string().default(''),
    obfTimingMs: z.number().int().min(0).max(60000).default(0),
    clientListen: z.string().trim().min(1).default('127.0.0.1:9000'),
    callLinks: z.string().default(''),
    authSeed: z.string().optional(),
    clients: z.array(NaiveClientSchema).default([]),
  })
  .superRefine((value, ctx) => {
    if (value.provider === 'vk' && value.callLinks.trim() === '') {
      ctx.addIssue({
        code: 'custom',
        path: ['callLinks'],
        message: 'VK provider requires a call invitation for every client.',
      });
    }
    if (value.obfProfile !== 'none' && !/^[0-9a-fA-F]{64}$/.test(value.obfKey)) {
      ctx.addIssue({
        code: 'custom',
        path: ['obfKey'],
        message: 'Obfuscation key must contain 64 hexadecimal characters.',
      });
    }
    if (value.obfProfile === 'none' && (value.obfKey.trim() !== '' || value.obfTimingMs !== 0)) {
      ctx.addIssue({
        code: 'custom',
        path: ['obfProfile'],
        message: 'Obfuscation key and timing require an obfuscation profile.',
      });
    }
    if (!/^[^\s:]+:\d{1,5}$/.test(value.connect)) {
      ctx.addIssue({
        code: 'custom',
        path: ['connect'],
        message: 'Expected host:port.',
      });
    }
    if (!/^[^\s:]+:\d{1,5}$/.test(value.clientListen)) {
      ctx.addIssue({
        code: 'custom',
        path: ['clientListen'],
        message: 'Expected host:port.',
      });
    }
  });

export type FreeTurnInboundSettings = z.infer<typeof FreeTurnInboundSettingsSchema>;

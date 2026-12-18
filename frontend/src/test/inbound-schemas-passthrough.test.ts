import { describe, expect, it } from 'vitest';

import { CsqttInboundSettingsSchema } from '@/schemas/protocols/inbound/csqtt';
import { GatewayInboundSettingsSchema } from '@/schemas/protocols/inbound/gateway';
import { MasterdnsInboundSettingsSchema } from '@/schemas/protocols/inbound/masterdns';

describe('LucX inbound schemas preserve backend-owned fields', () => {
  it('CsqttInboundSettingsSchema preserves webPass and configDir', () => {
    const parsed = CsqttInboundSettingsSchema.parse({
      listenAddr: '0.0.0.0:46000',
      password: 'secret',
      webPass: 'keep-this-webpass',
      configDir: '/custom/csqtt',
    });
    expect(parsed.webPass).toBe('keep-this-webpass');
    expect(parsed.configDir).toBe('/custom/csqtt');
  });

  it('MasterdnsInboundSettingsSchema preserves configDir', () => {
    const parsed = MasterdnsInboundSettingsSchema.parse({
      domains: 't.example.com',
      secret: 's',
      configDir: '/custom/masterdns',
    });
    expect(parsed.configDir).toBe('/custom/masterdns');
  });

  it('GatewayInboundSettingsSchema preserves enabled, routes, bindIPs, hidePanel, and snapshot', () => {
    const parsed = GatewayInboundSettingsSchema.parse({
      publicHost: 'mask.example.com',
      enabled: true,
      bindIPs: ['1.2.3.4'],
      hidePanel: true,
      routes: [{ sni: 'mask.example.com', target: '127.0.0.1:4443' }],
      panelRoutes: [{ path: '/panel', target: '127.0.0.1:2053' }],
      snapshot: [{ inboundId: 11, listen: '', port: 443 }],
    }) as Record<string, unknown>;
    expect(parsed.publicHost).toBe('mask.example.com');
    expect(parsed.enabled).toBe(true);
    expect(parsed.hidePanel).toBe(true);
    expect(parsed.bindIPs).toEqual(['1.2.3.4']);
    expect(parsed.routes).toEqual([{ sni: 'mask.example.com', target: '127.0.0.1:4443' }]);
    expect(parsed.panelRoutes).toEqual([{ path: '/panel', target: '127.0.0.1:2053' }]);
    expect(parsed.snapshot).toEqual([{ inboundId: 11, listen: '', port: 443 }]);
  });
});

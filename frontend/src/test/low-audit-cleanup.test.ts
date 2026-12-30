import { afterEach, describe, expect, it, vi } from 'vitest';
import { hostEndpointsFor } from '@/lib/hosts/host-link';
import {
  WgosocksInboundSettingsSchema,
  WgosocksMaskings,
} from '@/schemas/protocols/inbound/wgosocks';
import { sanitizeSupportUrl } from '@/pages/sub/supportUrl';

describe('LOW audit cleanup regressions', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  // Upstream resolved the same audit finding by falling back to inboundPort;
  // its audit-hardening test covers that path, so only the address-stripping
  // and explicit-port-beats-default halves stay here.
  it('keeps an explicit suffix over the default and rejects :0', () => {
    const endpoints = hostEndpointsFor(
      [
        {
          groupId: 'low-audit-port',
          inboundIds: [1],
          hosts: ['edge.example.com:443', 'zero.example.com:0', '[2001:db8::1]:0'],
          port: 8443,
        },
      ],
      1,
      443,
      'fallback.example.com',
    );

    expect(endpoints).toHaveLength(3);
    expect(endpoints[0]?.dest).toBe('edge.example.com');
    expect(endpoints[0]?.port).toBe(443);
    expect(endpoints[1]?.dest).toBe('zero.example.com');
    expect(endpoints[1]?.port).toBe(443);
    expect(endpoints[2]?.dest).toBe('2001:db8::1');
    expect(endpoints[2]?.port).toBe(443);
  });

  it('accepts STUN masking in Wgosocks inbound settings schema', () => {
    expect(WgosocksMaskings).toContain('STUN');
    const parsed = WgosocksInboundSettingsSchema.parse({
      key: 'test-secret',
      masking: 'STUN',
    });
    expect(parsed.masking).toBe('STUN');
  });

  it('avoids reload loops when cookies are disabled for en or unknown locales', async () => {
    vi.resetModules();
    const utils = await import('@/utils');
    vi.spyOn(utils.CookieManager, 'getCookie').mockReturnValue('');
    vi.spyOn(utils.CookieManager, 'setCookie').mockImplementation(() => {});
    const reload = vi.fn();

    for (const browserLang of ['en', 'en-GB', 'xx-YY', '']) {
      vi.stubGlobal('window', {
        navigator: { language: browserLang },
        location: { reload },
      });
      expect(utils.LanguageManager.getLanguage()).toBe('en-US');
    }

    expect(reload).not.toHaveBeenCalled();
  });

  it('allows safe subscription support URLs and rejects dangerous schemes', () => {
    expect(sanitizeSupportUrl('https://t.me/support')).toBe('https://t.me/support');
    expect(sanitizeSupportUrl('http://help.example.com')).toBe('http://help.example.com');
    expect(sanitizeSupportUrl('tg://resolve?domain=support')).toBe('tg://resolve?domain=support');
    expect(sanitizeSupportUrl('viber://chat?number=%2B15551234567')).toBe(
      'viber://chat?number=%2B15551234567',
    );
    expect(sanitizeSupportUrl('whatsapp://send?phone=15551234567')).toBe(
      'whatsapp://send?phone=15551234567',
    );
    expect(sanitizeSupportUrl('discord://discord.gg/support')).toBe('discord://discord.gg/support');
    expect(sanitizeSupportUrl('mailto:help@example.com')).toBe('mailto:help@example.com');
    expect(sanitizeSupportUrl('tel:+15551234567')).toBe('tel:+15551234567');
    expect(sanitizeSupportUrl('  https://example.com/help  ')).toBe('https://example.com/help');

    expect(sanitizeSupportUrl('javascript:alert(1)')).toBe('');
    expect(sanitizeSupportUrl('JavaScript:alert(1)')).toBe('');
    expect(sanitizeSupportUrl('javascript://%0aalert(1)')).toBe('');
    expect(sanitizeSupportUrl('data:text/html,<script>alert(1)</script>')).toBe('');
    expect(sanitizeSupportUrl('vbscript:msgbox(1)')).toBe('');
    expect(sanitizeSupportUrl('file:///etc/passwd')).toBe('');
    expect(sanitizeSupportUrl('blob:https://example.com/uuid')).toBe('');
    expect(sanitizeSupportUrl('about:blank')).toBe('');
    expect(sanitizeSupportUrl('https://example.com/\nfoo')).toBe('');
    expect(sanitizeSupportUrl('tel:')).toBe('');
    expect(sanitizeSupportUrl('mailto:')).toBe('');
    expect(sanitizeSupportUrl('viber://')).toBe('');
    expect(sanitizeSupportUrl('')).toBe('');
  });
});

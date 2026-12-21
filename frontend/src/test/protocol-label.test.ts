import { describe, expect, it } from 'vitest';

import { protocolLabel } from '@/lib/xray/protocol-label';
import { Protocols } from '@/schemas/primitives/protocol';

describe('protocolLabel', () => {
  it('marks fork-only protocols with "(LucX)" and passes upstream keys through', () => {
    expect(protocolLabel('awg')).toBe('AmneziaWG (LucX)');
    expect(protocolLabel('naive')).toBe('NaiveProxy (LucX)');
    expect(protocolLabel('mrtt')).toBe('MRTT (LucX)');
    expect(protocolLabel('tuic')).toBe('TUIC');
    expect(protocolLabel('vless')).toBe('vless');
    expect(protocolLabel('amneziawg')).toBe('amneziawg');
  });

  it('renders a non-empty label for every known protocol', () => {
    for (const p of Object.values(Protocols)) {
      expect(protocolLabel(p)).not.toBe('');
    }
  });
});

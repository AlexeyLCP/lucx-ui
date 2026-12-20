import { describe, expect, it, vi } from 'vitest';
import { fireEvent, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

import ClientFormModal from '@/pages/clients/ClientFormModal';
import type { ClientRecord, InboundOption } from '@/hooks/useClients';
import { Wireguard } from '@/utils';
import { renderWithProviders } from './test-utils';

const wgInbound = {
  id: 1,
  tag: 'wg-in',
  remark: 'WG',
  protocol: 'wireguard',
  port: 51820,
  enable: true,
} as unknown as InboundOption;

const initialKeypair = Wireguard.generateKeypair();

const wgClient = {
  id: 10,
  email: 'wg-user',
  subId: 'sub-wg',
  enable: true,
  inboundIds: [1],
  privateKey: initialKeypair.privateKey,
  publicKey: initialKeypair.publicKey,
  allowedIPs: '10.0.0.2/32',
} as unknown as ClientRecord;

function renderWireguardModal() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  renderWithProviders(
    <QueryClientProvider client={queryClient}>
      <ClientFormModal
        open
        mode="edit"
        client={wgClient}
        inbounds={[wgInbound]}
        attachedIds={[wgInbound.id]}
        save={vi.fn().mockResolvedValue(null)}
        onOpenChange={() => {}}
      />
    </QueryClientProvider>,
  );

  const tab = Array.from(document.querySelectorAll('.ant-tabs-tab')).find(
    (t) => (t.textContent ?? '').trim() === 'Credentials',
  );
  if (!tab) throw new Error('Credentials tab not found');
  fireEvent.click(tab);
}

function getInputForLabel(labelText: string): HTMLInputElement {
  const label = Array.from(document.querySelectorAll('.ant-form-item-label label')).find(
    (el) => (el.textContent ?? '').trim() === labelText,
  );
  const item = label?.closest('.ant-form-item');
  const input = item?.querySelector('input') as HTMLInputElement | null;
  if (!input) throw new Error(`Input not found for label: ${labelText}`);
  return input;
}

describe('ClientFormModal WireGuard private key input', () => {
  it('clears publicKey without throwing on invalid or short base64 and derives key on valid 32-byte input', async () => {
    renderWireguardModal();

    const privInput = await waitFor(() => getInputForLabel('WireGuard Private Key'));
    const pubInput = getInputForLabel('WireGuard Public Key');
    expect(pubInput.value).toBe(initialKeypair.publicKey);

    fireEvent.change(privInput, { target: { value: 'not!valid!base64' } });
    expect(privInput.value).toBe('not!valid!base64');
    expect(pubInput.value).toBe('');

    fireEvent.change(privInput, { target: { value: 'AAAA' } });
    expect(privInput.value).toBe('AAAA');
    expect(pubInput.value).toBe('');

    fireEvent.change(privInput, { target: { value: btoa('x'.repeat(33)) } });
    expect(pubInput.value).toBe('');

    fireEvent.change(privInput, {
      target: { value: 'dwdtCnMYpX08FsFyUbJmRd9ML4frwJkqsXf7pR25LCo=' },
    });
    expect(pubInput.value).toBe('hSDwCYkwp1R0i33ctD73Wg2/Og0mOBr066SpjqqbTmo=');
  });
});

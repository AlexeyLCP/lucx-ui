import type { HostRecord } from '@/schemas/api/host';
import { hostLinksClosed, withHostEndpoints } from '@/lib/hosts/host-link';
import { inboundFromDb } from '@/lib/xray/inbound-from-db';
import {
  type GenWireguardFanoutInput,
  genAmneziaWGPeerConfigs,
  genAmneziaWGPeerLinks,
  genAwgConfig,
  genAwgLink,
  genWireguardPeerConfigs,
  genWireguardPeerLinks,
  preferPublicHost,
  resolveAddr,
  tunnelEndpoints,
  tunnelPeerRemark,
} from '@/lib/xray/inbound-link';
import type { AwgInboundSettings } from '@/schemas/protocols/inbound/awg';

import type { DBInboundLike } from './types';

export function infoLinkInput(
  dbInbound: DBInboundLike,
  hosts: HostRecord[],
  nodeAddress = '',
  publicHost = '',
  peerOffset = 0,
  hostAwgSupport?: GenWireguardFanoutInput['hostAwgSupport'],
): GenWireguardFanoutInput | undefined {
  const baseInbound = inboundFromDb(dbInbound);
  if (hostLinksClosed(baseInbound, dbInbound.id, hosts)) return undefined;
  const fallbackHostname = preferPublicHost(window.location.hostname, publicHost);
  return {
    inbound: withHostEndpoints(baseInbound, dbInbound.id, hosts, nodeAddress, fallbackHostname),
    remark: dbInbound.remark,
    hostOverride: nodeAddress,
    fallbackHostname,
    peerOffset,
    // LUCX-HOOK: skip the local host-capability gate until /server/status has resolved.
    nodeId: hostAwgSupport !== undefined ? dbInbound.nodeId : undefined,
    hostAwgSupport,
  };
}

export function awgPeerOutputs(input: GenWireguardFanoutInput) {
  const settings = input.inbound.settings as AwgInboundSettings;
  const clients = settings.clients ?? [];
  const offset = input.peerOffset ?? 0;
  const endpoints = tunnelEndpoints(
    input.inbound,
    resolveAddr(input.inbound, input.hostOverride ?? '', input.fallbackHostname),
  );
  const render = (gen: typeof genAwgConfig) =>
    clients.map((client, i) =>
      endpoints.map((endpoint) =>
        gen({
          settings,
          address: endpoint.address,
          port: endpoint.port,
          remark: tunnelPeerRemark(input.remark ?? '', endpoint.remark, offset + i, client),
          peerIndex: i,
          nodeId: input.nodeId,
          hostAwgSupport: input.hostAwgSupport,
        }),
      ),
    );
  return { configs: render(genAwgConfig), links: render(genAwgLink) };
}

export function tunnelInfoOutputs(input?: GenWireguardFanoutInput) {
  switch (input?.inbound.protocol) {
    case 'wireguard':
      return { configs: genWireguardPeerConfigs(input), links: genWireguardPeerLinks(input) };
    case 'amneziawg':
      return { configs: genAmneziaWGPeerConfigs(input), links: genAmneziaWGPeerLinks(input) };
    case 'awg':
      return awgPeerOutputs(input);
    default:
      return { configs: [], links: [] };
  }
}

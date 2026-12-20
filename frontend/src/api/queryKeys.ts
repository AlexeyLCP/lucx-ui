export const keys = {
  sponsors: () => ['sponsors'] as const,
  server: {
    status: () => ['server', 'status'] as const,
    networkInterfaces: () => ['server', 'networkInterfaces'] as const,
    fail2banStatus: () => ['server', 'fail2banStatus'] as const,
  },
  nodes: {
    root: () => ['nodes'] as const,
    list: () => ['nodes', 'list'] as const,
  },
  hosts: {
    root: () => ['hosts'] as const,
    list: () => ['hosts', 'list'] as const,
    raw: () => ['hosts', 'raw'] as const,
    byInbound: (inboundId: number) => ['hosts', 'byInbound', inboundId] as const,
    tags: () => ['hosts', 'tags'] as const,
  },
  subBalancers: {
    root: () => ['sub-balancers'] as const,
    list: () => ['sub-balancers', 'list'] as const,
  },
  settings: {
    root: () => ['settings'] as const,
    all: () => ['settings', 'all'] as const,
    defaults: () => ['settings', 'defaults'] as const,
    factoryDefaults: () => ['settings', 'factoryDefaults'] as const,
  },
  inbounds: {
    root: () => ['inbounds'] as const,
    slim: () => ['inbounds', 'slim'] as const,
    options: () => ['inbounds', 'options'] as const,
    amneziawgKernelReadiness: () => ['inbounds', 'amneziawgKernelReadiness'] as const,
  },
  clients: {
    root: () => ['clients'] as const,
    list: (params: unknown) => ['clients', 'list', params] as const,
    all: () => ['clients', 'all'] as const,
    onlines: () => ['clients', 'onlines'] as const,
    onlinesByGuid: () => ['clients', 'onlinesByGuid'] as const,
    activeInbounds: () => ['clients', 'activeInbounds'] as const,
    lastOnline: () => ['clients', 'lastOnline'] as const,
    groups: () => ['clients', 'groups'] as const,
    usageHistory: (email: string) => ['clients', 'usageHistory', email] as const,
  },
  xray: {
    root: () => ['xray'] as const,
    config: () => ['xray', 'config'] as const,
    outboundsTraffic: () => ['xray', 'outboundsTraffic'] as const,
    geodata: {
      root: () => ['xray', 'geodata'] as const,
      files: () => ['xray', 'geodata', 'files'] as const,
      categories: (file: string, query: string) =>
        ['xray', 'geodata', 'categories', file, query] as const,
      entries: (file: string, code: string, query: string, offset: number, limit: number) =>
        ['xray', 'geodata', 'entries', file, code, query, offset, limit] as const,
    },
  },
  // LUCX-HOOK: tunnel sidecars (NaiveProxy, olcRTC, qWDTT, mieru, TrustTunnel)
  tunnels: {
    root: () => ['tunnels'] as const,
    naiveStatus: () => ['tunnels', 'naiveStatus'] as const,
    olcrtcStatus: () => ['tunnels', 'olcrtcStatus'] as const,
    qwdttStatus: () => ['tunnels', 'qwdttStatus'] as const,
    csqttStatus: () => ['tunnels', 'csqttStatus'] as const,
    mrttStatus: () => ['tunnels', 'mrttStatus'] as const,
    masterdnsStatus: () => ['tunnels', 'masterdnsStatus'] as const,
    aivpnStatus: () => ['tunnels', 'aivpnStatus'] as const,
    aivpnClients: (inboundId: number) => ['tunnels', 'aivpnClients', String(inboundId)] as const,
    openfluxStatus: () => ['tunnels', 'openfluxStatus'] as const,
    mieruStatus: () => ['tunnels', 'mieruStatus'] as const,
    trustTunnelStatus: () => ['tunnels', 'trustTunnelStatus'] as const,
    anytlsStatus: () => ['tunnels', 'anytlsStatus'] as const,
    wgoStatus: () => ['tunnels', 'wgoStatus'] as const, // LUCX-HOOK: wgobfs
    tproxyStatus: () => ['tunnels', 'tproxyStatus'] as const,
    mtproxyStatus: () => ['tunnels', 'mtproxyStatus'] as const,
    telemtStatus: () => ['tunnels', 'telemtStatus'] as const,
    mtprotoZigStatus: () => ['tunnels', 'mtprotoZigStatus'] as const,
  },
  // LUCX-HOOK: scanner guard (ipset banning of RKN scanner subnets) + clean-ip tool
  scanguard: () => ['scanguard'] as const,
  cleanIp: () => ['cleanip'] as const,
  // END LUCX-HOOK
} as const;

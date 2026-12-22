// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import { z } from 'zod';

import { HttpUtil, Msg } from '@/utils';
import { parseMsg } from '@/utils/zodValidate';
import {
  NaiveConfigSchema,
  NaiveStatusSchema,
  OlcrtcStatusSchema,
  QwdttStatusSchema,
  MieruStatusSchema,
  TrustTunnelStatusSchema,
  AnytlsStatusSchema,
  TproxyStatusSchema,
  CsqttStatusSchema,
  MrttStatusSchema,
  MasterdnsStatusSchema,
  AivpnStatusSchema,
  OpenfluxStatusSchema,
  type NaiveConfig,
  type NaiveStatus,
  type OlcrtcConfig,
  type OlcrtcStatus,
  type QwdttConfig,
  type QwdttStatus,
  type MieruStatus,
  type TrustTunnelStatus,
  type AnytlsStatus,
  type TproxyStatus,
  type CsqttStatus,
  type MrttStatus,
  type MasterdnsStatus,
  type AivpnStatus,
  type OpenfluxStatus,
} from '@/schemas/tunnel';
import type { AivpnClient } from '@/schemas/protocols/inbound/aivpn';

export type {
  NaiveConfig,
  NaiveStatus,
  OlcrtcConfig,
  OlcrtcStatus,
  QwdttConfig,
  QwdttStatus,
  MieruStatus,
  TrustTunnelStatus,
  AnytlsStatus,
  TproxyStatus,
  CsqttStatus,
  MrttStatus,
  MasterdnsStatus,
  AivpnStatus,
  OpenfluxStatus,
};

// AIVPN client row mirrors the Go tunnel.AivpnClient payload.
export type AivpnClientPayload = AivpnClient;

// JSON_HEADERS is load-bearing on every POST (lucx.69 lesson).
const JSON_HEADERS = { headers: { 'Content-Type': 'application/json' } };

const NAIVE = '/panel/api/tunnel/naive';
const OLCRTC = '/panel/api/tunnel/olcrtc';
const QWDTT = '/panel/api/tunnel/qwdtt';
const CSQTT = '/panel/api/tunnel/csqtt';
const MRTT = '/panel/api/tunnel/mrtt';
const MASTERDNS = '/panel/api/tunnel/masterdns';
const AIVPN = '/panel/api/tunnel/aivpn';
const OPENFLUX = '/panel/api/tunnel/openflux';
const MIERU = '/panel/api/tunnel/mieru';
const TRUSTTUNNEL = '/panel/api/tunnel/trusttunnel';
const ANYTLS = '/panel/api/tunnel/anytls';
const WGO = '/panel/api/tunnel/wgo'; // LUCX-HOOK: wgobfs
const TPROXY = '/panel/api/tunnel/tproxy';
const MTPROXY = '/panel/api/tunnel/mtproxy';
const TELEMT = '/panel/api/tunnel/telemt';
const MTPROTO_ZIG = '/panel/api/tunnel/mtproto-zig';

export const tunnelsApi = {
  status: async (): Promise<Msg<NaiveStatus>> => {
    const raw = await HttpUtil.get<NaiveStatus>(`${NAIVE}/status`, undefined, { silent: true });
    return parseMsg(raw, NaiveStatusSchema, 'tunnel/status');
  },
  config: async (): Promise<Msg<NaiveConfig>> => {
    const raw = await HttpUtil.get<NaiveConfig>(`${NAIVE}/config`, undefined, { silent: true });
    return parseMsg(raw, NaiveConfigSchema, 'tunnel/config');
  },
  saveConfig: async (cfg: NaiveConfig): Promise<Msg<NaiveStatus>> => {
    const raw = await HttpUtil.post<NaiveStatus>(`${NAIVE}/config`, cfg, JSON_HEADERS);
    return parseMsg(raw, NaiveStatusSchema, 'tunnel/saveConfig');
  },
  start: (): Promise<Msg<null>> => HttpUtil.post<null>(`${NAIVE}/start`, {}, JSON_HEADERS),
  stop: (): Promise<Msg<null>> => HttpUtil.post<null>(`${NAIVE}/stop`, {}, JSON_HEADERS),
  restart: (): Promise<Msg<null>> => HttpUtil.post<null>(`${NAIVE}/restart`, {}, JSON_HEADERS),
  logs: (lines = 200): Promise<Msg<string[]>> =>
    HttpUtil.get<string[]>(`${NAIVE}/logs?lines=${lines}`),
  preview: async (cfg: NaiveConfig): Promise<Msg<{ caddyfile: string }>> => {
    const raw = await HttpUtil.post<{ caddyfile: string }>(`${NAIVE}/preview`, cfg, JSON_HEADERS);
    return parseMsg(raw, z.object({ caddyfile: z.string() }), 'tunnel/preview');
  },
  validate: async (text: string): Promise<Msg<{ valid: boolean }>> => {
    const raw = await HttpUtil.post<{ valid: boolean }>(
      `${NAIVE}/validate`,
      { text },
      JSON_HEADERS,
    );
    return parseMsg(raw, z.object({ valid: z.boolean() }), 'tunnel/validate');
  },
  download: (url: string, sha256?: string): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${NAIVE}/download`, { url, sha256 }, JSON_HEADERS),
  upload: (file: File): Promise<Msg<null>> => {
    const fd = new FormData();
    fd.append('file', file);
    return HttpUtil.post<null>(`${NAIVE}/upload`, fd);
  },
  deleteBinary: (): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${NAIVE}/deleteBinary`, {}, JSON_HEADERS),
  // Rotates one NaiveProxy client's credentials (#272): mints a fresh
  // per-client salt server-side; only this client's link changes.
  rotateNaiveClient: (
    inboundId: number,
    email: string,
  ): Promise<Msg<{ user: string; pass: string }>> =>
    HttpUtil.post<{ user: string; pass: string }>(
      `${NAIVE}/rotateClient`,
      { inboundId, email },
      JSON_HEADERS,
    ),

  olcrtcStatus: async (): Promise<Msg<OlcrtcStatus>> => {
    const raw = await HttpUtil.get<OlcrtcStatus>(`${OLCRTC}/status`, undefined, { silent: true });
    return parseMsg(raw, OlcrtcStatusSchema, 'tunnel/olcrtcStatus');
  },
  olcrtcSaveConfig: async (cfg: OlcrtcConfig): Promise<Msg<OlcrtcStatus>> => {
    const raw = await HttpUtil.post<OlcrtcStatus>(`${OLCRTC}/config`, cfg, JSON_HEADERS);
    return parseMsg(raw, OlcrtcStatusSchema, 'tunnel/olcrtcSaveConfig');
  },
  olcrtcStart: (): Promise<Msg<null>> => HttpUtil.post<null>(`${OLCRTC}/start`, {}, JSON_HEADERS),
  olcrtcStop: (): Promise<Msg<null>> => HttpUtil.post<null>(`${OLCRTC}/stop`, {}, JSON_HEADERS),
  olcrtcRestart: (): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${OLCRTC}/restart`, {}, JSON_HEADERS),
  olcrtcLogs: (lines = 200): Promise<Msg<string[]>> =>
    HttpUtil.get<string[]>(`${OLCRTC}/logs?lines=${lines}`),
  olcrtcPreview: async (cfg: OlcrtcConfig): Promise<Msg<{ yaml: string }>> => {
    const raw = await HttpUtil.post<{ yaml: string }>(`${OLCRTC}/preview`, cfg, JSON_HEADERS);
    return parseMsg(raw, z.object({ yaml: z.string() }), 'tunnel/olcrtcPreview');
  },
  olcrtcDownload: (url: string, sha256?: string): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${OLCRTC}/download`, { url, sha256 }, JSON_HEADERS),
  olcrtcUpload: (file: File): Promise<Msg<null>> => {
    const fd = new FormData();
    fd.append('file', file);
    return HttpUtil.post<null>(`${OLCRTC}/upload`, fd);
  },
  olcrtcDeleteBinary: (): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${OLCRTC}/deleteBinary`, {}, JSON_HEADERS),

  qwdttStatus: async (): Promise<Msg<QwdttStatus>> => {
    const raw = await HttpUtil.get<QwdttStatus>(`${QWDTT}/status`, undefined, { silent: true });
    return parseMsg(raw, QwdttStatusSchema, 'tunnel/qwdttStatus');
  },
  qwdttSaveConfig: async (cfg: QwdttConfig): Promise<Msg<QwdttStatus>> => {
    const raw = await HttpUtil.post<QwdttStatus>(`${QWDTT}/config`, cfg, JSON_HEADERS);
    return parseMsg(raw, QwdttStatusSchema, 'tunnel/qwdttSaveConfig');
  },
  qwdttStart: (): Promise<Msg<null>> => HttpUtil.post<null>(`${QWDTT}/start`, {}, JSON_HEADERS),
  qwdttStop: (): Promise<Msg<null>> => HttpUtil.post<null>(`${QWDTT}/stop`, {}, JSON_HEADERS),
  qwdttRestart: (): Promise<Msg<null>> => HttpUtil.post<null>(`${QWDTT}/restart`, {}, JSON_HEADERS),
  qwdttLogs: (lines = 200): Promise<Msg<string[]>> =>
    HttpUtil.get<string[]>(`${QWDTT}/logs?lines=${lines}`),
  qwdttDownload: (url: string, sha256?: string): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${QWDTT}/download`, { url, sha256 }, JSON_HEADERS),
  qwdttUpload: (file: File): Promise<Msg<null>> => {
    const fd = new FormData();
    fd.append('file', file);
    return HttpUtil.post<null>(`${QWDTT}/upload`, fd);
  },
  qwdttDeleteBinary: (): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${QWDTT}/deleteBinary`, {}, JSON_HEADERS),

  csqttStatus: async (): Promise<Msg<CsqttStatus>> => {
    const raw = await HttpUtil.get<CsqttStatus>(`${CSQTT}/status`, undefined, { silent: true });
    return parseMsg(raw, CsqttStatusSchema, 'tunnel/csqttStatus');
  },
  csqttLogs: (lines = 200): Promise<Msg<string[]>> =>
    HttpUtil.get<string[]>(`${CSQTT}/logs?lines=${lines}`),
  csqttDownload: (url: string, sha256?: string): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${CSQTT}/download`, { url, sha256 }, JSON_HEADERS),
  csqttUpload: (file: File): Promise<Msg<null>> => {
    const fd = new FormData();
    fd.append('file', file);
    return HttpUtil.post<null>(`${CSQTT}/upload`, fd);
  },
  csqttDeleteBinary: (): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${CSQTT}/deleteBinary`, {}, JSON_HEADERS),

  mrttStatus: async (): Promise<Msg<MrttStatus>> => {
    const raw = await HttpUtil.get<MrttStatus>(`${MRTT}/status`, undefined, { silent: true });
    return parseMsg(raw, MrttStatusSchema, 'tunnel/mrttStatus');
  },
  mrttLogs: (lines = 200): Promise<Msg<string[]>> =>
    HttpUtil.get<string[]>(`${MRTT}/logs?lines=${lines}`),
  mrttDownload: (url: string, sha256?: string): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${MRTT}/download`, { url, sha256 }, JSON_HEADERS),
  mrttUpload: (file: File): Promise<Msg<null>> => {
    const fd = new FormData();
    fd.set('file', file);
    return HttpUtil.post<null>(`${MRTT}/upload`, fd);
  },
  mrttDeleteBinary: (): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${MRTT}/deleteBinary`, {}, JSON_HEADERS),

  masterdnsStatus: async (): Promise<Msg<MasterdnsStatus>> => {
    const raw = await HttpUtil.get<MasterdnsStatus>(`${MASTERDNS}/status`, undefined, {
      silent: true,
    });
    return parseMsg(raw, MasterdnsStatusSchema, 'tunnel/masterdnsStatus');
  },
  masterdnsLogs: (lines = 200): Promise<Msg<string[]>> =>
    HttpUtil.get<string[]>(`${MASTERDNS}/logs?lines=${lines}`),
  masterdnsDownload: (url: string, sha256?: string): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${MASTERDNS}/download`, { url, sha256 }, JSON_HEADERS),
  masterdnsUpload: (file: File): Promise<Msg<null>> => {
    const fd = new FormData();
    fd.set('file', file);
    return HttpUtil.post<null>(`${MASTERDNS}/upload`, fd);
  },
  masterdnsDeleteBinary: (): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${MASTERDNS}/deleteBinary`, {}, JSON_HEADERS),

  aivpnStatus: async (): Promise<Msg<AivpnStatus>> => {
    const raw = await HttpUtil.get<AivpnStatus>(`${AIVPN}/status`, undefined, { silent: true });
    return parseMsg(raw, AivpnStatusSchema, 'tunnel/aivpnStatus');
  },
  aivpnLogs: (lines = 200): Promise<Msg<string[]>> =>
    HttpUtil.get<string[]>(`${AIVPN}/logs?lines=${lines}`),
  aivpnDownload: (url: string, sha256?: string): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${AIVPN}/download`, { url, sha256 }, JSON_HEADERS),
  aivpnUpload: (file: File): Promise<Msg<null>> => {
    const fd = new FormData();
    fd.append('file', file);
    return HttpUtil.post<null>(`${AIVPN}/upload`, fd);
  },
  aivpnDeleteBinary: (): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${AIVPN}/deleteBinary`, {}, JSON_HEADERS),
  // AIVPN clients live in the core DB; the panel relays through its
  // management API. List/enable/delete take the inbound id as the anchor.
  aivpnClients: (inboundId: number): Promise<Msg<AivpnClient[]>> =>
    HttpUtil.get<AivpnClient[]>(`${AIVPN}/clients?inboundId=${inboundId}`),
  aivpnClientKey: (inboundId: number, clientId: string): Promise<Msg<string>> =>
    HttpUtil.get<string>(
      `${AIVPN}/clientKey?inboundId=${inboundId}&clientId=${encodeURIComponent(clientId)}`,
    ),
  aivpnAddClient: (inboundId: number, name: string): Promise<Msg<AivpnClient>> =>
    HttpUtil.post<AivpnClient>(`${AIVPN}/clients/add`, { inboundId, name }, JSON_HEADERS),
  aivpnEnableClient: (inboundId: number, clientId: string, enabled: boolean): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${AIVPN}/clients/enable`, { inboundId, clientId, enabled }, JSON_HEADERS),
  aivpnDeleteClient: (inboundId: number, clientId: string): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${AIVPN}/clients/delete`, { inboundId, clientId }, JSON_HEADERS),

  openfluxStatus: async (): Promise<Msg<OpenfluxStatus>> => {
    const raw = await HttpUtil.get<OpenfluxStatus>(`${OPENFLUX}/status`, undefined, {
      silent: true,
    });
    return parseMsg(raw, OpenfluxStatusSchema, 'tunnel/openfluxStatus');
  },
  openfluxLogs: (lines = 200): Promise<Msg<string[]>> =>
    HttpUtil.get<string[]>(`${OPENFLUX}/logs?lines=${lines}`),
  openfluxDownload: (url: string, sha256?: string): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${OPENFLUX}/download`, { url, sha256 }, JSON_HEADERS),
  openfluxUpload: (file: File): Promise<Msg<null>> => {
    const fd = new FormData();
    fd.append('file', file);
    return HttpUtil.post<null>(`${OPENFLUX}/upload`, fd);
  },
  openfluxDeleteBinary: (): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${OPENFLUX}/deleteBinary`, {}, JSON_HEADERS),

  mieruStatus: async (): Promise<Msg<MieruStatus>> => {
    const raw = await HttpUtil.get<MieruStatus>(`${MIERU}/status`, undefined, { silent: true });
    return parseMsg(raw, MieruStatusSchema, 'tunnel/mieruStatus');
  },
  mieruLogs: (lines = 200): Promise<Msg<string[]>> =>
    HttpUtil.get<string[]>(`${MIERU}/logs?lines=${lines}`),
  mieruDownload: (url: string, sha256?: string): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${MIERU}/download`, { url, sha256 }, JSON_HEADERS),
  mieruUpload: (file: File): Promise<Msg<null>> => {
    const fd = new FormData();
    fd.append('file', file);
    return HttpUtil.post<null>(`${MIERU}/upload`, fd);
  },
  mieruDeleteBinary: (): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${MIERU}/deleteBinary`, {}, JSON_HEADERS),

  trustTunnelStatus: async (): Promise<Msg<TrustTunnelStatus>> => {
    const raw = await HttpUtil.get<TrustTunnelStatus>(`${TRUSTTUNNEL}/status`, undefined, {
      silent: true,
    });
    return parseMsg(raw, TrustTunnelStatusSchema, 'tunnel/trustTunnelStatus');
  },
  trustTunnelLogs: (lines = 200): Promise<Msg<string[]>> =>
    HttpUtil.get<string[]>(`${TRUSTTUNNEL}/logs?lines=${lines}`),
  trustTunnelDownload: (url: string, sha256?: string): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${TRUSTTUNNEL}/download`, { url, sha256 }, JSON_HEADERS),
  trustTunnelUpload: (file: File): Promise<Msg<null>> => {
    const fd = new FormData();
    fd.append('file', file);
    return HttpUtil.post<null>(`${TRUSTTUNNEL}/upload`, fd);
  },
  trustTunnelDeleteBinary: (): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${TRUSTTUNNEL}/deleteBinary`, {}, JSON_HEADERS),

  anytlsStatus: async (): Promise<Msg<AnytlsStatus>> => {
    const raw = await HttpUtil.get<AnytlsStatus>(`${ANYTLS}/status`, undefined, { silent: true });
    return parseMsg(raw, AnytlsStatusSchema, 'tunnel/anytlsStatus');
  },
  anytlsLogs: (lines = 200): Promise<Msg<string[]>> =>
    HttpUtil.get<string[]>(`${ANYTLS}/logs?lines=${lines}`),
  anytlsDownload: (url: string, sha256?: string): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${ANYTLS}/download`, { url, sha256 }, JSON_HEADERS),
  anytlsUpload: (file: File): Promise<Msg<null>> => {
    const fd = new FormData();
    fd.append('file', file);
    return HttpUtil.post<null>(`${ANYTLS}/upload`, fd);
  },
  anytlsDeleteBinary: (): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${ANYTLS}/deleteBinary`, {}, JSON_HEADERS),

  wgoStatus: async (): Promise<Msg<AnytlsStatus>> => {
    const raw = await HttpUtil.get<AnytlsStatus>(`${WGO}/status`, undefined, { silent: true });
    return parseMsg(raw, AnytlsStatusSchema, 'tunnel/wgoStatus');
  },
  wgoLogs: (lines = 200): Promise<Msg<string[]>> =>
    HttpUtil.get<string[]>(`${WGO}/logs?lines=${lines}`),
  wgoDownload: (url: string, sha256?: string): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${WGO}/download`, { url, sha256 }, JSON_HEADERS),
  wgoUpload: (file: File): Promise<Msg<null>> => {
    const fd = new FormData();
    fd.append('file', file);
    return HttpUtil.post<null>(`${WGO}/upload`, fd);
  },
  wgoDeleteBinary: (): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${WGO}/deleteBinary`, {}, JSON_HEADERS),

  tproxyStatus: async (): Promise<Msg<TproxyStatus>> => {
    const raw = await HttpUtil.get<TproxyStatus>(`${TPROXY}/status`, undefined, { silent: true });
    return parseMsg(raw, TproxyStatusSchema, 'tunnel/tproxyStatus');
  },
  tproxyLogs: (lines = 200): Promise<Msg<string[]>> =>
    HttpUtil.get<string[]>(`${TPROXY}/logs?lines=${lines}`),
  tproxyDownload: (url: string, sha256?: string): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${TPROXY}/download`, { url, sha256 }, JSON_HEADERS),
  tproxyUpload: (file: File): Promise<Msg<null>> => {
    const fd = new FormData();
    fd.append('file', file);
    return HttpUtil.post<null>(`${TPROXY}/upload`, fd);
  },
  tproxyDeleteBinary: (): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${TPROXY}/deleteBinary`, {}, JSON_HEADERS),
  tproxyUploadSite: (id: number, file: File): Promise<Msg<null>> => {
    const fd = new FormData();
    fd.append('file', file);
    return HttpUtil.post<null>(`${TPROXY}/uploadSite?id=${id}`, fd);
  },
  tproxySiteFiles: (id: number): Promise<Msg<string[]>> =>
    HttpUtil.get<string[]>(`${TPROXY}/site?id=${id}`, undefined, { silent: true }),

  mtproxyStatus: async (): Promise<Msg<TproxyStatus>> => {
    const raw = await HttpUtil.get<TproxyStatus>(`${MTPROXY}/status`, undefined, { silent: true });
    return parseMsg(raw, TproxyStatusSchema, 'tunnel/mtproxyStatus');
  },
  mtproxyLogs: (lines = 200): Promise<Msg<string[]>> =>
    HttpUtil.get<string[]>(`${MTPROXY}/logs?lines=${lines}`),
  mtproxyDownload: (url: string, sha256?: string): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${MTPROXY}/download`, { url, sha256 }, JSON_HEADERS),
  mtproxyUpload: (file: File): Promise<Msg<null>> => {
    const fd = new FormData();
    fd.append('file', file);
    return HttpUtil.post<null>(`${MTPROXY}/upload`, fd);
  },
  mtproxyDeleteBinary: (): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${MTPROXY}/deleteBinary`, {}, JSON_HEADERS),
  telemtStatus: async (): Promise<Msg<TproxyStatus>> => {
    const raw = await HttpUtil.get<TproxyStatus>(`${TELEMT}/status`, undefined, { silent: true });
    return parseMsg(raw, TproxyStatusSchema, 'tunnel/telemtStatus');
  },
  telemtLogs: (lines = 200): Promise<Msg<string[]>> =>
    HttpUtil.get<string[]>(`${TELEMT}/logs?lines=${lines}`),
  telemtDownload: (url: string, sha256?: string): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${TELEMT}/download`, { url, sha256 }, JSON_HEADERS),
  telemtUpload: (file: File): Promise<Msg<null>> => {
    const fd = new FormData();
    fd.append('file', file);
    return HttpUtil.post<null>(`${TELEMT}/upload`, fd);
  },
  telemtDeleteBinary: (): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${TELEMT}/deleteBinary`, {}, JSON_HEADERS),
  mtprotoZigStatus: async (): Promise<Msg<TproxyStatus>> => {
    const raw = await HttpUtil.get<TproxyStatus>(`${MTPROTO_ZIG}/status`, undefined, {
      silent: true,
    });
    return parseMsg(raw, TproxyStatusSchema, 'tunnel/mtprotoZigStatus');
  },
  mtprotoZigLogs: (lines = 200): Promise<Msg<string[]>> =>
    HttpUtil.get<string[]>(`${MTPROTO_ZIG}/logs?lines=${lines}`),
  mtprotoZigDownload: (url: string, sha256?: string): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${MTPROTO_ZIG}/download`, { url, sha256 }, JSON_HEADERS),
  mtprotoZigUpload: (file: File): Promise<Msg<null>> => {
    const fd = new FormData();
    fd.append('file', file);
    return HttpUtil.post<null>(`${MTPROTO_ZIG}/upload`, fd);
  },
  mtprotoZigDeleteBinary: (): Promise<Msg<null>> =>
    HttpUtil.post<null>(`${MTPROTO_ZIG}/deleteBinary`, {}, JSON_HEADERS),
};

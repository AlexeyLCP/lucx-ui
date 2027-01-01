import { useClientWireguardDevices } from '@/hooks/useClientWireguardDevices';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import {
  Alert,
  Button,
  Collapse,
  Empty,
  Modal,
  Segmented,
  Select,
  Space,
  Spin,
  Tag,
  Typography,
} from 'antd';
import { LockOutlined } from '@ant-design/icons';
import { HttpUtil } from '@/utils';
import type { HappLinkResult } from '@/generated/types';
import { HappLinkResultSchema } from '@/generated/zod';
// LUCX-HOOK: AWG export version select
import {
  awgVersionAtLeast,
  awgVersionCeiling,
  isPostQuantumLink,
  preferPublicHost,
  resolveShareHost,
} from '@/lib/xray/inbound-link';
import type { AwgVersion } from '@/lib/xray/inbound-link';
import { LinkTags, linkMetaText, displaySubLinks } from '@/lib/xray/link-label';
import { QrPanel } from '@/pages/inbounds/qr';
import { fitsInQrCode } from '@/pages/inbounds/qr/capacity';
import {
  buildObfuscatedWireguardConfig,
  buildWgosocksClientLink,
  wireguardObfuscation,
} from '@/pages/clients/wireguardConfig'; // LUCX-HOOK: wgobfs
import { clustermIni, phobosLink } from '@/lib/wgo/link'; // LUCX-HOOK: wgobfs
import type { ClientRecord, InboundOption } from '@/hooks/useClients';
import { formatInboundLabel, formatTunnelConfigMeta } from '@/lib/inbounds/label';
import {
  buildWireguardDeviceConfigs,
  // LUCX-HOOK: AWG .conf helpers
  buildAwgClientConfig,
  findAwgInbounds,
  // END LUCX-HOOK
  findWireguardInbounds,
  isAwgClient,
  isWireguardClient,
} from './wireguardConfig';
import {
  buildAmneziaWGClientConfig,
  findAmneziaWGInbounds,
  isAmneziaWGClient,
} from './amneziawgConfig';
import { buildTuicClientConfig, findTuicInbound, isTuicClient } from './tuicConfig';
import { tunnelConfigEndpoints, tunnelEndpointLabel } from './tunnelEndpoints';
import type { HostRecord } from '@/schemas/api/host';

interface SubSettings {
  enable: boolean;
  happLinkEnable?: boolean;
  subURI: string;
  subJsonURI: string;
  subJsonEnable: boolean;
  publicHost?: string;
}

interface ClientQrModalProps {
  open: boolean;
  client: ClientRecord | null;
  inboundsById: Record<number, InboundOption>;
  tunnelAllowedIPs?: Record<number, string>;
  subSettings?: SubSettings;
  hosts?: HostRecord[];
  onOpenChange: (open: boolean) => void;
}

const NO_HOSTS: HostRecord[] = [];

interface ApiMsg<T = unknown> {
  success?: boolean;
  obj?: T;
}

type QrVariant = 'standard' | 'happ';
type HappError = 'too_long' | 'unavailable' | null;

const HAPP_CRYPT5_PREFIX = 'happ://crypt5/';
const HAPP_SETTINGS_PATH = '/settings?subscriptionTab=happ#subscription';

function hasHappForbiddenCharacter(link: string) {
  return Array.from(link).some((character) => {
    const codePoint = character.codePointAt(0) ?? 0;
    return /\s/u.test(character) || codePoint <= 0x1f || (codePoint >= 0x7f && codePoint <= 0x9f);
  });
}

function isValidHappCrypt5Link(link: string) {
  return (
    link.startsWith(HAPP_CRYPT5_PREFIX) &&
    link.length > HAPP_CRYPT5_PREFIX.length &&
    !hasHappForbiddenCharacter(link)
  );
}

interface SubscriptionQrPresentationProps {
  variant: QrVariant;
  standardLink: string;
  remark: string;
  happLink: string;
  happLoading: boolean;
  happError: HappError;
  happLinkEnabled: boolean;
  onVariantChange: (variant: QrVariant) => void;
  onRegenerate: () => void;
  onOpenHappSettings: () => void;
}

function SubscriptionQrPresentation({
  variant,
  standardLink,
  remark,
  happLink,
  happLoading,
  happError,
  happLinkEnabled,
  onVariantChange,
  onRegenerate,
  onOpenHappSettings,
}: SubscriptionQrPresentationProps) {
  const { t } = useTranslation();
  const showHappQr = fitsInQrCode(happLink);

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <Segmented<QrVariant>
        block
        value={variant}
        options={[
          { label: t('pages.clients.qrStandard'), value: 'standard' },
          {
            label: (
              <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                {!happLinkEnabled ? (
                  <LockOutlined aria-label={t('pages.clients.happLinkDisabledHint')} />
                ) : null}
                <bdi>{t('pages.clients.happLinkOptionLabel')}</bdi>
              </span>
            ),
            value: 'happ',
          },
        ]}
        onChange={onVariantChange}
      />
      {variant === 'standard' ? (
        <QrPanel value={standardLink} remark={remark} />
      ) : !happLinkEnabled ? (
        <Empty
          image={<LockOutlined aria-hidden style={{ fontSize: 40, opacity: 0.45 }} />}
          styles={{ image: { height: 44, marginBottom: 12 } }}
          style={{
            minHeight: 190,
            margin: 0,
            padding: '20px 12px',
            display: 'flex',
            flexDirection: 'column',
            justifyContent: 'center',
          }}
          description={
            <div style={{ maxWidth: 400, margin: '0 auto' }}>
              <Typography.Text strong>{t('pages.clients.happLinkDisabledTitle')}</Typography.Text>
              <Typography.Paragraph type="secondary" style={{ margin: '6px 0 0' }}>
                {t('pages.clients.happLinkDisabledDescription')}
              </Typography.Paragraph>
            </div>
          }
        >
          <Button type="primary" onClick={onOpenHappSettings}>
            {t('pages.clients.happLinkSettingsAction')}
          </Button>
        </Empty>
      ) : (
        <div>
          <Alert
            style={{ marginBottom: 16 }}
            type="warning"
            showIcon
            title={t('pages.clients.happLinkDisclosure')}
          />
          <Spin aria-live="off" spinning={happLoading}>
            <div style={{ minHeight: happLoading ? 48 : undefined }}>
              {happLink ? (
                <>
                  {!showHappQr ? (
                    <Alert
                      style={{ marginBottom: 12 }}
                      type="info"
                      showIcon
                      title={t('pages.clients.happLinkQrTooLong')}
                    />
                  ) : null}
                  <QrPanel value={happLink} remark={remark} showQr={showHappQr} />
                </>
              ) : null}
              {happError ? (
                <Alert
                  type="error"
                  showIcon
                  title={
                    happError === 'too_long'
                      ? t('pages.clients.happLinkSourceTooLong')
                      : t('pages.clients.happLinkErrorHint', {
                          dashboard: t('menu.dashboard'),
                          logs: t('pages.index.logs'),
                        })
                  }
                />
              ) : null}
            </div>
          </Spin>
          {happLink || happError === 'unavailable' ? (
            <Button style={{ marginTop: 12 }} onClick={onRegenerate}>
              {happError ? t('pages.clients.happLinkRetry') : t('regenerate')}
            </Button>
          ) : null}
        </div>
      )}
    </div>
  );
}

const DEFAULT_SUB: SubSettings = {
  enable: false,
  happLinkEnable: false,
  subURI: '',
  subJsonURI: '',
  subJsonEnable: false,
  publicHost: '',
};

export default function ClientQrModal(props: ClientQrModalProps) {
  const subSettings = props.subSettings ?? DEFAULT_SUB;
  const subId = props.client?.subId ?? '';
  const subLink =
    subId && subSettings.enable && subSettings.subURI ? subSettings.subURI + subId : '';
  const happLinkEnabled = subSettings.happLinkEnable === true;
  // A gate or source change remounts this scope to clear Happ state and retire any in-flight response.
  const scopeKey = `${props.client?.id ?? ''}\0${subId}\0${subLink}\0${happLinkEnabled ? 1 : 0}`;

  return <ClientQrModalContent key={scopeKey} {...props} />;
}

function ClientQrModalContent({
  open,
  client,
  inboundsById,
  tunnelAllowedIPs,
  subSettings = DEFAULT_SUB,
  hosts = NO_HOSTS,
  onOpenChange,
}: ClientQrModalProps) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [links, setLinks] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);

  const subId = client?.subId;
  const subEnabled = !!subSettings?.enable;
  const subLink = subId && subEnabled && subSettings?.subURI ? subSettings.subURI + subId : '';
  const subJsonLink =
    subId && subEnabled && subSettings?.subJsonEnable && subSettings?.subJsonURI
      ? subSettings.subJsonURI + subId
      : '';
  const clientId = client?.id;
  const clientSubId = subId ?? '';
  const happLinkEnabled = subSettings.happLinkEnable === true;
  const [variant, setVariant] = useState<QrVariant>('standard');
  const [happAttempt, setHappAttempt] = useState(0);
  const [happLink, setHappLink] = useState('');
  const [happLoading, setHappLoading] = useState(false);
  const [happError, setHappError] = useState<HappError>(null);
  const canGenerateHapp =
    happLinkEnabled &&
    typeof clientId === 'number' &&
    Number.isSafeInteger(clientId) &&
    clientId > 0 &&
    !!clientSubId &&
    !!subLink;

  useEffect(() => {
    if (!open || variant !== 'happ' || !canGenerateHapp) return;

    let cancelled = false;

    (async () => {
      try {
        const msg = await HttpUtil.post<HappLinkResult>(
          `/panel/api/clients/happLink/${clientId}`,
          undefined,
          { silent: true },
        );
        if (cancelled) return;

        const result = HappLinkResultSchema.safeParse(msg?.obj);
        if (msg?.success && result.success && isValidHappCrypt5Link(result.data.encryptedLink)) {
          setHappLink(result.data.encryptedLink);
        } else {
          // Only this fixed API code is safe to localize; arbitrary error messages stay hidden.
          setHappError(
            msg?.success === false && msg.msg === 'happ_source_too_long'
              ? 'too_long'
              : 'unavailable',
          );
        }
      } catch {
        if (!cancelled) setHappError('unavailable');
      } finally {
        if (!cancelled) setHappLoading(false);
      }
    })();

    return () => {
      // A retired generation must never replace the QR for a newer modal scope.
      cancelled = true;
    };
  }, [open, variant, clientId, clientSubId, subLink, happAttempt, canGenerateHapp]);

  const selectVariant = useCallback(
    (nextVariant: QrVariant) => {
      const generateHapp = nextVariant === 'happ' && happLinkEnabled;
      setVariant(nextVariant);
      setHappLink('');
      setHappLoading(generateHapp && canGenerateHapp);
      setHappError(generateHapp && !canGenerateHapp ? 'unavailable' : null);
    },
    [canGenerateHapp, happLinkEnabled],
  );

  const regenerateHappLink = useCallback(() => {
    setHappLink('');
    setHappLoading(canGenerateHapp);
    setHappError(canGenerateHapp ? null : 'unavailable');
    if (!canGenerateHapp) return;
    setHappAttempt((attempt) => attempt + 1);
  }, [canGenerateHapp]);

  const openHappSettings = useCallback(() => {
    // This path only exposes the operator gate; authorization and saving remain explicit in Settings.
    onOpenChange(false);
    navigate(HAPP_SETTINGS_PATH);
  }, [navigate, onOpenChange]);

  const wgInbounds = useMemo(
    () => findWireguardInbounds(client, inboundsById),
    [client, inboundsById],
  );
  // LUCX-HOOK: wgobfs — obfuscated inbounds render phobos:// panels instead
  // of plain endpoint .conf panels (the plain conf cannot connect without the
  // local obfuscator helper).
  const plainWgInbounds = useMemo(
    () => wgInbounds.filter((ib) => !wireguardObfuscation(ib)),
    [wgInbounds],
  );
  const wgoObfsConfigs = useMemo(() => {
    if (!client || !isWireguardClient(client)) return [];
    const host = window.location.hostname;
    const publicHost = subSettings.publicHost ?? '';
    return wgInbounds
      .filter((ib) => wireguardObfuscation(ib))
      .flatMap((ib) =>
        (wireguardObfuscation(ib)?.presets || []).map((preset) => {
          const conf = buildObfuscatedWireguardConfig(
            client,
            ib,
            preset,
            host,
            publicHost,
            tunnelAllowedIPs?.[ib.id] ?? '',
          );
          return {
            inbound: ib,
            preset,
            conf,
            link: conf ? phobosLink(conf, client.email) : '',
            ini: conf
              ? clustermIni(
                  preset,
                  resolveShareHost(ib, ib.nodeAddress ?? '', preferPublicHost(host, publicHost)),
                )
              : '',
          };
        }),
      )
      .filter((c) => !!c.conf);
  }, [client, wgInbounds, tunnelAllowedIPs, subSettings.publicHost]);

  const wgosocksLinks = useMemo(() => {
    if (!client) return [];
    const host = window.location.hostname;
    const publicHost = subSettings.publicHost ?? '';
    return (client.inboundIds || [])
      .map((id) => inboundsById?.[id])
      .filter((ib): ib is NonNullable<typeof ib> => ib?.protocol === 'wgosocks')
      .map((ib) => ({
        inbound: ib,
        link: buildWgosocksClientLink(client.email, ib, host, publicHost),
      }))
      .filter((r) => !!r.link);
  }, [client, inboundsById, subSettings.publicHost]);

  const wireguardDevices = useClientWireguardDevices(
    client?.email,
    open && plainWgInbounds.length > 0,
  );
  const wgConfigs = useMemo(() => {
    if (!client || !isWireguardClient(client)) return [];
    // LUCX-HOOK: plain kernel-WG inbounds only — obscured ones render phobos panels.
    return buildWireguardDeviceConfigs(
      client,
      plainWgInbounds,
      wireguardDevices.data,
      tunnelAllowedIPs,
      hosts,
      window.location.hostname,
      subSettings.publicHost ?? '',
      true,
    );
  }, [
    client,
    plainWgInbounds,
    wireguardDevices.data,
    tunnelAllowedIPs,
    subSettings.publicHost,
    hosts,
  ]);

  const awgInbounds = useMemo(
    () => findAmneziaWGInbounds(client, inboundsById),
    [client, inboundsById],
  );
  const awgConfigs = useMemo(() => {
    if (!client || !isAmneziaWGClient(client)) return [];
    const host = window.location.hostname;
    const publicHost = subSettings.publicHost ?? '';
    return awgInbounds
      .flatMap((ib) => {
        const address = tunnelAllowedIPs?.[ib.id] ?? '';
        return tunnelConfigEndpoints(ib, hosts, host, publicHost).map((ep) => ({
          inbound: ib,
          endpoint: tunnelEndpointLabel(ep),
          text: buildAmneziaWGClientConfig(client, ib, host, publicHost, address, ep),
        }));
      })
      .filter((c) => !!c.text);
  }, [client, awgInbounds, tunnelAllowedIPs, subSettings.publicHost, hosts]);

  // LUCX-HOOK: AWG — one .conf panel per attached AWG inbound.
  const kernelAwgInbounds = useMemo(
    () => findAwgInbounds(client, inboundsById),
    [client, inboundsById],
  );
  const [awgExportById, setAwgExportById] = useState<Record<number, AwgVersion>>({});
  useEffect(() => {
    setAwgExportById((prev) => {
      const next: Record<number, AwgVersion> = {};
      for (const ib of kernelAwgInbounds) {
        const ceiling = awgVersionCeiling(String(ib.awgVersion ?? ''));
        next[ib.id] =
          prev[ib.id] && awgVersionAtLeast(ceiling, prev[ib.id]) ? prev[ib.id] : ceiling;
      }
      return next;
    });
  }, [kernelAwgInbounds]);
  const kernelAwgConfigs = useMemo(() => {
    if (!client || !isAwgClient(client)) return [];
    const host = window.location.hostname;
    const pub = subSettings.publicHost ?? '';
    return kernelAwgInbounds.flatMap((ib) => {
      const ceiling = awgVersionCeiling(String(ib.awgVersion ?? ''));
      const version = awgExportById[ib.id] ?? ceiling;
      return tunnelConfigEndpoints(ib, hosts, host, pub).map((ep) => ({
        ib,
        ceiling,
        version,
        endpoint: tunnelEndpointLabel(ep),
        text: buildAwgClientConfig(client, ib, host, pub, version, ep),
      }));
    });
  }, [client, kernelAwgInbounds, subSettings.publicHost, awgExportById, hosts]);
  // END LUCX-HOOK

  const tuicInbound = useMemo(() => findTuicInbound(client, inboundsById), [client, inboundsById]);
  const tuicConfigs = useMemo(() => {
    if (!client || !tuicInbound || !isTuicClient(client)) return [];
    const host = window.location.hostname;
    const publicHost = subSettings.publicHost ?? '';
    return tunnelConfigEndpoints(tuicInbound, hosts, host, publicHost, 'clash').map((ep) => ({
      endpoint: tunnelEndpointLabel(ep),
      text: buildTuicClientConfig(client, tuicInbound, host, publicHost, ep),
    }));
  }, [client, tuicInbound, subSettings.publicHost, hosts]);

  const hasAnything =
    !!subLink ||
    !!subJsonLink ||
    wgConfigs.length > 0 ||
    awgConfigs.length > 0 ||
    kernelAwgConfigs.length > 0 ||
    wgoObfsConfigs.length > 0 ||
    wgosocksLinks.length > 0 ||
    tuicConfigs.length > 0 ||
    links.length > 0;

  // The reset runs during render so the effect only carries the request.
  const openSubId = open ? (client?.subId ?? '') : '';
  const [syncedSubId, setSyncedSubId] = useState(openSubId);
  if (openSubId !== syncedSubId) {
    setSyncedSubId(openSubId);
    setLinks([]);
    setLoading(!!openSubId);
    setVariant('standard');
    setHappLink('');
    setHappLoading(false);
    setHappError(null);
  }

  useEffect(() => {
    if (!open || !client?.subId) return;
    let cancelled = false;
    (async () => {
      try {
        const msg = (await HttpUtil.get(
          `/panel/api/clients/subLinks/${encodeURIComponent(client.subId!)}`,
        )) as ApiMsg<string[]>;
        if (!cancelled) {
          setLinks(msg?.success && Array.isArray(msg.obj) ? msg.obj : []);
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [open, client?.subId]);

  const [activeKey, setActiveKey] = useState<string[]>([]);

  const items = useMemo(() => {
    const out: { key: string; label: React.ReactNode; children: React.ReactNode }[] = [];
    if (subLink) {
      out.push({
        key: 'sub',
        label: t('subscription.title'),
        children: (
          <SubscriptionQrPresentation
            variant={variant}
            standardLink={subLink}
            remark={`${client?.email || ''} — ${t('subscription.title')}`}
            happLink={happLink}
            happLoading={happLoading}
            happError={happError}
            happLinkEnabled={happLinkEnabled}
            onVariantChange={selectVariant}
            onRegenerate={regenerateHappLink}
            onOpenHappSettings={openHappSettings}
          />
        ),
      });
    }
    if (subJsonLink) {
      out.push({
        key: 'subJson',
        label: `${t('subscription.title')} (JSON)`,
        children: <QrPanel value={subJsonLink} remark={`${client?.email || ''} — JSON`} />,
      });
    }
    displaySubLinks(links).forEach(({ link, parts }, idx) => {
      const meta = parts ? linkMetaText(parts) : '';
      const label: React.ReactNode = parts ? (
        <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
          <LinkTags parts={parts} />
          {meta && <span style={{ opacity: 0.6, fontSize: 12 }}>({meta})</span>}
        </span>
      ) : (
        `${t('pages.clients.link')} ${idx + 1}`
      );
      out.push({
        key: `l${idx}`,
        label,
        children: (
          <QrPanel
            value={link}
            remark={parts?.remark || `${client?.email || ''} #${idx + 1}`}
            showQr={!isPostQuantumLink(link)}
          />
        ),
      });
    });
    // LUCX-HOOK: wgobfs + wgosocks panels come before the plain .conf panels.
    wgoObfsConfigs.forEach(({ inbound, preset, conf, link, ini }) => {
      const label = (
        <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
          <Tag color="geekblue" style={{ margin: 0 }}>
            wgobfs · {preset.masking}
          </Tag>
          <span style={{ opacity: 0.85, fontSize: 12 }}>
            {formatInboundLabel(inbound.tag, inbound.remark)} — {preset.name || preset.id}
          </span>
        </span>
      );
      out.push({
        key: `wgo-${inbound.id}-${preset.id}`,
        label,
        children: (
          <>
            <Alert
              type="warning"
              showIcon
              style={{ marginBottom: 12 }}
              message={t('pages.clients.wgoHelperWarning')}
            />
            <QrPanel
              value={link}
              remark={`${client?.email || ''} — phobos ${preset.name || preset.id}`}
            />
            <QrPanel
              value={conf}
              showQr={false}
              remark={`${client?.email || ''} — ${preset.name || preset.id}.conf`}
              downloadName={`${client?.email || 'client'}-${preset.name || preset.id}.conf`}
            />
            {(preset.masking === 'NONE' || preset.masking === 'STUN') && (
              <QrPanel
                value={ini}
                showQr={false}
                remark={`${client?.email || ''} — ${preset.name || preset.id} (ClusterM INI)`}
                downloadName={`${client?.email || 'client'}-${preset.name || preset.id}.ini`}
              />
            )}
          </>
        ),
      });
    });
    // LUCX-HOOK: wgosocks — one phobos:// panel per attached SOCKS5-exit inbound.
    wgosocksLinks.forEach(({ inbound, link }) => {
      out.push({
        key: `wgosocks-${inbound.id}`,
        label: (
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
            <Tag color="volcano" style={{ margin: 0 }}>
              wgobfs SOCKS5
            </Tag>
            <span style={{ opacity: 0.85, fontSize: 12 }}>
              {formatInboundLabel(inbound.tag, inbound.remark)}
            </span>
          </span>
        ),
        children: <QrPanel value={link} remark={`${client?.email || ''} — phobos socks5`} />,
      });
    });
    wgConfigs.forEach(({ inbound, deviceId, endpoint, text }) => {
      const meta = formatTunnelConfigMeta(inbound, client?.email, wgConfigs.length, endpoint);
      const label = (
        <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
          <Tag color="cyan" style={{ margin: 0 }}>
            {t('pages.clients.wireguardConfig')}
          </Tag>
          {meta.label && <span style={{ opacity: 0.85, fontSize: 12 }}>{meta.label}</span>}
        </span>
      );
      out.push({
        key: `wg-config-${inbound.id}-${deviceId}-${endpoint}`,
        label,
        children: (
          <QrPanel
            value={text}
            remark={meta.qrRemark}
            downloadName={
              deviceId === 'primary'
                ? meta.fileName
                : meta.fileName.replace(/\.conf$/, `-${deviceId}.conf`)
            }
          />
        ),
      });
    });
    // LUCX-HOOK: AWG — one .conf panel per inbound endpoint (own ceiling + version selector).
    for (const cfg of kernelAwgConfigs) {
      const labelName = formatInboundLabel(cfg.ib.tag, cfg.ib.remark);
      const multi = kernelAwgConfigs.length > 1 ? cfg.endpoint || 'default' : '';
      out.push({
        key: `kernel-awg-config-${cfg.ib.id}-${cfg.endpoint || 'default'}`,
        label: (
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
            <Tag color="purple" style={{ margin: 0 }}>
              {t('pages.clients.awgConfig')}
            </Tag>
            {labelName && <span style={{ opacity: 0.6, fontSize: 12 }}>({labelName})</span>}
            {multi && <span style={{ opacity: 0.85, fontSize: 12 }}>{multi}</span>}
          </span>
        ),
        children: (
          <Space orientation="vertical" style={{ width: '100%' }} size="middle">
            <Space style={{ width: '100%', justifyContent: 'space-between' }} align="center">
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                {t('pages.clients.awgExportVersion')}
              </Typography.Text>
              <Select<AwgVersion>
                size="small"
                style={{ width: 180 }}
                value={cfg.version}
                onChange={(v) => setAwgExportById((prev) => ({ ...prev, [cfg.ib.id]: v }))}
                options={[
                  {
                    value: '1.5',
                    label: t('pages.inbounds.form.awgVersion15'),
                    disabled: !awgVersionAtLeast(cfg.ceiling, '1.5'),
                  },
                  {
                    value: '2',
                    label: t('pages.inbounds.form.awgVersion2'),
                    disabled: !awgVersionAtLeast(cfg.ceiling, '2'),
                  },
                  {
                    value: '3',
                    label: t('pages.inbounds.form.awgVersion3'),
                    disabled: !awgVersionAtLeast(cfg.ceiling, '3'),
                  },
                  {
                    value: '3.1',
                    label: t('pages.inbounds.form.awgVersion31'),
                    disabled: !awgVersionAtLeast(cfg.ceiling, '3.1'),
                  },
                ]}
              />
            </Space>
            <QrPanel
              value={cfg.text}
              remark={[client?.email || 'peer', multi].filter(Boolean).join(' - ')}
              downloadName={`${[client?.email || 'peer', `awg${cfg.ib.id}`, multi.replace(/[^\w.-]+/g, '_')].filter(Boolean).join('-')}.conf`}
            />
          </Space>
        ),
      });
    }
    // END LUCX-HOOK
    awgConfigs.forEach(({ inbound, endpoint, text }) => {
      const meta = formatTunnelConfigMeta(inbound, client?.email, awgConfigs.length, endpoint);
      const label = (
        <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
          <Tag color="purple" style={{ margin: 0 }}>
            {t('pages.clients.amneziaWgConfig')}
          </Tag>
          {meta.label && <span style={{ opacity: 0.85, fontSize: 12 }}>{meta.label}</span>}
        </span>
      );
      out.push({
        key: `awg-config-${inbound.id}-${endpoint}`,
        label,
        children: <QrPanel value={text} remark={meta.qrRemark} downloadName={meta.fileName} />,
      });
    });
    tuicConfigs.forEach(({ endpoint, text }) => {
      const name = client?.email || 'tuic';
      const multi = tuicConfigs.length > 1 ? endpoint : '';
      out.push({
        key: `tuic-config-${endpoint}`,
        label: (
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
            <Tag color="orange" style={{ margin: 0 }}>
              {t('pages.clients.tuicConfig')}
            </Tag>
            {multi && <span style={{ opacity: 0.85, fontSize: 12 }}>{multi}</span>}
          </span>
        ),
        children: (
          <QrPanel
            value={text}
            remark={[name, multi].filter(Boolean).join(' - ')}
            downloadName={`${[name, multi.replace(/[^\w.-]+/g, '_')].filter(Boolean).join('-')}.yaml`}
          />
        ),
      });
    });
    return out;
  }, [
    subLink,
    subJsonLink,
    variant,
    happLink,
    happLoading,
    happError,
    happLinkEnabled,
    wgConfigs,
    awgConfigs,
    kernelAwgConfigs,
    wgoObfsConfigs,
    wgosocksLinks,
    links,
    client?.email,
    selectVariant,
    regenerateHappLink,
    openHappSettings,
    tuicConfigs,
    t,
  ]);

  // Expanding the first panel is a render-time adjustment, not a side effect.
  const firstKey = open && items.length > 0 ? items[0].key : null;
  const [syncedFirstKey, setSyncedFirstKey] = useState<string | null>(null);
  if (firstKey !== syncedFirstKey) {
    setSyncedFirstKey(firstKey);
    setActiveKey(firstKey ? [firstKey] : []);
  }

  return (
    <Modal
      open={open}
      title={client ? `${t('qrCode')} — ${client.email}` : t('qrCode')}
      footer={null}
      width={520}
      centered
      onCancel={() => onOpenChange(false)}
    >
      <Spin aria-live="off" spinning={loading}>
        {/* LUCX-HOOK: kernel WG hint - only when no device keys exist either. */}
        {client &&
          plainWgInbounds.length > 0 &&
          !client.privateKey &&
          !wireguardDevices.data &&
          !/^[A-Za-z0-9+/]{43}=$/.test(client.password || '') && (
            <Alert
              type="info"
              showIcon
              style={{ marginBottom: 12 }}
              title={t('pages.xray.wireguard.kernelPrivateKeyMissing')}
            />
          )}
        {!client?.subId && !loading && (
          <div style={{ padding: 24, textAlign: 'center', opacity: 0.6 }}>
            {t('pages.clients.noSubId')}
          </div>
        )}
        {client?.subId && !hasAnything && !loading && (
          <div style={{ padding: 24, textAlign: 'center', opacity: 0.6 }}>
            {t('pages.clients.noLinks')}
          </div>
        )}
        {hasAnything && (
          <Collapse
            activeKey={activeKey}
            onChange={(keys) =>
              setActiveKey(typeof keys === 'string' ? [keys] : (keys as string[]))
            }
            items={items}
          />
        )}
      </Spin>
    </Modal>
  );
}

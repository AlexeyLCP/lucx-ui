// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Alert,
  Badge,
  Button,
  Card,
  Checkbox,
  Col,
  ConfigProvider,
  Input,
  Layout,
  Popconfirm,
  Row,
  Select,
  Space,
  Spin,
  Table,
  Tag,
  Typography,
  message,
} from 'antd';
import { useQuery, useQueryClient } from '@tanstack/react-query';

import { HttpUtil, PromiseUtil } from '@/utils';
import { keys } from '@/api/queryKeys';
import { maskingPanelURL } from '@/pages/masking/maskingUrl';
import { useTheme } from '@/hooks/useTheme';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import AppSidebar from '@/layouts/AppSidebar';

const JSON_HEADERS = {
  headers: { 'Content-Type': 'application/json' },
} as const;

type PreviewRow = {
  inboundId: number;
  remark: string;
  protocol: string;
  class: string;
  sni: string;
  oldListen: string;
  newListen: string;
  oldPort: number;
  newPort: number;
  stealDest?: string;
  noProxy?: boolean;
  note?: string;
  hostPort?: number;
  canInside?: boolean;
  path?: string;
  sniLocked?: boolean;
};

type PreviewResult = {
  applied: boolean;
  publicHost: string;
  bindIP?: string;
  logLevel?: string;
  rows: PreviewRow[];
  ufw?: boolean;
  ufwAllow?: string[];
  hidePanel?: boolean;
  maskedIds?: number[];
  webPort?: number;
  webTLS?: boolean;
};

function classKey(cls: string): string {
  if (cls === 'passthrough') return 'pages.masking.classPassthrough';
  if (cls === 'caddy') return 'pages.masking.classCaddy';
  if (cls === 'skip') return 'pages.masking.classSkip';
  return '';
}

function sniClash(rows: PreviewRow[], chosen: number[], steal: number[], coverOn: boolean): string {
  const bySni = new Map<string, PreviewRow[]>();
  for (const r of rows) {
    if (!chosen.includes(r.inboundId) || r.class === 'skip') continue;
    const sni = r.sni.trim().toLowerCase();
    if (!sni) continue;
    const held = bySni.get(sni) ?? [];
    held.push(r);
    bySni.set(sni, held);
  }
  for (const [sni, held] of bySni) {
    if (held.length < 2) continue;
    // Issue #171: one REALITY row + one site-front row sharing the node's own
    // name is a legal layout when the REALITY row steals from the site — the
    // mux routes the name to Xray and failed handshakes fall back to the site.
    const selfSni =
      held.length === 2 &&
      held.some((r) => r.sniLocked && (steal.includes(r.inboundId) || (r.stealDest && coverOn))) &&
      held.some((r) => r.class === 'caddy');
    if (!selfSni) return sni;
  }
  return '';
}

export default function MaskingPage() {
  const { t } = useTranslation();
  const [messageApi, messageContextHolder] = message.useMessage();
  const { isDark, isUltra, antdThemeConfig } = useTheme();
  const { isMobile } = useMediaQuery();
  const queryClient = useQueryClient();
  const [publicHost, setPublicHost] = useState<string | null>(null);
  const [logLevel, setLogLevel] = useState<string | null>(null);
  const [selected, setSelected] = useState<number[]>([]);
  const [steal, setSteal] = useState<number[]>([]);
  const [picked, setPicked] = useState(false);
  const [ufw, setUfw] = useState(false);
  const [hidePanel, setHidePanel] = useState(false);
  const [hideNaive, setHideNaive] = useState<number[]>([]);
  const [naiveCoverId, setNaiveCoverId] = useState<number | null>(null);
  const [inside, setInside] = useState<number[]>([]);
  const [paths, setPaths] = useState<Record<number, string>>({});
  const [sniEdits, setSniEdits] = useState<Record<number, string>>({});
  const [busy, setBusy] = useState(false);

  const pageClass = useMemo(() => {
    const classes = ['masking-page'];
    if (isDark) classes.push('is-dark');
    if (isUltra) classes.push('is-ultra');
    return classes.join(' ');
  }, [isDark, isUltra]);

  const slimQuery = useQuery({
    queryKey: keys.inbounds.slim(),
    queryFn: async () => {
      const msg = await HttpUtil.get('/panel/api/inbounds/list/slim', undefined, { silent: true });
      if (!msg?.success) throw new Error(msg?.msg || 'list failed');
      return (msg.obj ?? []) as { id: number; protocol: string; nodeId?: number | null }[];
    },
  });
  const gateway = (slimQuery.data ?? []).find(
    (ib) => ib.protocol === 'gateway' && ib.nodeId == null,
  );

  const defaultsQuery = useQuery({
    queryKey: keys.settings.defaults(),
    queryFn: async () => {
      const msg = await HttpUtil.post('/panel/api/setting/defaultSettings', undefined, {
        silent: true,
      });
      if (!msg?.success) throw new Error(msg?.msg || 'defaults failed');
      return (msg.obj ?? {}) as { subDomain?: string; webDomain?: string };
    },
    staleTime: Infinity,
  });
  const settingHost = defaultsQuery.data?.subDomain || defaultsQuery.data?.webDomain || '';

  const previewQuery = useQuery({
    queryKey: ['gatewayPreview', gateway?.id],
    queryFn: async () => {
      const msg = await HttpUtil.get(
        `/panel/api/inbounds/${gateway!.id}/gatewayPreview`,
        undefined,
        { silent: true },
      );
      if (!msg?.success) throw new Error(msg?.msg || 'preview failed');
      return msg.obj as PreviewResult;
    },
    enabled: Boolean(gateway?.id),
  });
  const preview = previewQuery.data;
  const rows = preview?.rows ?? [];
  const applied = preview?.applied ?? false;
  const bindIP = preview?.bindIP || '';
  const coverHost =
    rows.find((r) => r.protocol === 'cover' && r.sni)?.sni ||
    rows.find((r) => r.class === 'caddy' && r.sni)?.sni ||
    '';
  const host = publicHost ?? (preview?.publicHost || settingHost || coverHost || '');
  const caddyLogLevel = logLevel ?? preview?.logLevel ?? 'ERROR';

  const behind = rows.filter((r) => r.class !== 'skip');
  const outside = rows.filter((r) => r.class === 'skip');
  const masked = new Set(preview?.maskedIds ?? []);
  const chosen = picked
    ? selected
    : applied
      ? behind.filter((r) => masked.has(r.inboundId)).map((r) => r.inboundId)
      : behind.filter((r) => r.protocol !== 'naive').map((r) => r.inboundId);
  const naivePublic = outside.some((r) => r.protocol === 'naive');
  const shown = behind.map((r) => ({
    ...r,
    sni: sniEdits[r.inboundId] ?? r.sni,
  }));
  const coverOn = behind.some(
    (r) => (r.protocol === 'cover' || r.protocol === 'tproxy') && chosen.includes(r.inboundId),
  );
  const clash = sniClash(shown, chosen, steal, coverOn);
  const httpFront = behind.some(
    (r) => (r.protocol === 'cover' || r.protocol === 'tproxy') && chosen.includes(r.inboundId),
  );
  const naiveSites = shown.filter(
    (s) =>
      chosen.includes(s.inboundId) && (s.protocol === 'cover' || s.protocol === 'tproxy') && s.sni,
  );
  const activeNaiveSite = naiveSites.find((s) => s.inboundId === naiveCoverId) ?? naiveSites[0];
  const ready = slimQuery.isFetched && (!gateway || previewQuery.isFetched);

  const apply = async () => {
    if (!gateway) return;
    setBusy(true);
    try {
      const msg = await HttpUtil.post(
        `/panel/api/inbounds/${gateway.id}/gatewayApply`,
        {
          selected: chosen,
          steal,
          hideNaive,
          naiveCoverId: activeNaiveSite?.inboundId ?? 0,
          inside,
          paths: Object.fromEntries(inside.map((id) => [id, paths[id] || ''])),
          publicHost: host,
          logLevel: caddyLogLevel,
          ufw,
          hidePanel,
          sni: Object.fromEntries(
            shown.filter((r) => chosen.includes(r.inboundId)).map((r) => [r.inboundId, r.sni]),
          ),
        },
        JSON_HEADERS,
      );
      if (!msg?.success) throw new Error(msg?.msg);
      void messageApi.success(t('pages.masking.applied'));
      if (hidePanel && host) {
        await PromiseUtil.sleep(1500);
        window.location.replace(maskingPanelURL(host, 443, true, window.X_UI_BASE_PATH || '/'));
        return;
      }
      await queryClient.invalidateQueries({ queryKey: keys.inbounds.root() });
      await previewQuery.refetch();
    } catch (e) {
      void messageApi.error(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  const revert = async () => {
    if (!gateway) return;
    const bounce = Boolean(preview?.hidePanel);
    const bounceHost = window.location.hostname;
    const bouncePort = preview?.webPort ?? 0;
    const bounceTLS = Boolean(preview?.webTLS);
    setBusy(true);
    try {
      const msg = await HttpUtil.post(
        `/panel/api/inbounds/${gateway.id}/gatewayRevert`,
        {},
        JSON_HEADERS,
      );
      if (!msg?.success) throw new Error(msg?.msg);
      void messageApi.success(t('pages.masking.reverted'));
      if (bounce && bouncePort > 0) {
        await PromiseUtil.sleep(1500);
        window.location.replace(
          maskingPanelURL(bounceHost, bouncePort, bounceTLS, window.X_UI_BASE_PATH || '/'),
        );
        return;
      }
      setSelected([]);
      setSteal([]);
      setPicked(false);
      setUfw(false);
      setHidePanel(false);
      setHideNaive([]);
      setNaiveCoverId(null);
      setInside([]);
      setPaths({});
      setSniEdits({});
      await queryClient.invalidateQueries({ queryKey: keys.inbounds.root() });
      await previewQuery.refetch();
    } catch (e) {
      void messageApi.error(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  const ensure = async () => {
    setBusy(true);
    try {
      const msg = await HttpUtil.post('/panel/api/inbounds/gatewayEnsure', {}, JSON_HEADERS);
      if (!msg?.success) throw new Error(msg?.msg);
      await queryClient.invalidateQueries({ queryKey: keys.inbounds.root() });
      await slimQuery.refetch();
    } catch (e) {
      void messageApi.error(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  const listenCol = {
    title: t('pages.masking.listen'),
    render: (_: unknown, r: PreviewRow) => {
      const bind = `${r.oldListen}:${r.oldPort} → ${r.newListen}:${r.newPort}`;
      if (r.hostPort && r.hostPort !== r.newPort) return `${bind} · :${r.hostPort}`;
      return bind;
    },
  };
  const remarkCol = {
    title: t('remark'),
    render: (_: unknown, r: PreviewRow) => r.remark || `${r.protocol} #${r.inboundId}`,
  };

  const noteCol = {
    title: '',
    render: (_: unknown, r: PreviewRow) =>
      r.note ? <Typography.Text type="warning">{r.note}</Typography.Text> : null,
  };
  const insideCol = {
    title: t('pages.masking.insideSite'),
    render: (_: unknown, r: PreviewRow) => {
      if (!r.canInside || r.protocol === 'naive') return null;
      const on = inside.includes(r.inboundId);
      return (
        <Space direction="vertical" size={4}>
          <Checkbox
            disabled={applied || !coverOn}
            checked={on}
            onChange={(e) => {
              setInside((cur) =>
                e.target.checked ? [...cur, r.inboundId] : cur.filter((id) => id !== r.inboundId),
              );
              if (e.target.checked) {
                const base = picked ? selected : chosen;
                setSelected(base.filter((id) => id !== r.inboundId));
                setPicked(true);
                setPaths((cur) => {
                  const existing = (cur[r.inboundId] ?? r.path ?? '').trim();
                  return existing && existing !== '/'
                    ? { ...cur, [r.inboundId]: existing }
                    : { ...cur, [r.inboundId]: `/${Math.random().toString(36).slice(2, 10)}` };
                });
              }
            }}
          >
            {t('pages.masking.insideSite')}
          </Checkbox>
          {on ? (
            <Input
              size="small"
              value={paths[r.inboundId] ?? r.path ?? ''}
              disabled={applied}
              onChange={(e) => setPaths((cur) => ({ ...cur, [r.inboundId]: e.target.value }))}
            />
          ) : null}
        </Space>
      );
    },
  };

  const body = !gateway ? (
    <Card hoverable title={t('pages.masking.title')}>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message={t('pages.masking.noGateway')}
        description={t('pages.masking.createFirst')}
      />
      <Button type="primary" loading={busy} onClick={() => void ensure()}>
        {t('pages.masking.enable')}
      </Button>
    </Card>
  ) : (
    <Row gutter={[isMobile ? 8 : 16, isMobile ? 8 : 12]}>
      <Col span={24}>
        <Card
          size="small"
          hoverable
          title={t('pages.masking.title')}
          extra={
            <Space wrap>
              <Badge
                status={applied ? 'success' : 'default'}
                text={
                  applied
                    ? t('pages.masking.statusOn', { ip: bindIP || '0.0.0.0', port: 443 })
                    : undefined
                }
              />
              {preview?.ufw ? <Tag>{t('pages.masking.ufwOn')}</Tag> : null}
              {preview?.hidePanel ? <Tag>{t('pages.masking.hidePanelOn')}</Tag> : null}
            </Space>
          }
        >
          {applied ? null : (
            <Alert
              type="info"
              showIcon
              style={{ marginBottom: 12 }}
              message={t('pages.masking.help')}
            />
          )}
          {!bindIP && !applied ? (
            <Alert
              type="warning"
              showIcon
              style={{ marginBottom: 12 }}
              message={t('pages.masking.noBindIP')}
            />
          ) : null}
          {clash ? (
            <Alert
              type="warning"
              showIcon
              style={{ marginBottom: 12 }}
              message={t('pages.masking.sniClash', { sni: clash })}
            />
          ) : null}
          <Typography.Paragraph type="secondary">
            {t('pages.masking.publicHost')}
          </Typography.Paragraph>
          <Input
            style={{ maxWidth: 360 }}
            placeholder={t('pages.masking.publicHost')}
            value={host}
            onChange={(e) => setPublicHost(e.target.value)}
          />
          <Typography.Paragraph type="secondary" style={{ marginTop: 12 }}>
            {t('pages.inbounds.form.naiveLogLevel')}
          </Typography.Paragraph>
          <Select
            style={{ width: 160 }}
            value={caddyLogLevel}
            disabled={applied}
            onChange={(v) => setLogLevel(v)}
            options={['ERROR', 'WARN', 'INFO', 'DEBUG'].map((v) => ({ value: v, label: v }))}
          />
        </Card>
      </Col>
      <Col span={24}>
        <Card size="small" hoverable title={t('pages.masking.behind443')}>
          {naivePublic ? (
            <Alert
              type="info"
              showIcon
              style={{ marginBottom: 12 }}
              message={t('pages.masking.naiveHint')}
            />
          ) : null}
          <Typography.Paragraph type="secondary">
            {t('pages.masking.insideHint')}
          </Typography.Paragraph>
          <Table
            rowKey="inboundId"
            size="small"
            dataSource={shown}
            pagination={false}
            rowSelection={{
              selectedRowKeys: chosen,
              onChange: (keys) => {
                setPicked(true);
                setSelected(keys.map(Number));
              },
              getCheckboxProps: () => ({ disabled: applied }),
            }}
            columns={[
              remarkCol,
              {
                title: t('pages.masking.class'),
                render: (_: unknown, r: PreviewRow) => t(classKey(r.class) || r.class),
              },
              {
                title: 'SNI',
                render: (_: unknown, r: PreviewRow) => (
                  <Input
                    size="small"
                    value={r.sni}
                    disabled={applied || r.sniLocked}
                    onChange={(e) =>
                      setSniEdits((cur) => ({ ...cur, [r.inboundId]: e.target.value }))
                    }
                  />
                ),
              },
              listenCol,
              noteCol,
              insideCol,
              {
                title: t('pages.masking.stealHint'),
                render: (_: unknown, r: PreviewRow) =>
                  r.stealDest && coverOn ? (
                    <Checkbox
                      disabled={applied || coverOn}
                      checked={coverOn || steal.includes(r.inboundId)}
                      onChange={(e) => {
                        setSteal((cur) =>
                          e.target.checked
                            ? [...cur, r.inboundId]
                            : cur.filter((id) => id !== r.inboundId),
                        );
                      }}
                    />
                  ) : null,
              },
            ]}
          />
          {outside.length > 0 ? (
            <>
              <Typography.Text strong style={{ display: 'block', margin: '16px 0 8px' }}>
                {t('pages.masking.staysPublic')}
              </Typography.Text>
              {naivePublic && !applied && naiveSites.length > 1 ? (
                <Space wrap align="center" style={{ marginBottom: 8 }}>
                  <Typography.Text>{t('pages.masking.naiveCoverTarget')}</Typography.Text>
                  <Select
                    size="small"
                    style={{ minWidth: 240 }}
                    value={activeNaiveSite?.inboundId}
                    onChange={(val) => setNaiveCoverId(val)}
                    options={naiveSites.map((s) => ({
                      value: s.inboundId,
                      label: s.remark ? `${s.remark} (${s.sni})` : s.sni,
                    }))}
                  />
                </Space>
              ) : null}
              <Table
                rowKey="inboundId"
                size="small"
                dataSource={outside}
                pagination={false}
                columns={[
                  remarkCol,
                  {
                    title: t('pages.masking.class'),
                    render: (_: unknown, r: PreviewRow) => t(classKey(r.class) || r.class),
                  },
                  listenCol,
                  insideCol,
                  {
                    title: '',
                    render: (_: unknown, r: PreviewRow) => {
                      if (r.protocol !== 'naive') return r.note || null;
                      const site = activeNaiveSite;
                      return (
                        <>
                          <div>{t('pages.masking.naiveOwnPort', { port: r.newPort })}</div>
                          {site && !applied ? (
                            <Checkbox
                              checked={hideNaive.includes(r.inboundId)}
                              onChange={(e) =>
                                setHideNaive((cur) =>
                                  e.target.checked
                                    ? [...cur, r.inboundId]
                                    : cur.filter((id) => id !== r.inboundId),
                                )
                              }
                            >
                              {t('pages.masking.hideNaive', { host: site.sni })}
                            </Checkbox>
                          ) : null}
                        </>
                      );
                    },
                  },
                ]}
              />
            </>
          ) : null}
        </Card>
      </Col>
      <Col span={24}>
        <Card size="small" hoverable>
          <Checkbox
            checked={applied ? Boolean(preview?.ufw) : ufw}
            disabled={applied}
            onChange={(e) => setUfw(e.target.checked)}
          >
            {t('pages.masking.ufw')}
          </Checkbox>
          <Typography.Paragraph type="secondary" style={{ margin: '4px 0 12px' }}>
            {t('pages.masking.ufwHint')}
            {preview?.ufwAllow?.length ? ` ${preview.ufwAllow.join(', ')}` : ''}
          </Typography.Paragraph>
          <Checkbox
            checked={applied ? Boolean(preview?.hidePanel) : hidePanel}
            disabled={applied || !httpFront}
            onChange={(e) => setHidePanel(e.target.checked)}
          >
            {t('pages.masking.hidePanel')}
          </Checkbox>
          <Typography.Paragraph type="secondary" style={{ margin: '4px 0 12px' }}>
            {t('pages.masking.hidePanelHint')}
          </Typography.Paragraph>
          <Space wrap>
            <Popconfirm
              title={t(
                hidePanel && ufw
                  ? 'pages.masking.confirmApplyBoth'
                  : hidePanel
                    ? 'pages.masking.confirmApplyHide'
                    : ufw
                      ? 'pages.masking.confirmApplyUfw'
                      : 'pages.masking.confirmApply',
                {
                  n: chosen.length + inside.length,
                  ip: bindIP || '0.0.0.0',
                },
              )}
              okText={t('pages.masking.confirmOk')}
              disabled={
                applied ||
                (chosen.length === 0 && inside.length === 0) ||
                (inside.length > 0 && !coverOn) ||
                Boolean(clash)
              }
              onConfirm={() => void apply()}
            >
              <Button
                type="primary"
                loading={busy}
                disabled={
                  applied ||
                  (chosen.length === 0 && inside.length === 0) ||
                  (inside.length > 0 && !coverOn) ||
                  Boolean(clash)
                }
              >
                {t('pages.masking.apply')}
              </Button>
            </Popconfirm>
            <Button danger loading={busy} disabled={!applied} onClick={() => void revert()}>
              {t('pages.masking.revert')}
            </Button>
          </Space>
        </Card>
      </Col>
    </Row>
  );

  return (
    <ConfigProvider theme={antdThemeConfig}>
      {messageContextHolder}
      <Layout className={pageClass}>
        <AppSidebar />
        <Layout className="content-shell">
          <Layout.Content id="content-layout" className="content-area">
            <Spin aria-live="off" spinning={!ready} delay={200} size="large">
              {ready ? body : <div className="loading-spacer" />}
            </Spin>
          </Layout.Content>
        </Layout>
      </Layout>
    </ConfigProvider>
  );
}

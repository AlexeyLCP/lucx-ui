import { useCallback, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Alert,
  Badge,
  Button,
  Card,
  Divider,
  Input,
  Modal,
  Popconfirm,
  Space,
  Switch,
  Tag,
  Typography,
  Upload,
} from 'antd';
import {
  CloudDownloadOutlined,
  DeleteOutlined,
  FileSearchOutlined,
  ReloadOutlined,
  ThunderboltOutlined,
  UploadOutlined,
} from '@ant-design/icons';

import { HttpUtil } from '@/utils';
import { keys } from '@/api/queryKeys';
import { useStatusQuery } from '@/api/queries/useStatusQuery';
import { tunnelsApi } from '@/api/tunnels';
import { sidecarOutboundsApi } from '@/api/sidecar-outbounds';
import { pluginsApi } from '@/api/plugins';
import type { SidecarProtocol } from '@/schemas/sidecar-outbound';
import type { BbrStatus } from '@/models/status';

type CoreKind =
  | 'naive'
  | 'olcrtc'
  | 'qwdtt'
  | 'csqtt'
  | 'mrtt'
  | 'masterdns'
  | 'aivpn'
  | 'openflux'
  | 'mieru'
  | 'trusttunnel'
  | 'anytls'
  | 'wgo'
  | 'tproxy'
  | 'mtproxy'
  | 'telemt'
  | 'mtproto-zig';

interface CoreStatusView {
  probe?: { running?: boolean };
  binaryExists?: boolean;
  binaryPath?: string;
}

interface CoreApiResult<T> {
  success?: boolean;
  obj?: T | null;
}

const CORE_API: Record<
  CoreKind,
  {
    key: () => readonly string[];
    status: () => Promise<CoreApiResult<CoreStatusView>>;
    logs: (n: number) => Promise<CoreApiResult<string[]>>;
    upload: (f: File) => Promise<unknown>;
    download: (u: string, sha256?: string) => Promise<unknown>;
    deleteBinary: () => Promise<unknown>;
  }
> = {
  naive: {
    key: keys.tunnels.naiveStatus,
    status: tunnelsApi.status,
    logs: tunnelsApi.logs,
    upload: tunnelsApi.upload,
    download: tunnelsApi.download,
    deleteBinary: tunnelsApi.deleteBinary,
  },
  olcrtc: {
    key: keys.tunnels.olcrtcStatus,
    status: tunnelsApi.olcrtcStatus,
    logs: tunnelsApi.olcrtcLogs,
    upload: tunnelsApi.olcrtcUpload,
    download: tunnelsApi.olcrtcDownload,
    deleteBinary: tunnelsApi.olcrtcDeleteBinary,
  },
  qwdtt: {
    key: keys.tunnels.qwdttStatus,
    status: tunnelsApi.qwdttStatus,
    logs: tunnelsApi.qwdttLogs,
    upload: tunnelsApi.qwdttUpload,
    download: tunnelsApi.qwdttDownload,
    deleteBinary: tunnelsApi.qwdttDeleteBinary,
  },
  csqtt: {
    key: keys.tunnels.csqttStatus,
    status: tunnelsApi.csqttStatus,
    logs: tunnelsApi.csqttLogs,
    upload: tunnelsApi.csqttUpload,
    download: tunnelsApi.csqttDownload,
    deleteBinary: tunnelsApi.csqttDeleteBinary,
  },
  mrtt: {
    key: keys.tunnels.mrttStatus,
    status: tunnelsApi.mrttStatus,
    logs: tunnelsApi.mrttLogs,
    upload: tunnelsApi.mrttUpload,
    download: tunnelsApi.mrttDownload,
    deleteBinary: tunnelsApi.mrttDeleteBinary,
  },
  masterdns: {
    key: keys.tunnels.masterdnsStatus,
    status: tunnelsApi.masterdnsStatus,
    logs: tunnelsApi.masterdnsLogs,
    upload: tunnelsApi.masterdnsUpload,
    download: tunnelsApi.masterdnsDownload,
    deleteBinary: tunnelsApi.masterdnsDeleteBinary,
  },
  aivpn: {
    key: keys.tunnels.aivpnStatus,
    status: tunnelsApi.aivpnStatus,
    logs: tunnelsApi.aivpnLogs,
    upload: tunnelsApi.aivpnUpload,
    download: tunnelsApi.aivpnDownload,
    deleteBinary: tunnelsApi.aivpnDeleteBinary,
  },
  openflux: {
    key: keys.tunnels.openfluxStatus,
    status: tunnelsApi.openfluxStatus,
    logs: tunnelsApi.openfluxLogs,
    upload: tunnelsApi.openfluxUpload,
    download: tunnelsApi.openfluxDownload,
    deleteBinary: tunnelsApi.openfluxDeleteBinary,
  },
  mieru: {
    key: keys.tunnels.mieruStatus,
    status: tunnelsApi.mieruStatus,
    logs: tunnelsApi.mieruLogs,
    upload: tunnelsApi.mieruUpload,
    download: tunnelsApi.mieruDownload,
    deleteBinary: tunnelsApi.mieruDeleteBinary,
  },
  trusttunnel: {
    key: keys.tunnels.trustTunnelStatus,
    status: tunnelsApi.trustTunnelStatus,
    logs: tunnelsApi.trustTunnelLogs,
    upload: tunnelsApi.trustTunnelUpload,
    download: tunnelsApi.trustTunnelDownload,
    deleteBinary: tunnelsApi.trustTunnelDeleteBinary,
  },
  wgo: {
    key: keys.tunnels.wgoStatus,
    status: tunnelsApi.wgoStatus,
    logs: tunnelsApi.wgoLogs,
    upload: tunnelsApi.wgoUpload,
    download: tunnelsApi.wgoDownload,
    deleteBinary: tunnelsApi.wgoDeleteBinary,
  },
  anytls: {
    key: keys.tunnels.anytlsStatus,
    status: tunnelsApi.anytlsStatus,
    logs: tunnelsApi.anytlsLogs,
    upload: tunnelsApi.anytlsUpload,
    download: tunnelsApi.anytlsDownload,
    deleteBinary: tunnelsApi.anytlsDeleteBinary,
  },
  tproxy: {
    key: keys.tunnels.tproxyStatus,
    status: tunnelsApi.tproxyStatus,
    logs: tunnelsApi.tproxyLogs,
    upload: tunnelsApi.tproxyUpload,
    download: tunnelsApi.tproxyDownload,
    deleteBinary: tunnelsApi.tproxyDeleteBinary,
  },
  mtproxy: {
    key: keys.tunnels.mtproxyStatus,
    status: tunnelsApi.mtproxyStatus,
    logs: tunnelsApi.mtproxyLogs,
    upload: tunnelsApi.mtproxyUpload,
    download: tunnelsApi.mtproxyDownload,
    deleteBinary: tunnelsApi.mtproxyDeleteBinary,
  },
  telemt: {
    key: keys.tunnels.telemtStatus,
    status: tunnelsApi.telemtStatus,
    logs: tunnelsApi.telemtLogs,
    upload: tunnelsApi.telemtUpload,
    download: tunnelsApi.telemtDownload,
    deleteBinary: tunnelsApi.telemtDeleteBinary,
  },
  'mtproto-zig': {
    key: keys.tunnels.mtprotoZigStatus,
    status: tunnelsApi.mtprotoZigStatus,
    logs: tunnelsApi.mtprotoZigLogs,
    upload: tunnelsApi.mtprotoZigUpload,
    download: tunnelsApi.mtprotoZigDownload,
    deleteBinary: tunnelsApi.mtprotoZigDeleteBinary,
  },
};

function useCoreStatus(kind: CoreKind) {
  const api = CORE_API[kind];
  return useQuery({
    queryKey: api.key(),
    queryFn: api.status,
    refetchInterval: 5000,
  });
}

function BinaryCard({ kind, title }: { kind: CoreKind; title: string }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const api = CORE_API[kind];
  const [busy, setBusy] = useState(false);
  const [downloadOpen, setDownloadOpen] = useState(false);
  const [downloadUrl, setDownloadUrl] = useState('');
  const [downloadSha, setDownloadSha] = useState('');
  const { data: res } = useCoreStatus(kind);
  const status = res?.success ? res.obj : undefined;
  const running = !!status?.probe?.running;
  const exists = !!status?.binaryExists;

  const invalidate = useCallback(() => {
    void qc.invalidateQueries({ queryKey: api.key() });
  }, [api, qc]);

  const run = useCallback(
    async (fn: () => Promise<{ success?: boolean }>) => {
      setBusy(true);
      try {
        await fn();
        invalidate();
      } finally {
        setBusy(false);
      }
    },
    [invalidate],
  );

  const upload = (file: File) => {
    void (async () => {
      setBusy(true);
      try {
        await api.upload(file);
        invalidate();
      } finally {
        setBusy(false);
      }
    })();
    return false;
  };

  const shaTrimmed = downloadSha.trim();
  const shaInvalid = shaTrimmed !== '' && !/^[0-9a-fA-F]{64}$/.test(shaTrimmed);

  const doDownload = async () => {
    if (!downloadUrl.trim() || shaInvalid) return;
    setBusy(true);
    try {
      await api.download(downloadUrl.trim(), shaTrimmed || undefined);
      setDownloadOpen(false);
      setDownloadUrl('');
      setDownloadSha('');
      invalidate();
    } finally {
      setBusy(false);
    }
  };

  const showLogs = async () => {
    const r = await api.logs(200);
    const lines = r.success && Array.isArray(r.obj) ? r.obj : [];
    Modal.info({
      title,
      width: 720,
      content: (
        <pre style={{ maxHeight: 420, overflow: 'auto', fontSize: 12 }}>
          {lines.length ? lines.join('\n') : '(empty)'}
        </pre>
      ),
    });
  };

  const i18nBase = `pages.tunnels.${kind}.binary`;

  return (
    <Card
      size="small"
      style={{ marginBottom: 12 }}
      title={title}
      extra={
        <Space>
          <Badge
            status={running ? 'success' : 'default'}
            text={
              running
                ? t('pages.tunnels.naive.status.running')
                : t('pages.tunnels.naive.status.stopped')
            }
          />
          <Tag color={exists ? 'green' : 'red'}>
            {exists ? t(`${i18nBase}.exists`) : t(`${i18nBase}.missing`)}
          </Tag>
        </Space>
      }
    >
      <Typography.Paragraph type="secondary" style={{ marginBottom: 8 }}>
        <Typography.Text code>{status?.binaryPath || '—'}</Typography.Text>
      </Typography.Paragraph>
      <Space wrap>
        <Upload
          accept="application/octet-stream,.exe"
          maxCount={1}
          showUploadList={false}
          beforeUpload={upload}
        >
          <Button icon={<UploadOutlined aria-hidden />} disabled={busy}>
            {t(`${i18nBase}.upload`)}
          </Button>
        </Upload>
        <Button
          icon={<CloudDownloadOutlined aria-hidden />}
          onClick={() => setDownloadOpen(true)}
          disabled={busy}
        >
          {t(`${i18nBase}.download`)}
        </Button>
        <Popconfirm
          title={t(`${i18nBase}.deleteConfirm`)}
          okText={t('delete')}
          cancelText={t('cancel')}
          onConfirm={() => run(() => api.deleteBinary() as Promise<{ success?: boolean }>)}
        >
          <Button icon={<DeleteOutlined aria-hidden />} danger disabled={busy}>
            {t(`${i18nBase}.delete`)}
          </Button>
        </Popconfirm>
        <Button icon={<FileSearchOutlined aria-hidden />} onClick={() => void showLogs()}>
          {t('pages.tunnels.naive.logs')}
        </Button>
      </Space>
      <Modal
        title={t(`${i18nBase}.download`)}
        open={downloadOpen}
        onCancel={() => setDownloadOpen(false)}
        onOk={() => void doDownload()}
        okText={t(`${i18nBase}.download`)}
        okButtonProps={{ disabled: !downloadUrl.trim() || shaInvalid }}
        confirmLoading={busy}
      >
        <Space direction="vertical" style={{ width: '100%' }}>
          <Input
            placeholder="https://…/binary"
            value={downloadUrl}
            onChange={(e) => setDownloadUrl(e.target.value)}
          />
          <Input
            placeholder={t(`${i18nBase}.sha256Placeholder`)}
            value={downloadSha}
            status={shaInvalid ? 'error' : undefined}
            onChange={(e) => setDownloadSha(e.target.value)}
          />
          <Typography.Text type={shaInvalid ? 'danger' : 'secondary'} style={{ fontSize: 12 }}>
            {shaInvalid ? t(`${i18nBase}.sha256Invalid`) : t(`${i18nBase}.sha256Hint`)}
          </Typography.Text>
        </Space>
      </Modal>
    </Card>
  );
}

function AwgCard() {
  const { t } = useTranslation();
  const [busy, setBusy] = useState(false);
  const { status, fetched, refresh } = useStatusQuery();
  const awg = status.awg;

  const restartIfaces = async () => {
    setBusy(true);
    try {
      await HttpUtil.post('/panel/api/server/restartAwg');
      await refresh();
    } finally {
      setBusy(false);
    }
  };

  const rebuildModule = async () => {
    setBusy(true);
    try {
      await HttpUtil.post('/panel/api/server/rebuildAwgModule');
      await refresh();
    } finally {
      setBusy(false);
    }
  };

  const uninstallModule = async () => {
    setBusy(true);
    try {
      await HttpUtil.post('/panel/api/server/uninstallAwgModule');
      await refresh();
    } finally {
      setBusy(false);
    }
  };

  const loaded = !!awg.moduleLoaded;
  const rebuilding = !!awg.rebuildRunning;
  const ifList = (awg.ifnames || []).join(', ');
  const showMissing = fetched && (awg.errorMsg === 'module_not_loaded' || !awg.moduleLoaded);

  return (
    <Card
      size="small"
      style={{ marginBottom: 12 }}
      title={t('pages.settings.cores.awgTitle')}
      extra={
        <Space>
          <Badge
            status={
              !fetched ? 'default' : loaded ? (awg.interfaces ? 'success' : 'default') : 'error'
            }
            text={
              !fetched
                ? t('loading')
                : loaded
                  ? t('pages.settings.cores.awgModuleLoaded')
                  : t('pages.settings.cores.awgModuleMissing')
            }
          />
          {awg.moduleAwg31 ? (
            <Tag color="geekblue">AWG3.1</Tag>
          ) : awg.moduleAwg3 ? (
            <Tag color="blue">AWG3</Tag>
          ) : null}
          {awg.version && <Tag>{awg.version}</Tag>}
        </Space>
      }
    >
      <Typography.Paragraph type="secondary">
        {t('pages.settings.cores.awgDesc')}
      </Typography.Paragraph>
      {rebuilding && (
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 12 }}
          message={t('pages.settings.cores.awgRebuildRunning')}
        />
      )}
      {awg.rebootNeeded && !rebuilding && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 12 }}
          message={t('pages.settings.cores.awgRebootNeeded')}
        />
      )}
      {showMissing && !rebuilding && (
        <Alert
          type="error"
          showIcon
          style={{ marginBottom: 12 }}
          message={t('pages.index.awgModuleNotLoadedHint')}
        />
      )}
      {fetched && awg.errorMsg && awg.errorMsg !== 'module_not_loaded' && (
        <Alert type="error" showIcon style={{ marginBottom: 12 }} message={awg.errorMsg} />
      )}
      <Typography.Paragraph>
        {t('pages.index.awgInterfaces', { n: awg.interfaces ?? 0 })}
        {ifList ? ` · ${ifList}` : ''}
      </Typography.Paragraph>
      <Space wrap>
        <Button
          icon={<ReloadOutlined aria-hidden />}
          disabled={busy || rebuilding || !loaded}
          onClick={() => void restartIfaces()}
        >
          {t('pages.settings.cores.awgRestart')}
        </Button>
        <Popconfirm
          title={
            loaded
              ? t('pages.settings.cores.awgRebuildConfirm')
              : t('pages.settings.cores.awgInstallConfirm')
          }
          okText={t('confirm')}
          cancelText={t('cancel')}
          onConfirm={() => void rebuildModule()}
        >
          <Button type="primary" disabled={busy || rebuilding} loading={rebuilding}>
            {loaded ? t('pages.settings.cores.awgRebuild') : t('pages.settings.cores.awgInstall')}
          </Button>
        </Popconfirm>
        <Popconfirm
          title={t('pages.settings.cores.awgUninstallConfirm')}
          okText={t('confirm')}
          cancelText={t('cancel')}
          onConfirm={() => void uninstallModule()}
        >
          <Button danger disabled={busy || rebuilding}>
            {t('pages.settings.cores.awgUninstall')}
          </Button>
        </Popconfirm>
      </Space>
    </Card>
  );
}

// LUCX-HOOK: BBR congestion-control tuning. AWG/WireGuard rides on UDP and is
// unaffected by TCP congestion control, but every TCP flow the panel proxies
// (Xray outbounds, traffic relayed out of an AWG tunnel) benefits from BBR
// over the kernel's CUBIC default on higher-latency or lossy paths. Mirrors
// x-ui.sh's enable_bbr/disable_bbr CLI menu so this toggle and the legacy
// shell command agree on state (same /etc/sysctl.d/99-bbr-x-ui.conf).
function BbrCard() {
  const { t } = useTranslation();
  const [busy, setBusy] = useState(false);
  const { data: bbrRes, refetch } = useQuery({
    queryKey: ['server', 'bbrStatus'],
    queryFn: async () =>
      HttpUtil.get<BbrStatus>('/panel/api/server/bbrStatus', undefined, { silent: true }),
    refetchInterval: 10000,
  });
  const bbr = bbrRes?.obj;

  const toggle = async (checked: boolean) => {
    setBusy(true);
    try {
      await HttpUtil.post(checked ? '/panel/api/server/enableBbr' : '/panel/api/server/disableBbr');
      await refetch();
    } finally {
      setBusy(false);
    }
  };

  if (bbr?.windows) return null;

  return (
    <Card
      size="small"
      style={{ marginBottom: 12 }}
      title={
        <>
          <ThunderboltOutlined style={{ marginRight: 6 }} />
          {t('pages.settings.cores.bbrTitle')}
        </>
      }
      extra={
        <Space>
          {bbr && !bbr.supported && (
            <Tag color="red">{t('pages.settings.cores.bbrUnsupported')}</Tag>
          )}
          {bbr?.congestionControl && (
            <Tag>
              {bbr.congestionControl} / {bbr.qdisc || '—'}
            </Tag>
          )}
          <Switch
            checked={!!bbr?.enabled}
            disabled={busy || !bbr || !bbr.supported}
            loading={busy}
            onChange={(checked) => void toggle(checked)}
          />
        </Space>
      }
    >
      <Typography.Paragraph type="secondary">
        {t('pages.settings.cores.bbrDesc')}
      </Typography.Paragraph>
      {bbr && !bbr.supported && (
        <Alert type="warning" showIcon message={t('pages.settings.cores.bbrUnsupportedHint')} />
      )}
    </Card>
  );
}
// END LUCX-HOOK

export default function CoresTab() {
  const { t } = useTranslation();
  return (
    <div>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message={t('pages.settings.cores.banner')}
        description={
          <>
            {t('pages.settings.cores.bannerDesc')}{' '}
            <Link to="/tunnels">{t('pages.settings.cores.openTunnelConfigs')}</Link>
          </>
        }
      />
      <AwgCard />
      <BbrCard />
      <Divider />
      <Typography.Title level={5}>{t('pages.settings.cores.tunnelBinaries')}</Typography.Title>
      <PluginCard />
      <BinaryCard kind="naive" title="NaiveProxy" />
      <BinaryCard kind="olcrtc" title="olcRTC" />
      <BinaryCard kind="qwdtt" title="qWDTT" />
      <BinaryCard kind="csqtt" title="CSQTT" />
      <BinaryCard kind="mrtt" title="MRTT" />
      <BinaryCard kind="masterdns" title="MasterDnsVPN" />
      <BinaryCard kind="aivpn" title="AIVPN" />
      <BinaryCard kind="openflux" title="OpenFlux" />
      <BinaryCard kind="mieru" title="mieru" />
      <BinaryCard kind="trusttunnel" title="TrustTunnel" />
      <BinaryCard kind="anytls" title="AnyTLS" />
      <BinaryCard kind="wgo" title="WG obfuscator (wgobfs)" />
      <BinaryCard kind="tproxy" title="Telegram WEB proxy" />
      <BinaryCard kind="mtproxy" title="MTProxy" />
      <BinaryCard kind="telemt" title="Telemt (LucX)" />
      <BinaryCard kind="mtproto-zig" title="MTProto Zig WEB" />
      <Divider />
      <Typography.Title level={5}>{t('pages.settings.cores.clientBinaries')}</Typography.Title>
      <ClientBinaryCard protocol="naive" titleKey="pages.settings.cores.naiveClient" />
      <ClientBinaryCard protocol="mieru" titleKey="pages.settings.cores.mieruClient" />
      <ClientBinaryCard protocol="trusttunnel" titleKey="pages.settings.cores.trusttunnelClient" />
    </div>
  );
}

function PluginCard() {
  const [busy, setBusy] = useState(false);
  const { data, refetch } = useQuery({
    queryKey: ['plugins'],
    queryFn: pluginsApi.list,
    refetchInterval: 5000,
  });
  const run = async (fn: () => Promise<unknown>) => {
    setBusy(true);
    try {
      await fn();
      await refetch();
    } finally {
      setBusy(false);
    }
  };
  const { t } = useTranslation();
  return (
    <Card size="small" style={{ marginBottom: 12 }} title={t('pages.inbounds.form.pluginsTitle')}>
      <Typography.Paragraph type="secondary">
        {t('pages.inbounds.form.pluginsDesc')}
      </Typography.Paragraph>
      <Upload
        accept=".zip"
        showUploadList={false}
        beforeUpload={(file) => {
          void run(() => pluginsApi.install(file));
          return false;
        }}
      >
        <Button icon={<UploadOutlined aria-hidden />} disabled={busy}>
          {t('pages.settings.cores.pluginsInstall')}
        </Button>
      </Upload>
      <Space direction="vertical" style={{ width: '100%', marginTop: 12 }}>
        {(data?.success ? (data.obj ?? []) : []).map((plugin) => (
          <Space key={plugin.manifest.id} wrap>
            <Tag>
              {plugin.manifest.name} {plugin.manifest.version}
            </Tag>
            <Badge
              status={plugin.running ? 'success' : 'default'}
              text={plugin.running ? 'running' : 'stopped'}
            />
            <Button
              size="small"
              onClick={() =>
                void run(() =>
                  plugin.running
                    ? pluginsApi.stop(plugin.manifest.id)
                    : pluginsApi.start(plugin.manifest.id),
                )
              }
              disabled={busy}
            >
              {plugin.running
                ? t('pages.settings.cores.pluginsStop')
                : t('pages.settings.cores.pluginsStart')}
            </Button>
            <Button
              size="small"
              onClick={() => void run(() => pluginsApi.restart(plugin.manifest.id))}
              disabled={busy}
            >
              {t('pages.settings.cores.pluginsRestart')}
            </Button>
            <Popconfirm
              title={t('pages.settings.cores.pluginsDeleteConfirm')}
              onConfirm={() => void run(() => pluginsApi.remove(plugin.manifest.id))}
            >
              <Button size="small" danger disabled={busy}>
                {t('pages.settings.cores.pluginsDelete')}
              </Button>
            </Popconfirm>
          </Space>
        ))}
      </Space>
    </Card>
  );
}

function ClientBinaryCard({ protocol, titleKey }: { protocol: SidecarProtocol; titleKey: string }) {
  const { t } = useTranslation();
  const [busy, setBusy] = useState(false);
  const { data: res, refetch } = useQuery({
    queryKey: ['sidecar-outbounds', 'binaries'],
    queryFn: sidecarOutboundsApi.binaries,
    refetchInterval: 5000,
  });
  const info = res?.success ? res.obj?.[protocol] : undefined;
  const exists = !!info?.exists;
  const upload = (file: File) => {
    void (async () => {
      setBusy(true);
      try {
        await sidecarOutboundsApi.upload(protocol, file);
        await refetch();
      } finally {
        setBusy(false);
      }
    })();
    return false;
  };
  return (
    <Card
      size="small"
      style={{ marginBottom: 12 }}
      title={t(titleKey)}
      extra={
        <Tag color={exists ? 'green' : 'red'}>
          {exists
            ? t('pages.tunnels.naive.binary.exists')
            : t('pages.tunnels.naive.binary.missing')}
        </Tag>
      }
    >
      <Typography.Paragraph type="secondary" style={{ marginBottom: 8 }}>
        <Typography.Text code>{info?.path || '—'}</Typography.Text>
      </Typography.Paragraph>
      <Space wrap>
        <Upload
          accept="application/octet-stream,.exe"
          maxCount={1}
          showUploadList={false}
          beforeUpload={upload}
        >
          <Button icon={<UploadOutlined aria-hidden />} disabled={busy}>
            {t('pages.tunnels.naive.binary.upload')}
          </Button>
        </Upload>
        <Popconfirm
          title={t('pages.tunnels.naive.binary.deleteConfirm')}
          okText={t('delete')}
          cancelText={t('cancel')}
          onConfirm={() => {
            void (async () => {
              setBusy(true);
              try {
                await sidecarOutboundsApi.deleteBinary(protocol);
                await refetch();
              } finally {
                setBusy(false);
              }
            })();
          }}
        >
          <Button icon={<DeleteOutlined aria-hidden />} danger disabled={busy}>
            {t('pages.tunnels.naive.binary.delete')}
          </Button>
        </Popconfirm>
      </Space>
    </Card>
  );
}

import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, Button, Modal, Spin, Switch, Tag, Typography } from 'antd';
import { CloudDownloadOutlined } from '@ant-design/icons';

import { HttpUtil, PromiseUtil } from '@/utils';
import { formatPanelVersion } from '@/lib/panel-version';
import type { PanelReleaseNote, PanelReleaseNotes, PanelUpdateStatus } from '@/generated/types';
import './VersionModal.css';
import './PanelUpdateModal.css';

type UpdateOutcome = 'success' | 'failed' | 'timeout';

export interface PanelUpdateInfo {
  channel?: string;
  currentVersion: string;
  latestVersion: string;
  currentCommit?: string;
  latestCommit?: string;
  updateAvailable: boolean;
  releaseNotes?: string;
  dockerImage?: boolean;
}

interface BusyEvent {
  busy: boolean;
  tip?: string;
}

interface PanelUpdateModalProps {
  open: boolean;
  info: PanelUpdateInfo;
  devChannelEnable?: boolean;
  onChannelChange?: (dev: boolean) => void | Promise<void>;
  onClose: () => void;
  onBusy: (e: BusyEvent) => void;
}

const POLL_INITIAL_MS = 5_000;
const POLL_DEADLINE_MS = 15 * 60_000;
const POLL_INTERVAL_MS = 3_000;

export default function PanelUpdateModal({
  open,
  info,
  devChannelEnable,
  onChannelChange,
  onClose,
  onBusy,
}: PanelUpdateModalProps) {
  const { t } = useTranslation();
  const [modal, contextHolder] = Modal.useModal();
  const [channelBusy, setChannelBusy] = useState(false);
  const [notesExpanded, setNotesExpanded] = useState(false);
  const [feed, setFeed] = useState<PanelReleaseNote[]>([]);
  const [hasMore, setHasMore] = useState(false);
  const [page, setPage] = useState(1);
  // Starts true: the modal renders nothing while closed, and on open the
  // spinner must show until the first fetch settles.
  const [feedLoading, setFeedLoading] = useState(true);
  const [moreLoading, setMoreLoading] = useState(false);

  const isDev = info.channel === 'dev';
  const isDockerImage = info.dockerImage === true;
  const showNotes = !isDockerImage && info.updateAvailable;
  const notes = (info.releaseNotes || '').trim();

  useEffect(() => {
    if (!open || !showNotes) return;
    let cancelled = false;
    HttpUtil.get<PanelReleaseNotes>(
      '/panel/api/server/getPanelReleaseNotes',
      { page: 1 },
      { silent: true },
    )
      .then((msg) => {
        if (cancelled) return;
        const obj = msg?.success ? msg.obj : null;
        setFeed(obj?.items ?? []);
        setHasMore(!!obj?.hasMore);
        setPage(obj?.page ?? 1);
      })
      .finally(() => {
        if (!cancelled) setFeedLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [open, showNotes]);

  async function loadMoreNotes() {
    const next = page + 1;
    setMoreLoading(true);
    try {
      const msg = await HttpUtil.get<PanelReleaseNotes>(
        '/panel/api/server/getPanelReleaseNotes',
        { page: next },
        { silent: true },
      );
      const obj = msg?.success ? msg.obj : null;
      if (!obj) {
        setHasMore(false);
        return;
      }
      setFeed((prev) => [...prev, ...(obj.items ?? [])]);
      setHasMore(!!obj.hasMore);
      setPage(obj.page ?? next);
    } finally {
      setMoreLoading(false);
    }
  }

  function formatPublished(iso?: string): string {
    if (!iso) return '';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    return d.toLocaleDateString();
  }

  // Reset from the modal's close event, not from an effect: the oxlint
  // set-state-in-effect rule forbids synchronous setState in useEffect.
  function resetNotesState() {
    setFeed([]);
    setHasMore(false);
    setPage(1);
    setFeedLoading(true);
    setMoreLoading(false);
    setNotesExpanded(false);
  }

  async function pollUpdateStatus(expectedRunId: string): Promise<UpdateOutcome> {
    await PromiseUtil.sleep(POLL_INITIAL_MS);
    const deadline = Date.now() + POLL_DEADLINE_MS;
    while (Date.now() < deadline) {
      try {
        const msg = await HttpUtil.get<PanelUpdateStatus>(
          '/panel/api/server/getUpdateStatus',
          undefined,
          { silent: true, timeout: 2000 },
        );
        const status = msg?.obj ?? undefined;
        if (status?.runId === expectedRunId) {
          if (status.state === 'success') return 'success';
          if (status.state === 'failed') return 'failed';
        }
      } catch {
        /* still restarting */
      }
      await PromiseUtil.sleep(POLL_INTERVAL_MS);
    }
    return 'timeout';
  }

  async function handleChannel(checked: boolean) {
    if (!onChannelChange) return;
    setChannelBusy(true);
    try {
      await onChannelChange(checked);
    } finally {
      setChannelBusy(false);
    }
  }

  async function runPanelUpdate() {
    const baseTip = t('pages.index.dontRefresh');
    const tip = info.latestVersion ? `${baseTip} (${info.latestVersion})` : baseTip;
    onClose();
    onBusy({ busy: true, tip });
    const result = await HttpUtil.post<{ runId: string }>('/panel/api/server/updatePanel');
    if (!result?.success) {
      onBusy({ busy: false });
      return;
    }
    const outcome = await pollUpdateStatus(result.obj?.runId ?? '');
    onBusy({ busy: false });
    if (outcome === 'success') {
      await PromiseUtil.sleep(800);
      window.location.reload();
      return;
    }
    modal[outcome === 'failed' ? 'error' : 'warning']({
      title: t(
        outcome === 'failed'
          ? 'pages.index.panelUpdateFailedTitle'
          : 'pages.index.panelUpdateUnknownTitle',
      ),
      content: t(
        outcome === 'failed'
          ? 'pages.index.panelUpdateFailedDesc'
          : 'pages.index.panelUpdateUnknownDesc',
      ),
      okText: t('refresh'),
      onOk: () => window.location.reload(),
    });
  }

  function updatePanel() {
    if (isDockerImage) return;
    modal.confirm({
      title: t('pages.index.panelUpdateDialog'),
      content: t('pages.index.panelUpdateDialogDesc').replace(
        '#version#',
        info.latestVersion || '',
      ),
      okText: t('confirm'),
      cancelText: t('cancel'),
      onOk: () => {
        void runPanelUpdate();
      },
    });
  }

  return (
    <>
      {contextHolder}
      <Modal
        open={open}
        title={t('pages.index.updatePanel')}
        footer={null}
        onCancel={onClose}
        width={640}
        afterOpenChange={(visible) => {
          if (!visible) resetNotesState();
        }}
      >
        {isDockerImage ? (
          <Alert
            type="info"
            className="mb-12"
            title={t('pages.index.panelUpdateDockerNotice')}
            showIcon
          />
        ) : (
          info.updateAvailable && (
            <Alert
              type="warning"
              className="mb-12"
              title={t('pages.index.panelUpdateDesc')}
              showIcon
            />
          )
        )}

        <div className="version-list">
          <div className="version-list-item">
            <span>{t('pages.index.devChannel')}</span>
            <Switch
              aria-label={t('pages.index.devChannel')}
              checked={!!devChannelEnable}
              loading={channelBusy}
              onChange={handleChannel}
            />
          </div>
        </div>

        {devChannelEnable && (
          <Alert
            type="info"
            className="mb-12"
            title={t('pages.index.devChannelWarning')}
            showIcon
          />
        )}

        <div className="version-list">
          <div className="version-list-item">
            <span>
              {isDev ? t('pages.index.currentCommit') : t('pages.index.currentPanelVersion')}
            </span>
            {isDev ? (
              <Tag color="green">{info.currentCommit || '?'}</Tag>
            ) : (
              <Tag color="green">
                {formatPanelVersion(window.X_UI_CUR_VER || info.currentVersion) || '?'}
              </Tag>
            )}
          </div>
          {info.updateAvailable ? (
            <div className="version-list-item">
              <span>
                {isDev ? t('pages.index.latestCommit') : t('pages.index.latestPanelVersion')}
              </span>
              <Tag color="purple">{(isDev ? info.latestCommit : info.latestVersion) || '-'}</Tag>
            </div>
          ) : (
            <div className="version-list-item">
              <span>{t('pages.index.panelUpToDate')}</span>
              <Tag color="green">{t('pages.index.panelUpToDate')}</Tag>
            </div>
          )}
        </div>

        {showNotes && (feedLoading || feed.length > 0 || notes) && (
          <div className="release-notes">
            <div className="release-notes-title">{t('pages.index.releaseNotes')}</div>
            {feedLoading ? (
              <div className="release-notes-loading">
                <Spin size="small" />
              </div>
            ) : feed.length > 0 ? (
              <>
                {feed.map((item) => (
                  <div key={item.tag} className="release-note-item">
                    <div className="release-note-meta">
                      <Tag color="purple">{item.tag}</Tag>
                      {item.publishedAt ? (
                        <span className="release-note-date">
                          {formatPublished(item.publishedAt)}
                        </span>
                      ) : null}
                    </div>
                    {item.body ? (
                      <Typography.Paragraph className="release-notes-body">
                        {item.body}
                      </Typography.Paragraph>
                    ) : null}
                  </div>
                ))}
                {hasMore ? (
                  <Button
                    type="link"
                    size="small"
                    loading={moreLoading}
                    onClick={() => {
                      void loadMoreNotes();
                    }}
                  >
                    {t('pages.index.releaseNotesLoadMore')}
                  </Button>
                ) : null}
              </>
            ) : (
              <Typography.Paragraph
                className="release-notes-body"
                ellipsis={
                  notesExpanded
                    ? false
                    : {
                        rows: 8,
                        expandable: true,
                        symbol: t('pages.index.releaseNotesMore'),
                        onExpand: () => setNotesExpanded(true),
                      }
                }
              >
                {notes}
              </Typography.Paragraph>
            )}
          </div>
        )}

        <div className="actions-row">
          <Button
            type="primary"
            disabled={!info.updateAvailable || isDockerImage}
            onClick={updatePanel}
            icon={<CloudDownloadOutlined aria-hidden />}
          >
            {t('pages.index.updatePanel')}
          </Button>
        </div>
      </Modal>
    </>
  );
}

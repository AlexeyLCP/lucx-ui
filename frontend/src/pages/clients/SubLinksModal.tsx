import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useQuery } from '@tanstack/react-query';
import { Alert, Button, Modal, Table, Tooltip, Typography, message } from 'antd';
import type { TableColumnType } from 'antd';
import { CopyOutlined, DownloadOutlined } from '@ant-design/icons';

import {
  GROUP_CLIENT_PAGE_SIZE,
  groupSubscriptionExportPath,
  useGroupClientPage,
} from '@/api/groupClients';

import { keys } from '@/api/queryKeys';
import type { ClientRecord } from '@/hooks/useClients';
import { ClientSubLinkIdentitySchema } from '@/generated/zod';
import { HttpUtil } from '@/utils';
import { buildSubLinks, type SubSettingsLinks } from '@/lib/sub/links';

type SubLinksModalProps = {
  open: boolean;
  subSettings?: SubSettingsLinks;
  onOpenChange: (open: boolean) => void;
} & (
  | { emails: string[]; clients: ClientRecord[]; group?: never }
  | { group: string; emails?: never; clients?: never }
);

interface Row {
  key: string;
  email: string;
  subId: string;
  link: string;
  jsonLink: string;
  clashLink: string;
  amneziaLink: string;
}

const lookupBatchSize = 1000;
const lookupResponseSchema = ClientSubLinkIdentitySchema.array();

async function verifySelectedClients(
  selected: { email: string; id: number }[],
  signal: AbortSignal,
) {
  const verified = [];
  for (let start = 0; start < selected.length; start += lookupBatchSize) {
    signal.throwIfAborted();
    const batch = selected.slice(start, start + lookupBatchSize);
    const response = await HttpUtil.post(
      '/panel/api/clients/subLinks/lookup',
      { emails: batch.map(({ email }) => email) },
      { silent: true, signal, headers: { 'Content-Type': 'application/json' } },
    );
    if (!response.success) continue;
    const parsed = lookupResponseSchema.safeParse(response.obj);
    if (!parsed.success) continue;
    const byEmail = new Map(parsed.data.map((client) => [client.email, client]));
    for (const { email, id } of batch) {
      const current = byEmail.get(email);
      if (current?.id === id) verified.push(current);
    }
  }
  signal.throwIfAborted();
  return verified;
}

export default function SubLinksModal({
  open,
  emails,
  clients,
  group,
  subSettings,
  onOpenChange,
}: SubLinksModalProps) {
  const { t } = useTranslation();
  const [messageApi, messageContextHolder] = message.useMessage();

  const enabled = !!(
    (subSettings?.enable && subSettings?.subURI) ||
    (subSettings?.subJsonEnable && subSettings?.subJsonURI) ||
    (subSettings?.subClashEnable && subSettings?.subClashURI) ||
    (subSettings?.subAwgEnable && subSettings?.subAwgURI)
  );

  const [page, setPage] = useState(1);
  const [copying, setCopying] = useState(false);
  const groupPage = useGroupClientPage(
    { group: group ?? '', mode: 'links', page },
    !!group && open && enabled,
  );
  const selected = useMemo(() => {
    const idsByEmail = new Map((clients ?? []).map(({ email, id }) => [email, id]));
    return (emails ?? []).flatMap((email) => {
      const id = idsByEmail.get(email);
      return id === undefined ? [] : [{ email, id }];
    });
  }, [clients, emails]);
  const verifySelection = open && enabled && emails !== undefined && selected.length > 0;
  const selection = useQuery({
    queryKey: keys.clients.subLinks(selected),
    queryFn: ({ signal }) => verifySelectedClients(selected, signal),
    enabled: verifySelection,
    retry: false,
    staleTime: 0,
    gcTime: 0,
    networkMode: 'always',
    refetchOnMount: 'always',
    refetchOnWindowFocus: 'always',
  });
  const verifying = verifySelection && (selection.isPending || selection.isFetching);
  const verified =
    verifySelection && !verifying && selection.isSuccess ? selection.data : undefined;
  const unavailable = !verifying && enabled && emails ? emails.length - (verified?.length ?? 0) : 0;
  const loading = verifying || groupPage.isFetching;

  const exportPath = group ? groupSubscriptionExportPath(group) : undefined;
  const rows = useMemo<Row[]>(() => {
    if (!enabled) return [];
    function row(email: string, subId: string): Row | null {
      const L = buildSubLinks(subSettings, subId);
      if (!L.sub && !L.json && !L.clash && !L.amnezia) return null;
      return {
        key: email,
        email,
        subId,
        link: L.sub,
        jsonLink: L.json,
        clashLink: L.clash,
        amneziaLink: L.amnezia,
      };
    }
    if (group)
      return (groupPage.data?.items ?? []).flatMap(({ email, subId }) => {
        const r = row(email, subId);
        return r ? [r] : [];
      });
    return (verified ?? []).flatMap(({ email, subId }) => {
      if (!subId) return [];
      const r = row(email, subId);
      return r ? [r] : [];
    });
  }, [verified, enabled, group, groupPage.data?.items, subSettings]);
  const total = group ? (groupPage.data?.total ?? 0) : rows.length;

  function allText() {
    return rows
      .map((r) =>
        [r.email, r.link, r.jsonLink, r.clashLink, r.amneziaLink].filter(Boolean).join('\t'),
      )
      .join('\n');
  }

  async function copyAll() {
    if (!exportPath) {
      await copy(allText(), t('pages.clients.subLinksCopiedAll', { count: total }));
      return;
    }
    setCopying(true);
    try {
      const content = async () => {
        const response = await fetch(exportPath, { credentials: 'same-origin' });
        if (!response.ok || !response.headers.get('Content-Type')?.startsWith('text/plain')) {
          throw new Error(t('somethingWentWrong'));
        }
        return response.blob();
      };
      if (typeof ClipboardItem !== 'undefined' && navigator.clipboard?.write) {
        await navigator.clipboard.write([
          new ClipboardItem({
            'text/plain': content().then((blob) => new Blob([blob], { type: 'text/plain' })),
          }),
        ]);
      } else {
        await navigator.clipboard.writeText(await (await content()).text());
      }
      messageApi.success(t('copied'));
    } catch {
      messageApi.error(t('somethingWentWrong'));
    } finally {
      setCopying(false);
    }
  }

  async function copy(text: string, label?: string) {
    try {
      await navigator.clipboard.writeText(text);
      messageApi.success(label || t('copied'));
    } catch {
      messageApi.error(t('somethingWentWrong'));
    }
  }

  function download() {
    const blob = new Blob([allText()], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    const stamp = new Date().toISOString().replace(/[:.]/g, '-').slice(0, 19);
    a.href = url;
    a.download = `sub-links-${stamp}.txt`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  }

  const columns: TableColumnType<Row>[] = [
    {
      title: t('pages.clients.client'),
      dataIndex: 'email',
      key: 'email',
      width: 180,
      ellipsis: true,
    },
  ];

  function addLinkCol(title: string, dataIndex: keyof Row, width = 200) {
    columns.push({
      title,
      dataIndex,
      key: dataIndex,
      ellipsis: true,
      width,
      render: (link: string) =>
        link ? (
          <Tooltip title={link} placement="topLeft">
            <Typography.Text copyable={false} ellipsis>
              {link}
            </Typography.Text>
          </Tooltip>
        ) : (
          '—'
        ),
    });
    columns.push({
      // LUCX-HOOK: the copy action column needs a discernible header for a11y.
      title: (
        <span
          style={{
            position: 'absolute',
            width: 1,
            height: 1,
            overflow: 'hidden',
            clipPath: 'inset(50%)',
          }}
        >
          {t('copy')}
        </span>
      ),
      key: `${dataIndex}-copy`,
      width: 48,
      render: (_v, row) => {
        const link = row[dataIndex] as string;
        if (!link) return null;
        return (
          <Button
            size="small"
            type="text"
            aria-label={t('copy')}
            icon={<CopyOutlined aria-hidden />}
            onClick={() => copy(link, t('copied'))}
          />
        );
      },
    });
  }

  if (rows.some((r) => r.link)) addLinkCol(t('pages.clients.subLinkColumn'), 'link');
  if (rows.some((r) => r.jsonLink)) addLinkCol(t('pages.clients.subJsonLinkColumn'), 'jsonLink');
  if (rows.some((r) => r.clashLink)) addLinkCol('Clash', 'clashLink');
  if (rows.some((r) => r.amneziaLink)) addLinkCol('Amnezia', 'amneziaLink');

  return (
    <>
      {messageContextHolder}
      <Modal
        open={open}
        title={t('pages.clients.subLinksTitle', { count: total })}
        width={960}
        footer={
          <div style={{ display: 'flex', justifyContent: 'space-between' }}>
            <Button onClick={() => onOpenChange(false)}>{t('close')}</Button>
            <div style={{ display: 'flex', gap: 8 }}>
              <Button
                icon={<CopyOutlined aria-hidden />}
                disabled={!total}
                loading={copying}
                onClick={copyAll}
              >
                {t('pages.clients.subLinksCopyAll')}
              </Button>
              <Button
                type="primary"
                icon={<DownloadOutlined aria-hidden />}
                disabled={!total}
                href={exportPath}
                download={exportPath ? 'sub-links.txt' : undefined}
                onClick={exportPath ? undefined : download}
              >
                {t('download')}
              </Button>
            </div>
          </div>
        }
        onCancel={() => onOpenChange(false)}
      >
        {!enabled && (
          <Alert
            type="warning"
            showIcon
            title={t('pages.clients.subLinksDisabled')}
            description={t('pages.clients.subLinksDisabledHint')}
            style={{ marginBottom: 12 }}
          />
        )}
        {unavailable > 0 && (
          <Alert
            type="warning"
            showIcon
            title={t('pages.clients.subLinksUnavailable', { count: unavailable })}
            style={{ marginBottom: 12 }}
          />
        )}
        {enabled && !total && !unavailable && !loading && !groupPage.isError && (
          <Alert
            type="info"
            showIcon
            title={t('pages.clients.subLinksEmpty')}
            style={{ marginBottom: 12 }}
          />
        )}
        {groupPage.isError && (
          <Alert showIcon type="error" title={groupPage.error.message || t('somethingWentWrong')} />
        )}
        {enabled && (total > 0 || loading) && (
          <Table<Row>
            dataSource={rows}
            columns={columns}
            size="small"
            loading={loading}
            pagination={
              group
                ? {
                    current: page,
                    pageSize: GROUP_CLIENT_PAGE_SIZE,
                    total,
                    showSizeChanger: false,
                    onChange: setPage,
                  }
                : false
            }
            scroll={{ x: true, y: 360 }}
          />
        )}
      </Modal>
    </>
  );
}

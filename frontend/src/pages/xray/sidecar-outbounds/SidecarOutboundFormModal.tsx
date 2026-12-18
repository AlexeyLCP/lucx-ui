// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button, Form, Input, Modal, Select, Switch, message } from 'antd';

import { sidecarOutboundsApi } from '@/api/sidecar-outbounds';
import type { SidecarOutbound, SidecarProtocol } from '@/schemas/sidecar-outbound';

interface Props {
  open: boolean;
  onClose: () => void;
  onSaved: () => void;
  initial?: SidecarOutbound | null;
}

export function SidecarOutboundFormModal({ open, onClose, onSaved, initial }: Props) {
  const { t } = useTranslation();
  const [protocol, setProtocol] = useState<SidecarProtocol>('naive');
  const [tag, setTag] = useState('');
  const [remark, setRemark] = useState('');
  const [enable, setEnable] = useState(true);
  const [link, setLink] = useState('');
  const [host, setHost] = useState('');
  const [port, setPort] = useState('');
  const [user, setUser] = useState('');
  const [pass, setPass] = useState('');
  const [extraSettings, setExtraSettings] = useState<Record<string, unknown>>({});
  const [linkBaseline, setLinkBaseline] = useState<{
    link: string;
    host: string;
    port: string;
    user: string;
    pass: string;
  }>({ link: '', host: '', port: '', user: '', pass: '' });
  const [saving, setSaving] = useState(false);
  const [messageApi, holder] = message.useMessage();

  useEffect(() => {
    if (!open) return;
    if (initial) {
      setProtocol(initial.protocol);
      setTag(initial.tag);
      setRemark(initial.remark ?? '');
      setEnable(initial.enable);
      try {
        const s = JSON.parse(initial.settings || '{}') as Record<string, unknown>;
        const initLink = String(s.link ?? '');
        const initHost = String(s.host ?? '');
        const initPort = s.port ? String(s.port) : '';
        const initUser = String(s.user ?? '');
        const initPass = String(s.pass ?? '');
        setExtraSettings(s);
        setLink(initLink);
        setHost(initHost);
        setPort(initPort);
        setUser(initUser);
        setPass(initPass);
        setLinkBaseline({
          link: initLink,
          host: initHost,
          port: initPort,
          user: initUser,
          pass: initPass,
        });
      } catch {
        setExtraSettings({});
        setLink('');
        setHost('');
        setPort('');
        setUser('');
        setPass('');
        setLinkBaseline({ link: '', host: '', port: '', user: '', pass: '' });
      }
      return;
    }
    setProtocol('naive');
    setTag('');
    setRemark('');
    setEnable(true);
    setExtraSettings({});
    setLink('');
    setHost('');
    setPort('');
    setUser('');
    setPass('');
    setLinkBaseline({ link: '', host: '', port: '', user: '', pass: '' });
  }, [open, initial]);

  async function parseLink() {
    try {
      const res = await sidecarOutboundsApi.parseLink(link);
      if (!res.success || !res.obj) {
        messageApi.error(res.msg || t('pages.xray.sidecarOutbound.parseFailed'));
        return;
      }
      const parsed = res.obj;
      const nextHost = parsed.settings.host;
      const nextPort = parsed.settings.port ? String(parsed.settings.port) : '';
      const nextUser = parsed.settings.user;
      const nextPass = parsed.settings.pass ?? '';
      setProtocol(parsed.protocol);
      setExtraSettings((prev) => ({
        ...prev,
        ...(parsed.settings as Record<string, unknown>),
      }));
      setHost(nextHost);
      setPort(nextPort);
      setUser(nextUser);
      setPass(nextPass);
      setLinkBaseline({
        link,
        host: nextHost,
        port: nextPort,
        user: nextUser,
        pass: nextPass,
      });
      messageApi.success(t('pages.xray.sidecarOutbound.parsed'));
    } catch (e) {
      messageApi.error((e as Error)?.message || t('pages.xray.sidecarOutbound.parseFailed'));
    }
  }

  async function save() {
    setSaving(true);
    try {
      const manualEdits =
        host !== linkBaseline.host ||
        port !== linkBaseline.port ||
        user !== linkBaseline.user ||
        pass !== linkBaseline.pass;
      const effectiveLink = manualEdits && link === linkBaseline.link ? '' : link;
      const settings = JSON.stringify({
        ...extraSettings,
        link: effectiveLink,
        host,
        port: Number(port) || 0,
        user,
        pass,
      });
      const payload = {
        protocol,
        tag,
        remark,
        enable,
        settings,
      };
      const res = initial
        ? await sidecarOutboundsApi.update({ ...initial, ...payload })
        : await sidecarOutboundsApi.add(payload);
      if (!res.success) {
        messageApi.error(res.msg || 'failed');
        return;
      }
      messageApi.success(t('pages.xray.sidecarOutbound.saved'));
      onSaved();
      onClose();
    } catch (e) {
      messageApi.error((e as Error)?.message || 'failed');
    } finally {
      setSaving(false);
    }
  }

  return (
    <Modal
      open={open}
      onCancel={onClose}
      title={initial ? t('pages.xray.sidecarOutbound.edit') : t('pages.xray.sidecarOutbound.add')}
      footer={[
        <Button key="cancel" onClick={onClose}>
          {t('cancel')}
        </Button>,
        <Button key="ok" type="primary" loading={saving} onClick={() => void save()}>
          {t('save')}
        </Button>,
      ]}
    >
      {holder}
      <Form layout="vertical">
        <Form.Item label={t('pages.xray.sidecarOutbound.protocol')}>
          <Select
            value={protocol}
            disabled={!!initial}
            onChange={(v) => setProtocol(v)}
            options={[
              { value: 'naive', label: t('pages.xray.sidecarOutbound.naive') },
              { value: 'mieru', label: t('pages.xray.sidecarOutbound.mieru') },
              { value: 'trusttunnel', label: t('pages.xray.sidecarOutbound.trusttunnel') },
            ]}
          />
        </Form.Item>
        <Form.Item label={t('pages.xray.sidecarOutbound.pasteLink')}>
          <Input.TextArea
            value={link}
            onChange={(e) => setLink(e.target.value)}
            rows={2}
            placeholder="naive+https://… / mierus://… / tt://…"
          />
          <Button style={{ marginTop: 8 }} onClick={() => void parseLink()}>
            {t('pages.xray.sidecarOutbound.parseAndFill')}
          </Button>
        </Form.Item>
        <Form.Item label={t('pages.xray.awgOutbound.tag')}>
          <Input value={tag} onChange={(e) => setTag(e.target.value)} placeholder="auto" />
        </Form.Item>
        <Form.Item label={t('pages.xray.awgOutbound.remark')}>
          <Input value={remark} onChange={(e) => setRemark(e.target.value)} />
        </Form.Item>
        <Form.Item label={t('pages.xray.awgOutbound.enable')}>
          <Switch checked={enable} onChange={setEnable} />
        </Form.Item>
        <Form.Item label="Host">
          <Input value={host} onChange={(e) => setHost(e.target.value)} />
        </Form.Item>
        <Form.Item label="Port">
          <Input value={port} onChange={(e) => setPort(e.target.value)} />
        </Form.Item>
        <Form.Item label="User">
          <Input value={user} onChange={(e) => setUser(e.target.value)} />
        </Form.Item>
        <Form.Item label="Password">
          <Input.Password value={pass} onChange={(e) => setPass(e.target.value)} />
        </Form.Item>
      </Form>
    </Modal>
  );
}

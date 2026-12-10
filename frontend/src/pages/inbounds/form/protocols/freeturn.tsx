// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import { useTranslation } from 'react-i18next';
import { Alert, Input, InputNumber, Select } from 'antd';
import { useWatch } from 'react-hook-form';

import { FormField } from '@/components/form/rhf';

export default function FreeTurnFields() {
  const { t } = useTranslation();
  const provider = useWatch({ name: 'settings.provider' }) as string | undefined;
  const mode = useWatch({ name: 'settings.mode' }) as string | undefined;
  const obfProfile = useWatch({ name: 'settings.obfProfile' }) as string | undefined;

  return (
    <>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message={t('pages.inbounds.form.freeTurnNote')}
        description={
          mode === 'udp'
            ? t('pages.inbounds.form.freeTurnUdpHint')
            : t('pages.inbounds.form.freeTurnTcpHint')
        }
      />
      <FormField
        name={['settings', 'mode']}
        label={t('pages.inbounds.form.freeTurnMode')}
        tooltip={t('pages.inbounds.form.freeTurnModeHint')}
        required
      >
        <Select
          options={[
            { value: 'tcp', label: t('pages.inbounds.form.freeTurnModeTcp') },
            { value: 'udp', label: t('pages.inbounds.form.freeTurnModeUdp') },
          ]}
        />
      </FormField>
      <FormField
        name={['settings', 'connect']}
        label={t('pages.inbounds.form.freeTurnConnect')}
        tooltip={t('pages.inbounds.form.freeTurnConnectHint')}
        required
      >
        <Input placeholder={mode === 'udp' ? '127.0.0.1:51820' : '127.0.0.1:10000'} />
      </FormField>
      <FormField
        name={['settings', 'provider']}
        label={t('pages.inbounds.form.freeTurnProvider')}
        tooltip={t('pages.inbounds.form.freeTurnProviderHint')}
        required
      >
        <Select
          options={[
            { value: 'vk', label: 'VK Calls' },
            { value: 'direct', label: t('pages.inbounds.form.freeTurnProviderDirect') },
          ]}
        />
      </FormField>
      {provider === 'vk' && (
        <FormField
          name={['settings', 'callLinks']}
          label={t('pages.inbounds.form.freeTurnCallLinks')}
          tooltip={t('pages.inbounds.form.freeTurnCallLinksHint')}
          required
        >
          <Input.TextArea rows={4} placeholder="user@example.com=https://vk.ru/call/join/…" />
        </FormField>
      )}
      <FormField
        name={['settings', 'obfProfile']}
        label={t('pages.inbounds.form.freeTurnObfProfile')}
      >
        <Select
          options={[
            { value: 'none', label: t('pages.inbounds.form.freeTurnObfNone') },
            { value: 'rtpopus', label: 'RTP Opus' },
            { value: 'rtpopus2', label: 'RTP Opus 2' },
            { value: 'rtpopus3', label: 'RTP Opus 3' },
          ]}
        />
      </FormField>
      {obfProfile !== 'none' && (
        <>
          <FormField
            name={['settings', 'obfKey']}
            label={t('pages.inbounds.form.freeTurnObfKey')}
            required
          >
            <Input.Password autoComplete="new-password" />
          </FormField>
          <FormField
            name={['settings', 'obfTimingMs']}
            label={t('pages.inbounds.form.freeTurnObfTimingMs')}
          >
            <InputNumber min={0} max={60000} step={1} style={{ width: '100%' }} />
          </FormField>
        </>
      )}
      <FormField
        name={['settings', 'clientListen']}
        label={t('pages.inbounds.form.freeTurnClientListen')}
        tooltip={t('pages.inbounds.form.freeTurnClientListenHint')}
        required
      >
        <Input placeholder="127.0.0.1:9000" />
      </FormField>
    </>
  );
}

// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import { useTranslation } from 'react-i18next';
import { Alert, Input, Select, Switch } from 'antd';
import { useWatch } from 'react-hook-form';

import { FormField } from '@/components/form/rhf';
import { useOutboundTags } from '@/api/queries/useOutboundTags';

export default function MrttFields() {
  const { t } = useTranslation();
  const routeThroughXray = useWatch({ name: 'settings.routeThroughXray' }) as boolean | undefined;
  const { data: outboundTags } = useOutboundTags();
  return (
    <>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message={t('pages.inbounds.form.mrttSingleNote')}
      />
      <FormField
        name={['settings', 'subHost']}
        label={t('pages.inbounds.form.mrttSubHost')}
        tooltip={t('pages.inbounds.form.mrttSubHostHint')}
      >
        <Input placeholder="203.0.113.10" />
      </FormField>
      <FormField
        name={['settings', 'dns']}
        label={t('pages.inbounds.form.mrttDns')}
        tooltip={t('pages.inbounds.form.mrttDnsHint')}
      >
        <Input placeholder="8.8.8.8" />
      </FormField>
      <FormField
        name={['settings', 'tunAddr']}
        label={t('pages.inbounds.form.mrttTunAddr')}
        tooltip={t('pages.inbounds.form.mrttTunAddrHint')}
      >
        <Input placeholder="10.66.68.1/24" />
      </FormField>
      <FormField
        name={['settings', 'routeThroughXray']}
        label={t('pages.inbounds.form.mrttRouteThroughXray')}
        tooltip={t('pages.inbounds.form.mrttRouteThroughXrayHint')}
        valueProp="checked"
      >
        <Switch />
      </FormField>
      {routeThroughXray && (
        <FormField
          name={['settings', 'outboundTag']}
          label={t('pages.inbounds.form.mrttRouteOutbound')}
          tooltip={t('pages.inbounds.form.mrttRouteOutboundHint')}
        >
          <Select
            showSearch
            optionFilterProp="label"
            options={[
              { value: '', label: t('pages.inbounds.form.mrttRouteOutboundPlaceholder') },
              ...(outboundTags || []).map((tag) => ({ value: tag, label: tag })),
            ]}
          />
        </FormField>
      )}
    </>
  );
}

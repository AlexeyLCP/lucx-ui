import { Fragment } from 'react';
import { useTranslation } from 'react-i18next';
import { Button, Tag } from 'antd';
import { CopyOutlined } from '@ant-design/icons';

import ConfigBlock from '@/components/clients/ConfigBlock';
import { isPostQuantumLink, wireguardConfigFromLink } from '@/lib/xray/inbound-link';
import { LinkTags, displaySubLinks } from '@/lib/xray/link-label';
import VpnConfBlock from './VpnConfBlock';
import SubQrButton from './SubQrButton';

interface SubConfigsTabProps {
  links: string[];
  linkRemarks?: string[];
  onCopy: (value: string, toast?: string) => void;
}

export default function SubConfigsTab({ links, linkRemarks = [], onCopy }: SubConfigsTabProps) {
  const { t } = useTranslation();

  return (
    <div className="sub-rows">
      <div className="sub-configs-bar">
        <Button
          icon={<CopyOutlined aria-hidden />}
          onClick={() => onCopy(links.join('\n'), t('subscription.copyAllConfigsCopied'))}
        >
          {t('subscription.copyAllConfigs')}
        </Button>
      </div>
      {displaySubLinks(links).map(({ link, parts }, idx) => {
        const rowTitle = parts?.remark || linkRemarks[idx] || `Link ${idx + 1}`;
        const isWireguardLink = link.startsWith('wireguard://') || link.startsWith('wg://');
        const isAmneziawgLink = link.startsWith('vpn://');
        return (
          <Fragment key={link}>
            <div className="sub-row">
              {parts ? <LinkTags parts={parts} /> : <Tag className="sub-row-tag">LINK</Tag>}
              <span className="sub-row-title" dir="auto" title={rowTitle}>
                {rowTitle}
              </span>
              <div className="sub-row-actions">
                <Button
                  icon={<CopyOutlined aria-hidden />}
                  onClick={() => onCopy(link)}
                  aria-label={t('copy')}
                  title={t('copy')}
                />
                {!isPostQuantumLink(link) && (
                  <SubQrButton value={link} label={rowTitle} onCopy={onCopy} />
                )}
              </div>
            </div>
            {isWireguardLink && (
              <ConfigBlock
                label={t('pages.clients.wireguardConfig')}
                text={wireguardConfigFromLink(link, rowTitle)}
                fileName={`${rowTitle || 'peer'}.conf`}
                qrRemark={rowTitle}
                tagColor="cyan"
              />
            )}
            {isAmneziawgLink && (
              <VpnConfBlock
                link={link}
                rowTitle={rowTitle}
                label={t('pages.clients.amneziaWgConfig')}
              />
            )}
          </Fragment>
        );
      })}
    </div>
  );
}

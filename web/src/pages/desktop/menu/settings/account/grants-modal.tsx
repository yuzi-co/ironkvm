import { useEffect, useState } from 'react';
import { Alert, Button, Checkbox, Modal, Spin, Tooltip } from 'antd';
import { useTranslation } from 'react-i18next';

import * as api from '@/api/auth.ts';
import { describeFailure } from '@/lib/feedback.ts';
import { grantSections, impliedGrants, type GrantInfo } from '@/lib/grants.ts';

// The names of the grants. Those the settings pages already name are named as
// they are there.
const labels: Record<string, string> = {
  'console.control': 'settings.account.permissions.consoleControl',
  power: 'settings.account.permissions.power',
  'medium.attach': 'settings.account.permissions.mediumAttach',
  'library.read': 'settings.account.permissions.libraryRead',
  'library.write': 'settings.account.permissions.libraryWrite',
  terminal: 'settings.account.permissions.terminal',
  device: 'settings.account.permissions.device',
  reboot: 'settings.device.reboot',
  network: 'settings.account.permissions.network',
  update: 'settings.account.permissions.update',
  mcp: 'settings.account.permissions.mcp',
  ai: 'settings.account.permissions.ai'
};
const plainLabels: Record<string, string> = { ssh: 'SSH', vpn: 'VPN' };

const groupLabels: Record<string, string> = {
  console: 'settings.account.permissions.groupConsole',
  target: 'settings.account.permissions.groupTarget',
  library: 'settings.account.permissions.groupLibrary',
  host: 'settings.account.permissions.groupHost',
  services: 'settings.account.permissions.groupServices'
};

type GrantsModalProps = {
  user: api.User;
  onClose: () => void;
  onSaved: () => void;
};

// GrantsModal chooses what an account with the user role may do. The caller
// mounts it for one account at a time.
export const GrantsModal = ({ user, onClose, onSaved }: GrantsModalProps) => {
  const { t } = useTranslation();
  const [catalog, setCatalog] = useState<GrantInfo[] | null>(null);
  const [chosen, setChosen] = useState<string[]>(user.grants ?? []);
  const [isSaving, setIsSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    api
      .getGrants()
      .then((rsp) => {
        if (rsp.code !== 0) throw rsp;
        setCatalog(Array.isArray(rsp.data?.grants) ? rsp.data.grants : []);
      })
      .catch((err) => setError(describeFailure(err, t('settings.account.users.loadFailed'))));
  }, [t]);

  const label = (id: string) => plainLabels[id] ?? t(labels[id] ?? id);
  const implied = impliedGrants(catalog ?? [], chosen);
  const fullControl = (catalog ?? [])
    .filter((info) => info.fullControl && chosen.includes(info.id))
    .map((info) => label(info.id));

  function impliedBy(id: string) {
    const by = (catalog ?? []).filter(
      (info) => chosen.includes(info.id) && info.implies?.includes(id)
    );
    return t('settings.account.permissions.impliedBy', {
      name: by.map((info) => label(info.id)).join(', ')
    });
  }

  function toggle(id: string, on: boolean) {
    setChosen((prev) => (on ? [...prev, id] : prev.filter((grant) => grant !== id)));
  }

  async function save() {
    setIsSaving(true);
    setError('');
    try {
      const rsp = await api.updateUser(user.username, { grants: chosen });
      if (rsp.code !== 0) throw rsp;
      onSaved();
    } catch (err) {
      setError(describeFailure(err, t('settings.account.users.saveFailed')));
      setIsSaving(false);
    }
  }

  return (
    <Modal
      title={`${t('settings.account.permissions.title')}: ${user.username}`}
      open
      footer={null}
      onCancel={onClose}
    >
      {!catalog && !error && <Spin />}

      <div className="flex flex-col space-y-4">
        {grantSections(catalog ?? []).map((section) => (
          <div key={section.group} className="flex flex-col space-y-1">
            <span className="text-xs text-neutral-500">
              {t(groupLabels[section.group] ?? section.group)}
            </span>
            {section.grants.map((info) => {
              const isImplied = implied.includes(info.id);
              return (
                <Tooltip key={info.id} title={isImplied ? impliedBy(info.id) : ''}>
                  <Checkbox
                    checked={isImplied || chosen.includes(info.id)}
                    disabled={isImplied || isSaving}
                    onChange={(e) => toggle(info.id, e.target.checked)}
                  >
                    {label(info.id)}
                  </Checkbox>
                </Tooltip>
              );
            })}
          </div>
        ))}

        {fullControl.length > 0 && (
          <Alert
            type="warning"
            showIcon
            message={`${t('settings.account.permissions.fullControlWarning')} ${fullControl.join(', ')}`}
          />
        )}
        {error && <Alert type="error" showIcon message={error} />}

        {catalog && (
          <Button type="primary" loading={isSaving} onClick={save}>
            {t('settings.account.permissions.save')}
          </Button>
        )}
      </div>
    </Modal>
  );
};

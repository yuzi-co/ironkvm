import { Divider } from 'antd';
import { useTranslation } from 'react-i18next';

import { useCan } from '@/hooks/useCan.ts';

import { LeaderKey } from '../../keyboard/leader-key.tsx';
import { MenuAction } from '../components/menu-action.tsx';
import { PageHeader } from '../components/rows.tsx';
import { SectionHeader } from '../components/section.tsx';
import { HostLayout } from './host-layout.tsx';
import { KeyboardLedStatusSetting } from './keyboard-led-status.tsx';
import { Language } from './language.tsx';
import { MenuIcons } from './menu-icons.tsx';
import { MenuMode } from './menu-mode.tsx';
import { WebTitle } from './web-title.tsx';

// Most of this page is stored in the browser, and only the web title, the
// host keyboard layout and the leader key on the device. The two sections say
// which is which, so nobody expects a language change to follow them to
// another machine, or a title change to stay local.
export const Preferences = () => {
  const { t } = useTranslation();
  const can = useCan();
  const canSetUp = can('device');

  return (
    <>
      <PageHeader title={t('settings.preferences.title')} />

      <SectionHeader
        title={t('settings.appearance.thisBrowser')}
        description={t('settings.appearance.thisBrowserDesc')}
      />
      <Language />

      <SectionHeader title={t('settings.appearance.menuBar.title')} className="mt-8" />
      <MenuMode />
      <KeyboardLedStatusSetting />
      <MenuIcons />

      {canSetUp && (
        <>
          <Divider className="opacity-50" style={{ margin: '32px 0' }} />

          <SectionHeader
            title={t('settings.appearance.deviceWide')}
            description={t('settings.appearance.deviceWideDesc')}
          />
          <WebTitle />
          <HostLayout />
          {/* The key is read with console control; without it, saving would
              overwrite a value this page never saw. */}
          {can('console.control') && (
            <div className="mt-8">
              <MenuAction description={t('keyboard.leaderKey.desc')}>
                <LeaderKey />
              </MenuAction>
            </div>
          )}
        </>
      )}
    </>
  );
};

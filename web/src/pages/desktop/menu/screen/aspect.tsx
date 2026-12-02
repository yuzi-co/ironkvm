import { Tooltip } from 'antd';
import { CircleHelpIcon, ProportionsIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { OptionMenu } from '@/components/option-menu.tsx';

import { applyScreenSetting } from './update.ts';

// The values the server stores: keep the source's aspect ratio, or stretch it
// to the selected resolution.
export const aspectKeep = 0;
export const aspectStretch = 1;

type AspectProps = {
  aspect: number;
  setAspect: (aspect: number) => void;
};

// Aspect decides how a host screen whose shape differs from the selected
// resolution is sent. Keep sends it in its own shape at the selected height
// (1920x1200 at 1080 lines is 1728x1080); the picture, the mouse and the input
// region follow the stream's own size, so nothing else in the page changes.
export const Aspect = ({ aspect, setAspect }: AspectProps) => {
  const { t } = useTranslation();

  const items = [
    { value: aspectKeep, label: t('screen.aspectKeep') },
    { value: aspectStretch, label: t('screen.aspectStretch') }
  ];

  async function update(value: number) {
    if (value === aspect) return;

    if (!(await applyScreenSetting('aspect', value, t))) return;

    setAspect(value);
  }

  return (
    <OptionMenu
      icon={<ProportionsIcon size={18} />}
      label={t('screen.aspect')}
      extra={
        <Tooltip
          title={t('screen.aspectTips')}
          placement="right"
          overlayInnerStyle={{ width: '300px' }}
        >
          <CircleHelpIcon className="text-neutral-500" size={14} />
        </Tooltip>
      }
      options={items}
      value={aspect}
      onSelect={update}
    />
  );
};

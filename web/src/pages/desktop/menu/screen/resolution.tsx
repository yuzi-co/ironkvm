import { Tooltip } from 'antd';
import { useAtom } from 'jotai';
import { CircleHelpIcon, RatioIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { Resolution as TypeResolution } from '@/types';
import { resolutionAtom } from '@/jotai/screen.ts';
import { OptionMenu } from '@/components/option-menu.tsx';

import { applyScreenSetting } from './update.ts';

const resolutions: TypeResolution[] = [
  { width: 0, height: 0 },
  { width: 1920, height: 1080 },
  { width: 1280, height: 720 },
  { width: 800, height: 600 },
  { width: 640, height: 480 }
];

export const Resolution = () => {
  const { t } = useTranslation();
  const [resolution, setResolution] = useAtom(resolutionAtom);

  async function update(height: number) {
    const item = resolutions.find((res) => res.height === height);
    if (!item || !(await applyScreenSetting('resolution', item.height, t))) return;

    setResolution(item);
  }

  return (
    <OptionMenu
      icon={<RatioIcon size={18} />}
      label={t('screen.resolution')}
      options={resolutions.map((res) => ({
        value: res.height,
        label:
          res.height === 0 ? (
            <div className="flex items-center justify-between space-x-2">
              <span>{t('screen.auto')}</span>
              <Tooltip
                title={t('screen.autoTips')}
                placement="right"
                overlayInnerStyle={{ width: '300px' }}
              >
                <CircleHelpIcon className="text-neutral-500" size={14} />
              </Tooltip>
            </div>
          ) : (
            <>
              <span>{res.width}</span>
              <span className="px-1">x</span>
              <span>{res.height}</span>
            </>
          )
      }))}
      value={resolution?.height}
      onSelect={update}
    />
  );
};

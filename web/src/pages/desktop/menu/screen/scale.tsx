import { ReactElement } from 'react';
import { useAtom } from 'jotai';
import { PercentIcon, ScalingIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import * as storage from '@/lib/localstorage.ts';
import { videoScaleAtom } from '@/jotai/screen.ts';
import { OptionMenu } from '@/components/option-menu.tsx';

const ScaleList = [
  { label: '200', value: 2 },
  { label: '150', value: 1.5 },
  { label: '100', value: 1 },
  { label: '75', value: 0.75 },
  { label: '50', value: 0.5 }
];

export const Scale = (): ReactElement => {
  const { t } = useTranslation();

  const [videoScale, setVideoScale] = useAtom(videoScaleAtom);

  async function update(scale: number): Promise<void> {
    setVideoScale(scale);
    storage.setVideoScale(scale);
  }

  return (
    <OptionMenu
      icon={<ScalingIcon size={18} />}
      label={t('screen.scale')}
      options={ScaleList.map((scale) => ({
        value: scale.value,
        label: (
          <div className="flex items-center space-x-0.5">
            <span>{scale.label}</span>
            <PercentIcon size={12} />
          </div>
        )
      }))}
      value={videoScale}
      onSelect={update}
    />
  );
};

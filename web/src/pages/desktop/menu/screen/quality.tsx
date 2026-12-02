import { useAtomValue } from 'jotai';
import { SquareActivityIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { videoModeAtom } from '@/jotai/screen.ts';
import { OptionMenu } from '@/components/option-menu.tsx';

import { getQualityMap } from './constants.ts';
import { applyScreenSetting } from './update.ts';

type QualityProps = {
  quality: number;
  setQuality: (quality: number) => void;
};

export const Quality = ({ quality, setQuality }: QualityProps) => {
  const { t } = useTranslation();
  const videoMode = useAtomValue(videoModeAtom);

  const qualityList = [
    { value: 1, label: t('screen.qualityLossless') },
    { value: 2, label: t('screen.qualityHigh') },
    { value: 3, label: t('screen.qualityMedium') },
    { value: 4, label: t('screen.qualityLow') }
  ];

  async function update(key: number) {
    const qualityMap = getQualityMap(videoMode);
    const value = qualityMap?.get(key);
    if (value === undefined) {
      return;
    }

    if (!(await applyScreenSetting('quality', value, t))) return;

    setQuality(key);
  }

  return (
    <OptionMenu
      icon={<SquareActivityIcon size={18} />}
      label={t('screen.quality')}
      options={qualityList}
      value={quality}
      onSelect={update}
    />
  );
};

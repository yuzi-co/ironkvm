import { useRef, useState } from 'react';
import { Button, InputNumber } from 'antd';
import { CheckIcon, ScanBarcodeIcon, XIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { OptionCheck, OptionMenu } from '@/components/option-menu.tsx';

import { applyScreenSetting } from './update.ts';

const fpsList = [
  { value: 60, label: '60Hz' },
  { value: 30, label: '30Hz' },
  { value: 24, label: '24Hz' }
];

const defaultFps = [60, 30, 24];

type FpsProps = {
  fps: number;
  setFps: (fps: number) => void;
};

export const Fps = ({ fps, setFps }: FpsProps) => {
  const { t } = useTranslation();
  const [isCustomize, setIsCustomize] = useState(false);
  const customizeRef = useRef(0);

  function showCustomize() {
    customizeRef.current = fps;
    setIsCustomize(true);
  }

  function onChange(value: any) {
    const num = Number(value);
    if (num > 0 && num <= 60) {
      customizeRef.current = num;
    }
  }

  async function update(value: number) {
    if (isCustomize && customizeRef.current === fps) {
      setIsCustomize(false);
      return;
    }

    if (!(await applyScreenSetting('fps', value, t))) return;

    setFps(value);
    if (isCustomize) {
      setIsCustomize(false);
    }
  }

  return (
    <OptionMenu
      icon={<ScanBarcodeIcon size={18} />}
      label={t('screen.fps')}
      options={fpsList}
      value={fps}
      onSelect={update}
    >
      {/* customize fps */}
      <button
        type="button"
        className="flex w-full cursor-pointer items-center rounded p-0 py-1.5 pr-5 pl-1 text-left select-none hover:bg-neutral-700/70"
        onClick={showCustomize}
      >
        <OptionCheck checked={!defaultFps.includes(fps)} />
        <span>{t('screen.customizeFps')}</span>
        {!defaultFps.includes(fps) && <span className="text-xs">{`(${fps}Hz)`}</span>}
      </button>

      {isCustomize && (
        <div className="flex w-[140px] items-center space-x-1 py-1">
          <InputNumber<number> defaultValue={fps} min={1} max={60} onChange={onChange} />
          <Button
            size="small"
            aria-label={t('common.save')}
            icon={<CheckIcon size={15} />}
            onClick={() => update(customizeRef.current)}
          />
          <Button
            size="small"
            aria-label={t('common.cancel')}
            icon={<XIcon size={15} />}
            onClick={() => setIsCustomize(false)}
          />
        </div>
      )}
    </OptionMenu>
  );
};

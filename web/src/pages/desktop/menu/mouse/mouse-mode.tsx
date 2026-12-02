import { useAtom } from 'jotai';
import { SquareDashedMousePointerIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { applyMouseMode } from '@/lib/mouse-mode.ts';
import { mouseModeAtom } from '@/jotai/mouse.ts';
import { useTouchAvailable } from '@/hooks/useTouchAvailable.ts';
import { OptionMenu } from '@/components/option-menu.tsx';

export const MouseMode = () => {
  const { t } = useTranslation();

  const [mouseMode, setMouseMode] = useAtom(mouseModeAtom);
  const touchAvailable = useTouchAvailable();

  const mouseModes = [
    { label: t('mouse.absolute'), value: 'absolute' },
    { label: t('mouse.relative'), value: 'relative' }
  ];
  // Touch is offered only when the gadget declares the touch screen, which
  // takes /boot/usb.touch on the device.
  if (touchAvailable) {
    mouseModes.push({ label: t('mouse.touch'), value: 'touch' });
  }

  function shortName() {
    if (mouseMode === 'relative') return t('mouse.relativeShort');
    if (mouseMode === 'touch' && touchAvailable) return t('mouse.touchShort');
    return t('mouse.absoluteShort');
  }

  function updateMouseMode(mode: string) {
    applyMouseMode(mode, setMouseMode);
  }

  return (
    <OptionMenu
      icon={<SquareDashedMousePointerIcon size={18} />}
      label={t('mouse.mode')}
      // The mode is kept in the browser, so a relative mode chosen once
      // outlives the reason for it. Showing it here keeps that visible.
      extra={<span className="ml-auto pl-3 text-xs text-neutral-500">{shortName()}</span>}
      options={mouseModes}
      value={mouseMode}
      onSelect={updateMouseMode}
    />
  );
};

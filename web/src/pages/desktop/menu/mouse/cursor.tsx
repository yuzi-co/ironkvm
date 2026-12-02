import { useAtom } from 'jotai';
import { EyeOffIcon, HandIcon, MousePointerIcon, PlusIcon, TextCursorIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import * as ls from '@/lib/localstorage.ts';
import { mouseStyleAtom } from '@/jotai/mouse.ts';
import { OptionMenu } from '@/components/option-menu.tsx';

export const Cursor = () => {
  const { t } = useTranslation();

  const [mouseStyle, setMouseStyle] = useAtom(mouseStyleAtom);

  const mouseStyles = [
    { name: t('mouse.default'), icon: <MousePointerIcon size={14} />, value: 'cursor-default' },
    { name: t('mouse.grab'), icon: <HandIcon size={14} />, value: 'cursor-grab' },
    { name: t('mouse.cell'), icon: <PlusIcon size={14} />, value: 'cursor-cell' },
    { name: t('mouse.text'), icon: <TextCursorIcon size={14} />, value: 'cursor-text' },
    { name: t('mouse.hide'), icon: <EyeOffIcon size={14} />, value: 'cursor-none' }
  ];

  function updateMouseStyle(style: string) {
    setMouseStyle(style);
    ls.setMouseStyle(style);
  }

  return (
    <OptionMenu
      icon={<MousePointerIcon size={18} />}
      label={t('mouse.cursor')}
      options={mouseStyles.map((style) => ({
        value: style.value,
        label: (
          <>
            <div className="flex h-[14px] w-[20px] items-end">{style.icon}</div>
            <span>{style.name}</span>
          </>
        )
      }))}
      value={mouseStyle}
      onSelect={updateMouseStyle}
    />
  );
};

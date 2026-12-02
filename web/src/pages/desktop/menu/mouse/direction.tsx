import { useAtom } from 'jotai';
import { ArrowDownUpIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import * as storage from '@/lib/localstorage.ts';
import { scrollDirectionAtom } from '@/jotai/mouse.ts';
import { OptionMenu } from '@/components/option-menu.tsx';

export const Direction = () => {
  const { t } = useTranslation();

  const [scrollDirection, setScrollDirection] = useAtom(scrollDirectionAtom);

  const directions = [
    { value: -1, label: t('mouse.scrollUp') },
    { value: 1, label: t('mouse.scrollDown') }
  ];

  function update(value: number): void {
    setScrollDirection(value);
    storage.setMouseScrollDirection(value);
  }

  return (
    <OptionMenu
      icon={<ArrowDownUpIcon size={18} />}
      label={t('mouse.direction')}
      options={directions}
      value={scrollDirection}
      onSelect={update}
    />
  );
};

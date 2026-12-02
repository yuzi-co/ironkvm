import { SquareKanbanIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { OptionMenu } from '@/components/option-menu.tsx';

import { applyScreenSetting } from './update.ts';

type GopProps = {
  gop: number;
  setGop: (gop: number) => void;
};

const gopList = [
  { value: 10, label: '10' },
  { value: 30, label: '30' },
  { value: 50, label: '50' },
  { value: 100, label: '100' }
];

export const Gop = ({ gop, setGop }: GopProps) => {
  const { t } = useTranslation();

  async function update(value: number) {
    if (value === gop) return;

    if (!(await applyScreenSetting('gop', value, t))) return;

    setGop(value);
  }

  return (
    <OptionMenu
      icon={<SquareKanbanIcon size={18} />}
      label="GOP"
      options={gopList}
      value={gop}
      onSelect={update}
    />
  );
};

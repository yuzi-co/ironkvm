import type { ReactNode } from 'react';
import { Popover } from 'antd';
import clsx from 'clsx';
import { CheckIcon } from 'lucide-react';

type Option<T> = {
  value: T;
  label: ReactNode;
  disabled?: boolean;
  title?: string;
};

type OptionMenuProps<T> = {
  icon: ReactNode;
  label: string;
  // Beside the label, such as the choice in force.
  extra?: ReactNode;
  options: Option<T>[];
  value: T | undefined;
  onSelect: (value: T) => void;
  // Above and below the options.
  before?: ReactNode;
  children?: ReactNode;
};

// OptionMenu is a row of the Screen and Mouse menus that opens the list of its
// choices to the side, the one in force marked.
export function OptionMenu<T extends string | number>({
  icon,
  label,
  extra,
  options,
  value,
  onSelect,
  before,
  children
}: OptionMenuProps<T>) {
  const content = (
    <>
      {before}
      {options.map((option) => (
        <button
          type="button"
          key={option.value}
          aria-disabled={option.disabled}
          title={option.title}
          className={clsx(
            optionClassName,
            option.disabled ? 'opacity-40' : 'cursor-pointer hover:bg-neutral-700/70'
          )}
          onClick={() => !option.disabled && onSelect(option.value)}
        >
          <OptionCheck checked={option.value === value} />
          {option.label}
        </button>
      ))}
      {children}
    </>
  );

  return (
    <Popover content={content} placement="rightTop" arrow={false} align={{ offset: [14, 0] }}>
      <div className="flex h-[30px] cursor-pointer items-center space-x-2 rounded px-3 text-neutral-300 hover:bg-neutral-700/70">
        {icon}
        <span className="text-sm select-none">{label}</span>
        {extra}
      </div>
    </Popover>
  );
}

const optionClassName =
  'flex w-full items-center rounded p-0 py-1.5 pr-5 pl-1 text-left select-none';

// OptionCheck is the blue check in front of the choice in force.
export const OptionCheck = ({ checked }: { checked: boolean }) => (
  <div className="flex h-[14px] w-[20px] items-end text-blue-500">
    {checked && <CheckIcon size={14} />}
  </div>
);

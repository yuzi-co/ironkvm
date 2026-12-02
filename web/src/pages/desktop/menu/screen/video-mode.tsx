import { Tooltip } from 'antd';
import { useAtomValue } from 'jotai';
import { TvMinimalPlayIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { setVideoMode as setCookie } from '@/lib/localstorage.ts';
import { videoModeLabel } from '@/lib/stream-codec.ts';
import { screenSettingsAtom, videoModeAtom } from '@/jotai/screen.ts';
import { OptionMenu } from '@/components/option-menu.tsx';

// The two H.264 paths carry whichever codec the encoder runs, so their labels
// name that codec (#84). The keys stay as they are: they are stored per viewer.
const videoModes = ['direct', 'h264', 'mjpeg'];

// Neither fact changes while the page is open, so both are read once rather
// than in an effect that renders the component a second time.
const isDirectSupported = window.location.protocol === 'https:' && !!window.VideoDecoder;

export const VideoMode = () => {
  const { t } = useTranslation();
  const videoMode = useAtomValue(videoModeAtom);
  const codec = useAtomValue(screenSettingsAtom)?.codec;

  function update(mode: string) {
    if (mode === videoMode) return;

    setCookie(mode);

    // reload after changing video mode
    setTimeout(() => {
      window.location.reload();
    }, 500);
  }

  return (
    <OptionMenu
      icon={<TvMinimalPlayIcon size={18} />}
      label={t('screen.video')}
      options={videoModes
        .filter((mode) => isDirectSupported || mode !== 'direct')
        .map((mode) => ({ value: mode, label: <span>{videoModeLabel(mode, codec)}</span> }))}
      value={videoMode}
      onSelect={update}
      before={
        !isDirectSupported && (
          <Tooltip
            title={t('screen.videoDirectTips')}
            placement="right"
            styles={{ root: { maxWidth: '270px' } }}
          >
            <div className="flex cursor-not-allowed items-center rounded py-1.5 pr-5 pl-1 text-neutral-500 select-none hover:bg-neutral-700/70">
              <div className="flex h-[14px] w-[20px] items-end text-blue-500"></div>
              <span>{videoModeLabel('direct', codec)}</span>
            </div>
          </Tooltip>
        )
      }
    />
  );
};

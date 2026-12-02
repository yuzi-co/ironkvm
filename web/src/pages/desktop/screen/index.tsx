import { lazy, Suspense } from 'react';
import { useAtomValue } from 'jotai';

import { videoModeAtom } from '@/jotai/screen.ts';

import { players } from './players.ts';

const Mjpeg = lazy(() => players.mjpeg().then((m) => ({ default: m.Mjpeg })));
const H264Direct = lazy(() => players.direct().then((m) => ({ default: m.H264Direct })));
const H264Webrtc = lazy(() => players.h264().then((m) => ({ default: m.H264Webrtc })));

export const Screen = () => {
  const videoMode = useAtomValue(videoModeAtom);

  return (
    <Suspense fallback={null}>
      {videoMode === 'mjpeg' && <Mjpeg />}
      {videoMode === 'direct' && <H264Direct />}
      {videoMode === 'h264' && <H264Webrtc />}
    </Suspense>
  );
};

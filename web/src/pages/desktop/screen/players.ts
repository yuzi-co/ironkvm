// A browser plays one of the three, so only that one is fetched.
export const players = {
  mjpeg: () => import('./mjpeg.tsx'),
  direct: () => import('./h264-direct.tsx'),
  h264: () => import('./h264-webrtc.tsx')
};

// preloadPlayer starts fetching the player of a video mode, ahead of the
// checks the stream waits for. A failed fetch is left for lazy() to retry and
// report.
export function preloadPlayer(videoMode: string) {
  players[videoMode as keyof typeof players]?.().catch(() => {});
}

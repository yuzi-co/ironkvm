import { http } from '@/lib/http.ts';

// The WHEP endpoint's switch and state (ironkvm-dist#145). Path is where a
// player POSTs its offer.
export type WhepSettings = {
  enabled: boolean;
  path: string;
  sessions: number;
  maxSessions: number;
};

export function getWhepSettings() {
  return http.get<WhepSettings>('/api/stream/whep');
}

export function setWhepSettings(enabled: boolean) {
  return http.post<WhepSettings>('/api/stream/whep', { enabled });
}

// Keys that have no usage on the HID keyboard page. The browser reports them
// as KeyboardEvent codes like any other key, but the host only understands
// them from the Consumer or System Control page, which the gadget sends as
// reports of their own (server/service/hid/extended_keys.go). Sent on the
// keyboard page instead, as 0xe8 to 0xfb, they are reserved usages: Linux
// guesses at some of them, other hosts ignore them all.
//
// Consumer usages from HID Usage Tables section 15, System Control from
// section 4.
export type ExtendedKey = { page: 'consumer' | 'system'; usage: number };

export const ExtendedKeyMap: Record<string, ExtendedKey> = {
  BrowserSearch: { page: 'consumer', usage: 0x221 },
  BrowserHome: { page: 'consumer', usage: 0x223 },
  BrowserBack: { page: 'consumer', usage: 0x224 },
  BrowserForward: { page: 'consumer', usage: 0x225 },
  BrowserStop: { page: 'consumer', usage: 0x226 },
  BrowserRefresh: { page: 'consumer', usage: 0x227 },
  BrowserFavorites: { page: 'consumer', usage: 0x22a },

  MediaPlayPause: { page: 'consumer', usage: 0xcd },
  MediaStop: { page: 'consumer', usage: 0xb7 },
  MediaTrackPrevious: { page: 'consumer', usage: 0xb6 },
  MediaTrackNext: { page: 'consumer', usage: 0xb5 },
  MediaRewind: { page: 'consumer', usage: 0xb4 },
  MediaFastForward: { page: 'consumer', usage: 0xb3 },
  Eject: { page: 'consumer', usage: 0xb8 },
  // AL Consumer Control Configuration: the media player.
  MediaSelect: { page: 'consumer', usage: 0x183 },

  LaunchMail: { page: 'consumer', usage: 0x18a },
  // LaunchApp1 is "My Computer" and LaunchApp2 the calculator on Windows
  // keyboards: AL Local Machine Browser and AL Calculator.
  LaunchApp1: { page: 'consumer', usage: 0x194 },
  LaunchApp2: { page: 'consumer', usage: 0x192 },

  Sleep: { page: 'system', usage: 0x82 },
  WakeUp: { page: 'system', usage: 0x83 },
  Wake: { page: 'system', usage: 0x83 }
};

export function getExtendedKey(code: string): ExtendedKey | undefined {
  return Object.prototype.hasOwnProperty.call(ExtendedKeyMap, code)
    ? ExtendedKeyMap[code]
    : undefined;
}

// URL policy for the agent's Markdown. The agent's text can be steered by
// whatever is on the host's screen, so the chat never loads anything on its
// own: images are shown as links, and only http(s) targets are kept.

// safeUrl returns the URL when it is an absolute http or https URL, and an
// empty string otherwise.
export function safeUrl(url: string | undefined | null): string {
  if (!url) {
    return '';
  }
  try {
    const parsed = new URL(url.trim());
    if (parsed.protocol === 'http:' || parsed.protocol === 'https:') {
      return parsed.href;
    }
  } catch {
    // Relative or malformed: nothing a chat message needs to point at.
  }
  return '';
}

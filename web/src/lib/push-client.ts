import { hasFeature } from '@/lib/server-contract.ts';
import { StatePush, type PushedState } from '@/lib/state-push.ts';
import { browserPollEnv, pollWhileVisible } from '@/lib/visible-poll.ts';
import { client } from '@/lib/websocket.ts';
import { loadServerContract } from '@/hooks/useServerFeature.ts';

const statePush = new StatePush({
  ...browserPollEnv,
  send: (data) => client.send(data),
  on: (type, cb) =>
    client.on(type, (message) => {
      const { data } = JSON.parse(message.data as string) as { data: string };
      cb(JSON.parse(data));
    }),
  onConnection: (cb) => client.onStatus((status) => cb(status.connected)),
  whenSupported: (cb) => {
    void loadServerContract().then((contract) => {
      if (hasFeature(contract, 'state-push')) cb();
    });
  }
});

// pollUnlessPushed calls accept with each push of a state, and polls with read
// as pollWhileVisible does while the server does not push it. It returns a
// function that stops both.
export function pollUnlessPushed(
  state: PushedState,
  accept: (data: unknown) => void,
  read: () => void,
  ms: number
) {
  const watch = statePush.watch(state, accept);
  const stopPoll = pollWhileVisible(() => {
    if (!watch.isLive()) read();
  }, ms);
  return () => {
    watch.stop();
    stopPoll();
  };
}

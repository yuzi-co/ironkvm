import { Divider } from 'antd';

import { PageHeader } from '../components/rows.tsx';
import { Tls as HttpsSwitch } from '../network/tls.tsx';
import { Certificate } from './certificate.tsx';

type TlsProps = {
  setIsLocked: (isLocked: boolean) => void;
};

// HTTPS has its own page under Access, next to the logins it protects. The
// switch restarts the server, so it locks the modal while it waits.
export const Tls = ({ setIsLocked }: TlsProps) => (
  <>
    <PageHeader title="TLS" />

    <HttpsSwitch setIsLocked={setIsLocked} />
    <Divider className="opacity-50" />

    <Certificate />
  </>
);

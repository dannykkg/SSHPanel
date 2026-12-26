import app from './app';
import store from './store';
import vault from './vault';
import sshpool from './sshpool';
import services from './services';
import dbclient from './dbclient';
import agentvault from './agentvault';
import relay from './relay';
import localmon from './localmon';
import netdial from './netdial';
import biometric from './biometric';

const errors: Record<string, string> = {
  ...app,
  ...store,
  ...vault,
  ...sshpool,
  ...services,
  ...dbclient,
  ...agentvault,
  ...relay,
  ...localmon,
  ...netdial,
  ...biometric,
};

export default errors;

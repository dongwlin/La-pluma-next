import { getDeviceLogDir, getDeviceStateDir, normalizeDeviceKey } from '../config/deviceScope.ts';
import { resolveConnection } from './connectionService.ts';

const UNKNOWN_DEVICE_KEY = 'unknown-device';

export interface MaaDeviceScope {
  profileId: string;
  address: string;
  deviceKey: string;
  stateDir: string;
  logDir: string;
}

/** 账户配置到设备作用域的解析；调用方不得自行从地址推导目录。 */
export async function resolveDeviceScope(profileId: string): Promise<MaaDeviceScope> {
  const connection = await resolveConnection(profileId);
  const deviceKey = normalizeDeviceKey(connection.address) ?? UNKNOWN_DEVICE_KEY;
  return {
    profileId,
    address: connection.address,
    deviceKey,
    stateDir: getDeviceStateDir(deviceKey),
    logDir: getDeviceLogDir(deviceKey)
  };
}

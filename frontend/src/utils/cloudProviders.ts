// Cloud provider tags a host can carry. Keys match the provider IDs used by the
// cloud asset module so that tags can later be filled automatically.
import { t } from '../i18n';

export interface CloudProviderMeta {
  key: string;
  label: string;
}

export const CLOUD_PROVIDERS: CloudProviderMeta[] = [
  { key: 'aliyun', get label() { return t('components.cloud.aliyun'); } },
  { key: 'tencent', get label() { return t('components.cloud.tencent'); } },
  { key: 'huawei', get label() { return t('components.cloud.huawei'); } },
  { key: 'volcengine', get label() { return t('components.cloud.volcengine'); } },
  { key: 'baidu', get label() { return t('components.cloud.baidu'); } },
  { key: 'jdcloud', get label() { return t('components.cloud.jdcloud'); } },
  { key: 'ksyun', get label() { return t('components.cloud.ksyun'); } },
  { key: 'ucloud', label: 'UCloud' },
  { key: 'rainyun', get label() { return t('components.cloud.rainyun'); } },
  { key: 'aws', label: 'AWS' },
  { key: 'gcp', label: 'Google Cloud' },
  { key: 'azure', label: 'Azure' },
  { key: 'oci', label: 'Oracle Cloud' },
  { key: 'digitalocean', label: 'DigitalOcean' },
  { key: 'vultr', label: 'Vultr' },
  { key: 'linode', label: 'Linode' },
  { key: 'hetzner', label: 'Hetzner' },
  { key: 'ovh', label: 'OVHcloud' },
  { key: 'scaleway', label: 'Scaleway' },
  { key: 'upcloud', label: 'UpCloud' },
  { key: 'other', get label() { return t('components.cloud.other'); } },
];

export const cloudProviderLabel = (key?: string): string =>
  key ? CLOUD_PROVIDERS.find((p) => p.key === key)?.label || key : '';

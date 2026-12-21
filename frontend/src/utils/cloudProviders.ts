// Cloud provider tags a host can carry. Keys match the provider IDs used by the
// cloud asset module so that tags can later be filled automatically.
export interface CloudProviderMeta {
  key: string;
  label: string;
}

export const CLOUD_PROVIDERS: CloudProviderMeta[] = [
  { key: 'aliyun', label: '阿里云' },
  { key: 'tencent', label: '腾讯云' },
  { key: 'huawei', label: '华为云' },
  { key: 'volcengine', label: '火山引擎' },
  { key: 'baidu', label: '百度智能云' },
  { key: 'jdcloud', label: '京东云' },
  { key: 'ksyun', label: '金山云' },
  { key: 'ucloud', label: 'UCloud' },
  { key: 'rainyun', label: '雨云' },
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
  { key: 'other', label: '其他' },
];

const LABELS = new Map(CLOUD_PROVIDERS.map((p) => [p.key, p.label]));

export const cloudProviderLabel = (key?: string): string =>
  key ? LABELS.get(key) || key : '';

import type { Dict } from './zh';

const en: Dict = {
  htmlLang: 'en',
  langName: 'English',
  meta: {
    title: 'SSHPanel — Your servers, organized by what they run',
    description:
      'A visual workbench for your servers. Nothing to install, just plain SSH. A local encrypted Vault keeps your passwords and keys, and AI agents connect securely without ever seeing them. For macOS and Windows.',
  },
  nav: {
    features: 'Features',
    security: 'Security',
    agent: 'AI Agents',
    network: 'Network',
    faq: 'FAQ',
    download: 'Download',
  },
  hero: {
    badge: 'New: end-to-end encrypted Relay and Windows support',
    titleA: 'Your servers,',
    titleB: 'organized by what they run.',
    subtitle:
      'Nginx, PM2, Systemd, Git, databases and containers, scattered across machines, now on one workbench. Restart, edit configs and tail logs in a click. No commands to memorize.',
    dlMac: 'Download for macOS',
    dlWin: 'Download for Windows',
    note: 'Nothing to install on servers · Plain SSH · Credentials never leave your computer',
  },
  trust: ['Zero server-side install', 'Argon2id + AES-256-GCM', 'No account · No cloud sync', 'Native Go · One lightweight process'],
  features: {
    eyebrow: 'Features',
    title: 'Everyday ops, one click away',
    subtitle: 'The things you do daily get real controls. Everything else gets a terminal that opens right where you are.',
    workbench: {
      t: 'Workbench & service groups',
      d: 'A board of service cards across all your hosts. Group them into "Blog", "Crawlers" or "Production" and see at a glance what runs where, in which directory, and whether it’s healthy.',
    },
    nginx: {
      t: 'Block-based Nginx config',
      d: 'Your .conf files are split into listen, SSL, Location and other blocks you can toggle individually. Every save runs nginx -t first and rolls back if it fails.',
    },
    sftp: { t: 'SFTP file manager', d: 'Drag-and-drop transfers, folder bookmarks and in-place editing. Huge logs load just the tail.' },
    services: { t: 'Systemd & PM2', d: 'Status lights, start/stop/restart, live logs and Unit files broken into readable blocks.' },
    git: { t: 'Git deploys', d: 'Pull with keys forwarded from your Vault, never copied to the server, then restart automatically.' },
    db: { t: 'Databases', d: 'Built-in MySQL, PostgreSQL, MongoDB and Redis clients, all over the same SSH tunnel.' },
    docker: { t: 'Containers', d: 'Containers, images and Compose stacks at a glance. Start, stop, view logs or drop into a Shell.' },
    monitor: { t: 'Monitoring', d: 'Live CPU, memory, disk, network and GPU charts. Kill any process in one click.' },
    palette: {
      t: '⌘K command palette + contextual terminal',
      d: 'Search everything from anywhere. Open a terminal from any folder or service card and it’ll cd straight to the right path.',
    },
    more: 'Also included',
  },
  security: {
    eyebrow: 'Security',
    title: 'Your credentials stay on your machine',
    subtitle: 'An encrypted Vault, separate from ~/.ssh and your system keychain. No account. No cloud. No backdoor.',
    points: [
      { t: 'Strong encryption', d: 'Your master password is stretched with Argon2id. Passwords, private keys and Git credentials are sealed with AES-256-GCM in a local vault.enc file.' },
      { t: 'Auto-lock', d: 'Locks after 15 minutes of inactivity and wipes key material from memory.' },
      { t: 'Keys never leave home', d: 'Git pulls and jump-host connections sign through a temporary forwarded agent. Your private keys are never written to a server.' },
      { t: 'Safe config edits', d: 'Files are backed up to /tmp before editing, failed checks roll back automatically, and risky actions ask twice.' },
    ],
    mock: {
      title: 'Vault locked',
      hint: 'Enter master password',
      unlock: 'Unlock',
      autoLock: 'Auto-lock',
    },
  },
  agent: {
    eyebrow: 'AI Agents',
    title: 'Let AI on your servers. Keep the keys.',
    subtitle:
      'Claude Code, Cursor, Codex and other agents connect through the companion CLI, sp. Every connection needs your approval, and your keys and passwords are never exposed to the AI.',
    points: [
      { t: 'One-time approval', d: 'Each connection gets a short-lived socket: two signatures max, destroyed after 15 seconds.' },
      { t: 'Zero plaintext exposure', d: 'One-time SSH_ASKPASS tickets and fingerprint checks with no temp files. The AI never sees a credential.' },
      { t: 'Drop-in compatible', d: 'sp ssh, sp scp and rsync -e "sp ssh" just work. No agent-side setup required.' },
    ],
    term: {
      prompt: 'Check recent nginx errors on prod',
      authorized: 'Authorized by SSHPanel · 1/2 signatures left · expires in 14s',
    },
    approve: {
      title: 'AI Agent wants to connect',
      desc: 'Claude Code wants to connect via sp ssh',
      deny: 'Deny',
      allow: 'Allow once',
    },
  },
  network: {
    eyebrow: 'Network',
    title: 'Connect from anywhere. Securely.',
    subtitle: 'Go direct even with a proxy running. Reach machines without a public IP.',
    tun: {
      t: 'Bypass local TUN',
      d: 'Detects your real network adapter and binds outbound traffic to it, with independent DNS resolution, so Clash, Surge and other utun adapters and Fake-IP can’t get in the way.',
      proxy: 'Proxy utun',
      direct: 'Direct via NIC',
    },
    relay: {
      t: 'End-to-end encrypted Relay',
      d: 'Deploy a relay to your own server in one click and reach your home NAS or office machines without a public IP. The relay only ever sees ciphertext.',
      you: 'Your computer',
      relay: 'Your relay',
      home: 'Private machine',
    },
  },
  platforms: {
    title: 'One workbench for every computer you own',
    mac: { t: 'macOS', d: 'Native on Apple Silicon and Intel' },
    win: { t: 'Windows', d: 'Lives in the system tray, x64 and ARM64' },
    wsl: { t: 'WSL 2', d: 'Remote development and GPU monitoring' },
  },
  faq: {
    title: 'Frequently asked questions',
    items: [
      {
        q: 'Do I need to install anything on my servers?',
        a: 'No. SSHPanel uses nothing but standard SSH and SFTP, and runs no background process on your servers. The only exception is optional: to reach a private machine without a public IP through Relay, you run the lightweight sp-node on that machine.',
      },
      {
        q: 'Where are my passwords and private keys stored?',
        a: 'Encrypted in a local vault.enc file on your computer. Nothing is uploaded to the cloud, and it doesn’t rely on ~/.ssh or your system keychain.',
      },
      {
        q: 'What if I forget my master password?',
        a: 'It can’t be recovered. Your master password is never stored and there’s no backdoor. That’s exactly what keeps the Vault secure. We recommend saving it in a password manager you trust.',
      },
      {
        q: 'Does it work alongside Clash or Surge?',
        a: 'Yes. Turn on "Bypass local TUN" for a host and its SSH connections go straight through your physical network adapter, while everything else still goes through your proxy.',
      },
      {
        q: 'Can an AI agent get my private keys?',
        a: 'No. Agents can only request one-time signatures. Your keys stay in Vault memory the whole time. Lock the Vault or flip the master AI switch off, and every sp call stops working instantly.',
      },
      {
        q: 'Which systems are supported?',
        a: 'The desktop app runs on macOS (Apple Silicon / Intel) and Windows (x64 / ARM64). Any server you can SSH into works, including every major Linux distribution.',
      },
    ],
  },
  cta: {
    title: 'Get your servers in order. Tonight.',
    subtitle: 'Free to download. Import your hosts in minutes.',
  },
  footer: {
    tagline: 'Your servers, organized by what they run',
    rights: 'All rights reserved.',
    language: 'Language',
  },
  mock: {
    workbench: 'Workbench',
    hosts: 'Hosts',
    vault: 'Vault',
    agent: 'AI Agent',
    relay: 'Relay',
    search: 'Search services, hosts, commands…',
    groupBlog: 'Blog',
    groupCrawler: 'Crawlers',
    running: 'Running',
    stopped: 'Stopped',
    restarting: 'Restarting',
    restart: 'Restart',
    logs: 'Logs',
    pulled: 'Pulled 2 min ago',
    reloaded: 'nginx -t OK · Reloaded',
    locked: 'Vault locked',
    agentOk: 'sp ssh prod approved',
    files: 'Files',
  },
};

export default en;

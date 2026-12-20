import type { Dict } from './zh';

const ko: Dict = {
  htmlLang: 'ko',
  langName: '한국어',
  meta: {
    title: 'SSHPanel — 서비스 단위로 정리하는 서버 워크벤치',
    description:
      '서버에 아무것도 설치하지 않는, 순수 SSH 기반 GUI 서버 관리 워크벤치. 로컬 암호화 Vault로 비밀번호와 개인 키를 관리하고, AI Agent는 키 없이 안전하게 접속합니다. macOS와 Windows 지원.',
  },
  nav: {
    features: '기능',
    security: '보안',
    agent: 'AI Agent',
    network: '네트워크',
    faq: 'FAQ',
    download: '다운로드',
  },
  hero: {
    badge: '새 기능: 종단 간 암호화 Relay와 Windows 버전',
    titleA: '당신의 서버,',
    titleB: '서비스별로 한눈에.',
    subtitle:
      '여러 서버에 흩어진 Nginx, PM2, Systemd, Git, 데이터베이스, 컨테이너를 하나의 워크벤치에 모았습니다. 클릭 한 번으로 재시작하고, 설정을 고치고, 로그를 확인하세요. 더 이상 명령어를 외울 필요가 없습니다.',
    dlMac: 'macOS용 다운로드',
    dlWin: 'Windows용 다운로드',
    note: '서버 설치 불필요 · 순수 SSH · 자격 증명은 내 컴퓨터에만',
  },
  trust: ['서버 설치 불필요', 'Argon2id + AES-256-GCM', '계정 없음 · 클라우드 동기화 없음', 'Go 네이티브 · 단일 프로세스'],
  features: {
    eyebrow: '기능',
    title: '매일 하는 서버 관리, 이제 버튼 하나로',
    subtitle: '자주 쓰는 작업은 버튼으로, 가끔 필요한 작업은 언제든 열리는 컨텍스트 터미널로.',
    workbench: {
      t: '워크벤치와 서비스 그룹',
      d: '여러 호스트에 걸친 서비스를 카드 보드로 한눈에. ‘개인 블로그’, ‘크롤러’, ‘핵심 프로덕션’처럼 그룹으로 묶어 어떤 서비스가 어느 서버, 어느 디렉터리에서 어떤 상태로 돌고 있는지 바로 파악하세요.',
    },
    nginx: {
      t: 'Nginx 블록 단위 설정',
      d: '.conf 파일을 Listen, SSL, Location 등 독립된 블록으로 자동 분리하고, 블록마다 클릭 한 번으로 켜고 끕니다. 저장 전 nginx -t를 자동 실행하고, 실패하면 즉시 롤백합니다.',
    },
    sftp: { t: 'SFTP 파일 관리', d: '드래그 앤 드롭 업로드·다운로드, 디렉터리 북마크, 바로 편집. 대용량 로그는 끝부분만 읽어옵니다.' },
    services: { t: 'Systemd와 PM2', d: '상태 표시등, 시작·중지·재시작, 실시간 로그, 블록별 Unit 설정 보기.' },
    git: { t: 'Git 배포', d: 'Vault의 개인 키를 임시로 포워딩해 Pull하고, 키는 서버에 남기지 않습니다. Pull 후 자동 재시작까지.' },
    db: { t: '데이터베이스', d: 'MySQL, PostgreSQL, MongoDB, Redis 클라이언트를 내장하고, 모두 같은 SSH 터널로 연결합니다.' },
    docker: { t: '컨테이너', d: '컨테이너, 이미지, Compose 스택을 한눈에. 시작·중지, 로그 확인, Shell 접속까지.' },
    monitor: { t: '성능 모니터링', d: 'CPU, 메모리, 디스크, 네트워크, GPU 실시간 그래프. 프로세스는 클릭 한 번으로 종료.' },
    palette: {
      t: '⌘K 명령 팔레트 + 컨텍스트 터미널',
      d: '어디서든 전역 검색을 호출하세요. 디렉터리나 서비스 카드에서 터미널을 열면 해당 경로로 자동 cd 됩니다.',
    },
    more: '이것도 지원합니다',
  },
  security: {
    eyebrow: '보안',
    title: '자격 증명은 오직 내 컴퓨터에',
    subtitle: '~/.ssh와 시스템 키체인과는 별개로 동작하는 암호화 Vault. 계정도, 클라우드도, 백도어도 없습니다.',
    points: [
      { t: '강력한 암호화', d: '마스터 비밀번호로 Argon2id 키를 파생하고, 비밀번호·개인 키·Git 자격 증명을 통째로 AES-256-GCM으로 암호화해 로컬 vault.enc에 저장합니다.' },
      { t: '자동 잠금', d: '15분간 사용하지 않으면 자동으로 잠기고, 메모리의 키 데이터도 지웁니다.' },
      { t: '개인 키는 절대 밖으로', d: 'Git Pull과 점프 호스트 연결은 임시 Agent 포워딩으로 서명만 전달합니다. 개인 키가 서버에 기록되는 일은 없습니다.' },
      { t: '설정 변경에도 안전장치', d: '편집 전 /tmp에 자동 백업하고, 검증에 실패하면 자동 롤백합니다. 위험한 작업은 한 번 더 확인합니다.' },
    ],
    mock: {
      title: 'Vault 잠김',
      hint: '마스터 비밀번호 입력',
      unlock: '잠금 해제',
      autoLock: '자동 잠금',
    },
  },
  agent: {
    eyebrow: 'AI Agent',
    title: 'AI에게 서버는 맡겨도, 키는 맡기지 마세요',
    subtitle:
      'Claude Code, Cursor, Codex 같은 Agent는 전용 CLI인 sp로 서버에 접속합니다. 모든 연결은 당신의 승인이 필요하며, 개인 키와 비밀번호는 AI에게 절대 노출되지 않습니다.',
    points: [
      { t: '일회성 승인', d: '연결마다 수명이 짧은 socket을 생성합니다. 서명은 최대 2회, 15초 후 자동 폐기.' },
      { t: '평문 유출 제로', d: '일회용 SSH_ASKPASS 티켓과 임시 파일 없는 지문 검증으로, AI는 어떤 자격 증명도 볼 수 없습니다.' },
      { t: '완벽한 호환성', d: 'sp ssh, sp scp, rsync -e "sp ssh"가 바로 동작합니다. Agent 쪽에서 따로 맞출 것이 없습니다.' },
    ],
    term: {
      prompt: 'prod의 nginx 최근 에러 좀 확인해줘',
      authorized: 'SSHPanel 승인 완료 · 남은 서명 1/2 · 14초 후 폐기',
    },
    approve: {
      title: 'AI Agent 연결 요청',
      desc: 'Claude Code가 sp ssh로 접속하려고 합니다',
      deny: '거부',
      allow: '이번만 허용',
    },
  },
  network: {
    eyebrow: '네트워크',
    title: '어디서든 연결되고, 어떻게 연결해도 안전하게',
    subtitle: '프록시를 켠 채로도 직접 연결, 공인 IP가 없어도 원격 접속.',
    tun: {
      t: '로컬 TUN 우회',
      d: '실제 물리 네트워크 카드를 자동으로 찾아 아웃바운드를 바인딩하고, 독립 DNS 조회를 사용합니다. Clash, Surge 등의 utun 가상 인터페이스와 Fake-IP의 영향을 받지 않습니다.',
      proxy: '프록시 utun',
      direct: '물리 NIC 직결',
    },
    relay: {
      t: '종단 간 암호화 Relay',
      d: '클릭 한 번으로 내 서버에 중계 서버를 배포하세요. 집의 NAS나 사내망 서버도 공인 IP 없이 접속할 수 있습니다. 중계 서버는 암호문만 전달합니다.',
      you: '내 컴퓨터',
      relay: '자체 중계 서버',
      home: '내부망 서버',
    },
  },
  platforms: {
    title: '하나의 워크벤치, 모든 컴퓨터에서',
    mac: { t: 'macOS', d: 'Apple Silicon과 Intel 네이티브' },
    win: { t: 'Windows', d: '시스템 트레이 상주, x64와 ARM64' },
    wsl: { t: 'WSL 2', d: '원격 개발과 GPU 모니터링' },
  },
  faq: {
    title: '자주 묻는 질문',
    items: [
      {
        q: '서버에 무언가를 설치해야 하나요?',
        a: '아니요. SSHPanel은 표준 SSH와 SFTP 프로토콜만 사용하며, 서버에서 상주 프로그램을 실행하지 않습니다. 공인 IP가 없는 내부망 서버에 Relay로 접속하려는 경우에만, 해당 서버에서 선택형 경량 노드인 sp-node를 실행하면 됩니다.',
      },
      {
        q: '비밀번호와 개인 키는 어디에 저장되나요?',
        a: '모두 암호화되어 내 컴퓨터의 로컬 vault.enc 파일에 저장됩니다. 어떤 클라우드에도 업로드되지 않으며, ~/.ssh나 시스템 키체인에도 의존하지 않습니다.',
      },
      {
        q: '마스터 비밀번호를 잊어버리면 어떻게 하나요?',
        a: '복구할 수 없습니다. 마스터 비밀번호는 어디에도 저장되지 않고 백도어도 없습니다. 이것이 바로 Vault 보안의 전제입니다. 신뢰하는 비밀번호 관리자에 보관해 두시길 권장합니다.',
      },
      {
        q: 'Clash / Surge와 함께 사용할 수 있나요?',
        a: '네. 호스트별로 ‘로컬 TUN 우회’를 켜면 SSH 연결은 물리 네트워크 카드로 직접 나가고, 나머지 트래픽은 그대로 프록시를 거칩니다.',
      },
      {
        q: 'AI Agent가 제 개인 키를 가져갈 수 있나요?',
        a: '아니요. Agent는 일회성 서명만 요청할 수 있으며, 개인 키는 항상 Vault 메모리 안에 머뭅니다. Vault가 잠기거나 AI 마스터 스위치를 끄면 모든 sp 호출이 즉시 무효화됩니다.',
      },
      {
        q: '어떤 운영체제를 지원하나요?',
        a: '데스크톱 앱은 macOS(Apple Silicon / Intel)와 Windows(x64 / ARM64)를 지원합니다. 관리 대상 서버는 SSH로 로그인만 할 수 있으면 되며, 모든 Linux 배포판에서 사용할 수 있습니다.',
      },
    ],
  },
  cta: {
    title: '오늘 밤, 서버를 깔끔하게 정리하세요.',
    subtitle: '무료로 다운로드하고, 몇 분 만에 호스트를 가져오세요.',
  },
  footer: {
    tagline: '서비스 단위로 정리하는 서버 워크벤치',
    rights: 'All rights reserved.',
    language: '언어',
  },
  mock: {
    workbench: '워크벤치',
    hosts: '호스트',
    vault: 'Vault',
    agent: 'AI Agent',
    relay: 'Relay',
    search: '서비스, 호스트, 명령 검색…',
    groupBlog: '개인 블로그',
    groupCrawler: '크롤러 서비스',
    running: '실행 중',
    stopped: '중지됨',
    restarting: '재시작 중',
    restart: '재시작',
    logs: '로그',
    pulled: '2분 전 Pull 완료',
    reloaded: 'nginx -t 통과 · 리로드됨',
    locked: 'Vault 잠김',
    agentOk: 'sp ssh prod 승인됨',
    files: '파일',
  },
};

export default ko;

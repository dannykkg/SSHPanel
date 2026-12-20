import type { Dict } from './zh';

const pt: Dict = {
  htmlLang: 'pt-BR',
  langName: 'Português',
  meta: {
    title: 'SSHPanel — Seus servidores, organizados pelo que rodam',
    description:
      'A central visual para gerenciar seus servidores via SSH puro, sem instalar nada neles. Vault local criptografado para senhas e chaves privadas, e acesso seguro para agentes de IA sem expor credenciais. Para macOS e Windows.',
  },
  nav: {
    features: 'Recursos',
    security: 'Segurança',
    agent: 'AI Agent',
    network: 'Rede',
    faq: 'FAQ',
    download: 'Baixar',
  },
  hero: {
    badge: 'Novo: Relay com criptografia ponta a ponta e versão para Windows',
    titleA: 'Seus servidores,',
    titleB: 'organizados pelo que rodam.',
    subtitle:
      'Nginx, PM2, Systemd, Git, bancos de dados e containers espalhados por várias máquinas, agora reunidos num só painel. Reinicie, edite configurações e veja logs com um clique — sem decorar comandos.',
    dlMac: 'Baixar para macOS',
    dlWin: 'Baixar para Windows',
    note: 'Nada instalado no servidor · SSH puro · Credenciais só no seu computador',
  },
  trust: ['Zero instalação no servidor', 'Argon2id + AES-256-GCM', 'Sem conta · Sem nuvem', 'Go nativo · Processo único'],
  features: {
    eyebrow: 'Recursos',
    title: 'O dia a dia do servidor, a um clique',
    subtitle: 'O que você faz sempre virou botão. O resto fica com um terminal contextual, sempre à mão.',
    workbench: {
      t: 'Painel e grupos de serviços',
      d: 'Um quadro de cards de serviços de todos os hosts. Agrupe por “Blog pessoal”, “Crawlers” ou “Produção” e veja na hora qual serviço está em qual máquina, em qual diretório e em que estado.',
    },
    nginx: {
      t: 'Nginx em blocos',
      d: 'Cada .conf é dividido em blocos de listen, SSL, Location e mais, cada um com seu próprio interruptor. Antes de salvar, roda nginx -t automaticamente; se falhar, tudo volta como estava.',
    },
    sftp: { t: 'Arquivos via SFTP', d: 'Arraste para enviar e baixar, salve diretórios favoritos e edite online. Em arquivos grandes, lê só o fim do log.' },
    services: { t: 'Systemd e PM2', d: 'Indicadores de status, iniciar, parar e reiniciar, logs em tempo real e a Unit dividida em blocos.' },
    git: { t: 'Deploy com Git', d: 'A chave do Vault é encaminhada só durante o pull — nunca é gravada no servidor — e o serviço reinicia em seguida.' },
    db: { t: 'Bancos de dados', d: 'Clientes MySQL, PostgreSQL, MongoDB e Redis integrados, pelo mesmo túnel SSH.' },
    docker: { t: 'Containers', d: 'Containers, imagens e stacks Compose num só lugar: iniciar, parar, ver logs e abrir um Shell.' },
    monitor: { t: 'Monitoramento', d: 'Gráficos em tempo real de CPU, memória, disco, rede e GPU. Encerre processos com um clique.' },
    palette: {
      t: 'Paleta ⌘K + terminal contextual',
      d: 'Busca global de qualquer lugar. Abra um terminal a partir de qualquer pasta ou card de serviço, já com cd no caminho certo.',
    },
    more: 'E também',
  },
  security: {
    eyebrow: 'Segurança',
    title: 'Suas credenciais ficam no seu computador',
    subtitle: 'Um Vault criptografado, independente do ~/.ssh e do chaveiro do sistema. Sem conta, sem nuvem, sem backdoor.',
    points: [
      { t: 'Criptografia forte', d: 'A senha mestra deriva a chave via Argon2id; senhas, chaves privadas e credenciais Git são cifradas com AES-256-GCM no arquivo local vault.enc.' },
      { t: 'Bloqueio automático', d: 'Após 15 minutos sem uso, o Vault se tranca e apaga da memória os bytes das chaves.' },
      { t: 'A chave não sai de casa', d: 'Pulls do Git e saltos via bastion usam um agent temporário que só encaminha assinaturas. A chave privada nunca vai parar no servidor.' },
      { t: 'Rede de segurança', d: 'Backup automático em /tmp antes de editar, rollback se a validação falhar e confirmação dupla para ações perigosas.' },
    ],
    mock: {
      title: 'Vault bloqueado',
      hint: 'Digite a senha mestra',
      unlock: 'Desbloquear',
      autoLock: 'Bloqueio automático',
    },
  },
  agent: {
    eyebrow: 'AI Agent',
    title: 'Deixe a IA entrar no servidor, sem entregar a chave',
    subtitle:
      'Claude Code, Cursor, Codex e outros agentes se conectam pela CLI sp. Cada conexão precisa do seu OK, e chaves e senhas nunca ficam visíveis para a IA.',
    points: [
      { t: 'Autorização de uso único', d: 'Cada conexão gera um socket efêmero: no máximo 2 assinaturas e autodestruição em 15 segundos.' },
      { t: 'Zero texto puro', d: 'Tíquetes SSH_ASKPASS de uso único e verificação de fingerprint sem arquivos temporários: a IA não vê credencial nenhuma.' },
      { t: 'Compatibilidade total', d: 'sp ssh, sp scp e rsync -e "sp ssh" funcionam de cara, sem adaptar nada no agente.' },
    ],
    term: {
      prompt: 'Veja os erros recentes do nginx em prod',
      authorized: 'Autorizado pelo SSHPanel · 1/2 assinaturas restantes · expira em 14 s',
    },
    approve: {
      title: 'AI Agent pede conexão',
      desc: 'Claude Code quer se conectar via sp ssh',
      deny: 'Negar',
      allow: 'Permitir uma vez',
    },
  },
  network: {
    eyebrow: 'Rede',
    title: 'Conecte de qualquer lugar, sempre com segurança',
    subtitle: 'Conexão direta mesmo com proxy ligado. Acesso remoto mesmo sem IP público.',
    tun: {
      t: 'Contornar TUN local',
      d: 'Detecta a placa de rede física real e sai por ela, com resolução DNS própria, sem interferência de interfaces utun e Fake-IP do Clash, Surge e afins.',
      proxy: 'Proxy utun',
      direct: 'Rede física direta',
    },
    relay: {
      t: 'Relay ponta a ponta',
      d: 'Implante o relay no seu próprio servidor com um clique e acesse o NAS de casa ou máquinas da rede da empresa sem IP público. O relay só repassa dados cifrados.',
      you: 'Seu computador',
      relay: 'Seu relay',
      home: 'Rede interna',
    },
  },
  platforms: {
    title: 'Um só painel em todos os seus computadores',
    mac: { t: 'macOS', d: 'Nativo para Apple Silicon e Intel' },
    win: { t: 'Windows', d: 'Na bandeja do sistema, x64 e ARM64' },
    wsl: { t: 'WSL 2', d: 'Dev remoto e monitoramento de GPU' },
  },
  faq: {
    title: 'Perguntas frequentes',
    items: [
      {
        q: 'Preciso instalar algo no servidor?',
        a: 'Não. O SSHPanel usa apenas os protocolos padrão SSH e SFTP, e nada fica rodando no servidor. Só se você quiser acessar via Relay uma máquina de rede interna sem IP público é que precisa rodar nela o nó leve e opcional sp-node.',
      },
      {
        q: 'Onde ficam minhas senhas e chaves privadas?',
        a: 'Tudo fica criptografado no arquivo vault.enc, no seu próprio computador. Nada vai para a nuvem, e não dependemos do ~/.ssh nem do chaveiro do sistema.',
      },
      {
        q: 'E se eu esquecer a senha mestra?',
        a: 'Não há como recuperá-la. A senha mestra nunca é armazenada e não existe backdoor — é exatamente isso que garante a segurança do Vault. Recomendamos guardá-la num gerenciador de senhas de confiança.',
      },
      {
        q: 'Funciona junto com Clash / Surge?',
        a: 'Sim. Ative “Contornar TUN local” para um host e a conexão SSH sai direto pela placa de rede física, enquanto o resto do tráfego continua passando pelo seu proxy.',
      },
      {
        q: 'Um AI Agent consegue pegar minha chave privada?',
        a: 'Não. O agente só pode pedir assinaturas de uso único; a chave privada permanece na memória do Vault. Se o Vault for bloqueado ou a chave geral de IA for desligada, todas as chamadas sp param na hora.',
      },
      {
        q: 'Quais sistemas são suportados?',
        a: 'O app roda em macOS (Apple Silicon / Intel) e Windows (x64 / ARM64). Do lado do servidor, basta aceitar login via SSH: qualquer distribuição Linux serve.',
      },
    ],
  },
  cta: {
    title: 'Hoje à noite, coloque seus servidores em ordem.',
    subtitle: 'Download grátis. Importe seus hosts em minutos.',
  },
  footer: {
    tagline: 'Seus servidores, organizados pelo que rodam',
    rights: 'Todos os direitos reservados.',
    language: 'Idioma',
  },
  mock: {
    workbench: 'Painel',
    hosts: 'Hosts',
    vault: 'Vault',
    agent: 'AI Agent',
    relay: 'Relay',
    search: 'Buscar serviços, hosts, comandos…',
    groupBlog: 'Blog pessoal',
    groupCrawler: 'Crawlers',
    running: 'Rodando',
    stopped: 'Parado',
    restarting: 'Reiniciando',
    restart: 'Reiniciar',
    logs: 'Logs',
    pulled: 'Pull há 2 min',
    reloaded: 'nginx -t ok · recarregado',
    locked: 'Vault bloqueado',
    agentOk: 'sp ssh prod autorizado',
    files: 'Arquivos',
  },
};

export default pt;

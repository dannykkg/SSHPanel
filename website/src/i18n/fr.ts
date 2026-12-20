import type { Dict } from './zh';

const fr: Dict = {
  htmlLang: 'fr',
  langName: 'Français',
  meta: {
    title: 'SSHPanel — Vos serveurs, organisés par usage',
    description:
      "L'atelier graphique pour administrer vos serveurs en pur SSH, sans rien installer côté serveur. Mots de passe et clés privées dans un Vault local chiffré, accès sécurisé pour les AI Agents sans jamais leur confier vos secrets. Pour macOS et Windows.",
  },
  nav: {
    features: 'Fonctionnalités',
    security: 'Sécurité',
    agent: 'AI Agent',
    network: 'Réseau',
    faq: 'FAQ',
    download: 'Télécharger',
  },
  hero: {
    badge: 'Nouveau : Relay chiffré de bout en bout et version Windows',
    titleA: 'Vos serveurs,',
    titleB: 'rangés par usage.',
    subtitle:
      "Nginx, PM2, Systemd, Git, bases de données et conteneurs éparpillés sur vos machines : tout réuni sur un seul espace de travail. Redémarrez, modifiez une config, lisez les logs en un clic — sans réciter une seule commande.",
    dlMac: 'Télécharger pour macOS',
    dlWin: 'Télécharger pour Windows',
    note: 'Rien à installer sur vos serveurs · Pur SSH · Vos identifiants restent sur votre machine',
  },
  trust: ['Rien à installer côté serveur', 'Argon2id + AES-256-GCM', 'Sans compte · Sans cloud', 'Natif en Go · Un seul processus'],
  features: {
    eyebrow: 'Fonctionnalités',
    title: "L'administration au quotidien, à portée de clic",
    subtitle: "Les gestes fréquents deviennent des boutons. Pour le reste, un terminal contextuel est toujours prêt.",
    workbench: {
      t: 'Espace de travail et groupes',
      d: "Un tableau de bord de vos services, toutes machines confondues. Regroupez-les par projet — « Blog perso », « Scrapers », « Prod critique » — et voyez d'un coup d'œil où tourne chaque service, dans quel dossier et dans quel état.",
    },
    nginx: {
      t: 'Nginx, bloc par bloc',
      d: "Chaque .conf est découpé automatiquement en blocs : écoute, SSL, Location… Activez ou désactivez un bloc d'un clic. nginx -t est lancé avant chaque sauvegarde, avec retour arrière en cas d'échec.",
    },
    sftp: { t: 'Fichiers SFTP', d: "Glisser-déposer, favoris de dossiers, édition en ligne. Pour les gros fichiers, seule la fin des logs est chargée." },
    services: { t: 'Systemd et PM2', d: 'Voyants d\u2019état, démarrage, arrêt, redémarrage, logs en direct et config Unit par blocs.' },
    git: { t: 'Déploiement Git', d: "Pull via transfert temporaire de la clé du Vault, sans qu'elle touche le disque du serveur. Redémarrage automatique ensuite." },
    db: { t: 'Bases de données', d: 'Clients MySQL, PostgreSQL, MongoDB et Redis intégrés, via le même tunnel SSH.' },
    docker: { t: 'Conteneurs', d: 'Conteneurs, images et stacks Compose en un coup d\u2019œil : démarrage, arrêt, logs, accès Shell.' },
    monitor: { t: 'Monitoring', d: 'CPU, mémoire, disque, réseau et GPU en temps réel. Tuez un processus en un clic.' },
    palette: {
      t: 'Palette ⌘K + terminal contextuel',
      d: "Une recherche globale, où que vous soyez. Ouvrez un terminal depuis n'importe quel dossier ou service : il fait le cd pour vous.",
    },
    more: 'Et aussi',
  },
  security: {
    eyebrow: 'Sécurité',
    title: "Vos identifiants n'appartiennent qu'à votre machine",
    subtitle: "Un Vault chiffré, indépendant de ~/.ssh et du trousseau système. Pas de compte, pas de cloud, pas de porte dérobée.",
    points: [
      { t: 'Chiffrement robuste', d: 'Clé dérivée de votre mot de passe maître via Argon2id. Mots de passe, clés privées et identifiants Git sont chiffrés en AES-256-GCM dans un fichier vault.enc local.' },
      { t: 'Verrouillage auto', d: 'Après 15 minutes d\u2019inactivité, le Vault se verrouille et efface les clés de la mémoire.' },
      { t: 'Vos clés restent chez vous', d: "Pull Git et rebonds passent par un agent de signature temporaire : vos clés privées ne sont jamais écrites sur le serveur." },
      { t: 'Filet de sécurité', d: "Sauvegarde automatique dans /tmp avant chaque modification, retour arrière si la validation échoue, double confirmation pour les actions risquées." },
    ],
    mock: {
      title: 'Vault verrouillé',
      hint: 'Mot de passe maître',
      unlock: 'Déverrouiller',
      autoLock: 'Verrouillage auto',
    },
  },
  agent: {
    eyebrow: 'AI Agent',
    title: "Laissez l'IA sur vos serveurs, gardez les clés",
    subtitle:
      "Claude Code, Cursor, Codex et les autres se connectent via sp, notre outil en ligne de commande. Chaque connexion attend votre feu vert, et ni clés ni mots de passe ne sont jamais exposés à l'IA.",
    points: [
      { t: 'Autorisation unique', d: 'Chaque connexion crée un socket éphémère : 2 signatures maximum, détruit au bout de 15 secondes.' },
      { t: 'Zéro secret en clair', d: "Ticket SSH_ASKPASS à usage unique, vérification d'empreinte sans fichier temporaire : l'IA ne voit aucun identifiant." },
      { t: 'Compatibilité totale', d: 'sp ssh, sp scp et rsync -e "sp ssh" fonctionnent tels quels, sans adaptation côté agent.' },
    ],
    term: {
      prompt: 'Regarde les dernières erreurs nginx sur prod',
      authorized: 'Autorisé par SSHPanel · 1/2 signature restante · détruit dans 14 s',
    },
    approve: {
      title: 'Demande de connexion',
      desc: 'Claude Code veut se connecter via sp ssh',
      deny: 'Refuser',
      allow: 'Autoriser une fois',
    },
  },
  network: {
    eyebrow: 'Réseau',
    title: 'Connecté partout, sécurisé toujours',
    subtitle: 'Connexion directe même avec un proxy actif, accès distant même sans IP publique.',
    tun: {
      t: 'Contournement du TUN local',
      d: "Détection de la vraie carte réseau physique pour le trafic sortant, avec résolution DNS dédiée : ni les interfaces utun de Clash ou Surge, ni le Fake-IP ne vous gênent.",
      proxy: 'Proxy utun',
      direct: 'Carte physique directe',
    },
    relay: {
      t: 'Relay chiffré de bout en bout',
      d: "Déployez un relais sur votre propre serveur en un clic, et joignez le NAS de la maison ou les machines du réseau d'entreprise sans IP publique. Le relais ne transmet que du chiffré.",
      you: 'Votre ordinateur',
      relay: 'Votre relais',
      home: 'Machine interne',
    },
  },
  platforms: {
    title: 'Un seul atelier, sur tous vos ordinateurs',
    mac: { t: 'macOS', d: 'Natif Apple Silicon et Intel' },
    win: { t: 'Windows', d: 'Dans la barre des tâches, x64 et ARM64' },
    wsl: { t: 'WSL 2', d: 'Dev à distance et monitoring GPU' },
  },
  faq: {
    title: 'Questions fréquentes',
    items: [
      {
        q: 'Faut-il installer quelque chose sur le serveur ?',
        a: "Non. SSHPanel utilise uniquement les protocoles standards SSH et SFTP, et rien ne tourne en permanence sur vos serveurs. Seule exception, facultative : pour joindre via Relay une machine interne sans IP publique, vous y lancez le nœud léger sp-node.",
      },
      {
        q: 'Où sont stockés mes mots de passe et mes clés privées ?',
        a: "Tout est chiffré dans le fichier vault.enc, en local sur votre ordinateur. Rien n'est envoyé dans le cloud, et rien ne dépend de ~/.ssh ni du trousseau système.",
      },
      {
        q: "Et si j'oublie mon mot de passe maître ?",
        a: "Il est impossible de le récupérer. Il n'est jamais stocké et il n'existe aucune porte dérobée : c'est précisément ce qui garantit la sécurité du Vault. Conservez-le dans un gestionnaire de mots de passe de confiance.",
      },
      {
        q: 'Compatible avec Clash / Surge ?',
        a: "Oui. Activez « Contourner le TUN local » pour un hôte : sa connexion SSH passe directement par la carte physique, tandis que le reste du trafic continue de passer par votre proxy.",
      },
      {
        q: "Un AI Agent peut-il récupérer ma clé privée ?",
        a: "Non. L'agent ne peut demander que des signatures à usage unique ; la clé privée reste dans la mémoire du Vault. Dès que le Vault est verrouillé ou que l'interrupteur IA est coupé, tous les appels sp échouent immédiatement.",
      },
      {
        q: 'Quels systèmes sont pris en charge ?',
        a: "L'application tourne sur macOS (Apple Silicon / Intel) et Windows (x64 / ARM64). Côté serveur, il suffit d'un accès SSH : toutes les distributions Linux conviennent.",
      },
    ],
  },
  cta: {
    title: 'Rangez vos serveurs dès ce soir.',
    subtitle: 'Téléchargement gratuit. Vos hôtes importés en quelques minutes.',
  },
  footer: {
    tagline: 'Vos serveurs, organisés par usage',
    rights: 'Tous droits réservés.',
    language: 'Langue',
  },
  mock: {
    workbench: 'Espace de travail',
    hosts: 'Hôtes',
    vault: 'Vault',
    agent: 'AI Agent',
    relay: 'Relay',
    search: 'Rechercher services, hôtes, commandes…',
    groupBlog: 'Blog perso',
    groupCrawler: 'Scrapers',
    running: 'En cours',
    stopped: 'Arrêté',
    restarting: 'Redémarrage…',
    restart: 'Redémarrer',
    logs: 'Logs',
    pulled: 'Pull il y a 2 min',
    reloaded: 'nginx -t OK · rechargé',
    locked: 'Vault verrouillé',
    agentOk: 'sp ssh prod autorisé',
    files: 'Fichiers',
  },
};

export default fr;

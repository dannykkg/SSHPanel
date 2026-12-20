import type { Dict } from './zh';

const es: Dict = {
  htmlLang: 'es',
  langName: 'Español',
  meta: {
    title: 'SSHPanel — Tus servidores, organizados por lo que ejecutan',
    description:
      'El panel visual para gestionar tus servidores por SSH puro, sin instalar nada en ellos. Vault cifrado local para contraseñas y claves privadas, y acceso seguro para AI Agents sin exponer credenciales. Para macOS y Windows.',
  },
  nav: {
    features: 'Funciones',
    security: 'Seguridad',
    agent: 'AI Agent',
    network: 'Red',
    faq: 'FAQ',
    download: 'Descargar',
  },
  hero: {
    badge: 'Novedad: Relay con cifrado de extremo a extremo y versión para Windows',
    titleA: 'Tus servidores,',
    titleB: 'por lo que ejecutan.',
    subtitle:
      'Reúne en un solo panel los Nginx, PM2, Systemd, Git, bases de datos y contenedores repartidos por todas tus máquinas. Reinicia, edita configuraciones y revisa logs con un clic, sin memorizar comandos.',
    dlMac: 'Descargar para macOS',
    dlWin: 'Descargar para Windows',
    note: 'Nada que instalar en el servidor · Solo SSH · Tus credenciales no salen de tu equipo',
  },
  trust: [
    'Cero instalación en el servidor',
    'Argon2id + AES-256-GCM',
    'Sin cuentas · Sin sincronización en la nube',
    'Nativo en Go · Un solo proceso residente',
  ],
  features: {
    eyebrow: 'Funciones',
    title: 'Tu día a día, a golpe de botón',
    subtitle: 'Lo que haces a diario, convertido en controles. Lo demás, en una terminal contextual siempre a mano.',
    workbench: {
      t: 'Panel y grupos de servicios',
      d: 'Un tablero de tarjetas de servicio que abarca todos tus hosts. Agrúpalos en «Blog personal», «Scrapers» o «Producción» y ve de un vistazo qué corre dónde, en qué directorio y en qué estado.',
    },
    nginx: {
      t: 'Nginx por bloques',
      d: 'Divide cada .conf en bloques de escucha, SSL, Location y más, y activa o desactiva cada uno con un clic. Ejecuta nginx -t antes de guardar y revierte si algo falla.',
    },
    sftp: {
      t: 'Archivos por SFTP',
      d: 'Arrastra para subir y descargar, marca carpetas como favoritas y edita en línea. En archivos grandes, lee solo el final del log.',
    },
    services: {
      t: 'Systemd y PM2',
      d: 'Indicadores de estado, iniciar, parar y reiniciar, logs en tiempo real y la configuración de cada Unit por bloques.',
    },
    git: {
      t: 'Despliegues con Git',
      d: 'Haz pull reenviando temporalmente la clave del Vault: nunca toca el disco del servidor. Al terminar, reinicia lo que haga falta.',
    },
    db: {
      t: 'Bases de datos',
      d: 'Clientes integrados de MySQL, PostgreSQL, MongoDB y Redis, por el mismo túnel SSH.',
    },
    docker: {
      t: 'Contenedores',
      d: 'Contenedores, imágenes y stacks de Compose de un vistazo: inicia, detén, mira logs o abre una Shell.',
    },
    monitor: {
      t: 'Monitorización',
      d: 'Gráficas en tiempo real de CPU, memoria, disco, red y GPU. Mata procesos con un clic.',
    },
    palette: {
      t: 'Paleta ⌘K + terminal contextual',
      d: 'Búsqueda global desde cualquier lugar. Abre una terminal desde cualquier carpeta o tarjeta de servicio y hace cd a la ruta correcta por ti.',
    },
    more: 'Y también',
  },
  security: {
    eyebrow: 'Seguridad',
    title: 'Tus credenciales, solo en tu equipo',
    subtitle: 'Un Vault cifrado, independiente de ~/.ssh y del llavero del sistema. Sin cuentas, sin nube, sin puertas traseras.',
    points: [
      {
        t: 'Cifrado robusto',
        d: 'Tu contraseña maestra deriva la clave con Argon2id; contraseñas, claves privadas y credenciales de Git se guardan cifradas con AES-256-GCM en vault.enc, en local.',
      },
      {
        t: 'Bloqueo automático',
        d: 'Se bloquea tras 15 minutos de inactividad y borra de la memoria los bytes de las claves.',
      },
      {
        t: 'Tu clave no sale de casa',
        d: 'Los pulls de Git y los saltos entre hosts firman mediante un Agent temporal: la clave privada nunca se escribe en el servidor.',
      },
      {
        t: 'Cambios con red de seguridad',
        d: 'Copia de seguridad automática en /tmp antes de editar, rollback si la validación falla y doble confirmación para lo arriesgado.',
      },
    ],
    mock: {
      title: 'Vault bloqueado',
      hint: 'Contraseña maestra',
      unlock: 'Desbloquear',
      autoLock: 'Autobloqueo',
    },
  },
  agent: {
    eyebrow: 'AI Agent',
    title: 'Deja que la IA entre al servidor, sin darle las llaves',
    subtitle:
      'Claude Code, Cursor, Codex y otros agentes se conectan a tus servidores con sp, la CLI incluida. Cada conexión necesita tu visto bueno, y la IA nunca ve claves ni contraseñas.',
    points: [
      {
        t: 'Autorización de un solo uso',
        d: 'Cada conexión crea un socket efímero: máximo 2 firmas y se destruye a los 15 segundos.',
      },
      {
        t: 'Cero texto en claro',
        d: 'Tickets SSH_ASKPASS de un solo uso y verificación de huella sin archivos temporales: la IA no ve ninguna credencial.',
      },
      {
        t: 'Compatibilidad total',
        d: 'sp ssh, sp scp y rsync -e "sp ssh" funcionan tal cual, sin adaptar nada en el agente.',
      },
    ],
    term: {
      prompt: 'Revisa los últimos errores de nginx en prod',
      authorized: 'Autorizado por SSHPanel · Firmas restantes 1/2 · Se destruye en 14 s',
    },
    approve: {
      title: 'Un AI Agent pide conectarse',
      desc: 'Claude Code quiere conectarse vía sp ssh',
      deny: 'Denegar',
      allow: 'Permitir esta vez',
    },
  },
  network: {
    eyebrow: 'Red',
    title: 'Conéctate desde donde sea, siempre seguro',
    subtitle: 'Conexión directa aunque tengas el proxy activo. Acceso remoto aunque no haya IP pública.',
    tun: {
      t: 'Saltar el TUN local',
      d: 'Detecta la interfaz física real y sale por ella, con resolución DNS propia, sin interferencias de interfaces utun ni Fake-IP de Clash, Surge y compañía.',
      proxy: 'utun del proxy',
      direct: 'Interfaz física',
    },
    relay: {
      t: 'Relay cifrado de extremo a extremo',
      d: 'Despliega el relay en tu propio servidor con un clic y conéctate al NAS de casa o a máquinas de la red de la oficina sin IP pública. El relay solo reenvía datos cifrados.',
      you: 'Tu equipo',
      relay: 'Tu relay',
      home: 'Red interna',
    },
  },
  platforms: {
    title: 'Un solo panel para todos tus equipos',
    mac: { t: 'macOS', d: 'Nativo en Apple Silicon e Intel' },
    win: { t: 'Windows', d: 'En la bandeja del sistema, x64 y ARM64' },
    wsl: { t: 'WSL 2', d: 'Desarrollo remoto y monitorización de GPU' },
  },
  faq: {
    title: 'Preguntas frecuentes',
    items: [
      {
        q: '¿Tengo que instalar algo en el servidor?',
        a: 'No. SSHPanel usa solo los protocolos estándar SSH y SFTP, y no deja ningún proceso residente en el servidor. Solo si quieres acceder por Relay a una máquina interna sin IP pública necesitarás ejecutar en ella sp-node, un nodo ligero y opcional.',
      },
      {
        q: '¿Dónde se guardan mis contraseñas y claves privadas?',
        a: 'Todo se guarda cifrado en el archivo vault.enc de tu propio equipo. Nada se sube a la nube, y no depende de ~/.ssh ni del llavero del sistema.',
      },
      {
        q: '¿Y si olvido la contraseña maestra?',
        a: 'No se puede recuperar. La contraseña maestra nunca se almacena y no hay puertas traseras: precisamente por eso el Vault es seguro. Te recomendamos guardarla en un gestor de contraseñas de confianza.',
      },
      {
        q: '¿Puedo usarlo junto con Clash / Surge?',
        a: 'Sí. Activa «Saltar el TUN local» en un host y sus conexiones SSH saldrán directamente por la interfaz física, mientras el resto del tráfico sigue pasando por tu proxy.',
      },
      {
        q: '¿Puede un AI Agent acceder a mis claves privadas?',
        a: 'No. El agente solo puede pedir firmas de un solo uso; la clave privada nunca sale de la memoria del Vault. Si el Vault se bloquea o apagas el interruptor general de IA, todas las llamadas a sp dejan de funcionar al instante.',
      },
      {
        q: '¿Qué sistemas son compatibles?',
        a: 'La app de escritorio funciona en macOS (Apple Silicon / Intel) y Windows (x64 / ARM64). En cuanto a los servidores, basta con que acepten SSH: sirve cualquier distribución de Linux.',
      },
    ],
  },
  cta: {
    title: 'Esta noche, pon orden en tus servidores.',
    subtitle: 'Descarga gratis e importa tus hosts en minutos.',
  },
  footer: {
    tagline: 'Tus servidores, organizados por lo que ejecutan',
    rights: 'Todos los derechos reservados.',
    language: 'Idioma',
  },
  mock: {
    workbench: 'Panel',
    hosts: 'Hosts',
    vault: 'Vault',
    agent: 'AI Agent',
    relay: 'Relay',
    search: 'Buscar servicios, hosts, comandos…',
    groupBlog: 'Blog personal',
    groupCrawler: 'Scrapers',
    running: 'Activo',
    stopped: 'Detenido',
    restarting: 'Reiniciando',
    restart: 'Reiniciar',
    logs: 'Logs',
    pulled: 'Pull hace 2 min',
    reloaded: 'nginx -t OK · Recargado',
    locked: 'Vault bloqueado',
    agentOk: 'sp ssh prod autorizado',
    files: 'Archivos',
  },
};

export default es;

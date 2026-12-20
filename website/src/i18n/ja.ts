import type { Dict } from './zh';

const ja: Dict = {
  htmlLang: 'ja',
  langName: '日本語',
  meta: {
    title: 'SSHPanel — サービス単位で整理する、サーバーワークベンチ',
    description:
      'サーバーへのインストール不要、SSH だけで動く GUI 運用ワークベンチ。パスワードと秘密鍵はローカルの暗号化 Vault で管理し、AI Agent も鍵を渡さず安全に接続。macOS と Windows に対応。',
  },
  nav: {
    features: '機能',
    security: 'セキュリティ',
    agent: 'AI Agent',
    network: 'ネットワーク',
    faq: 'FAQ',
    download: 'ダウンロード',
  },
  hero: {
    badge: 'NEW：エンドツーエンド暗号化 Relay と Windows 版',
    titleA: 'サーバーを、',
    titleB: 'サービスで整理する。',
    subtitle:
      '各マシンに散らばった Nginx、PM2、Systemd、Git、データベース、コンテナを、ひとつのワークベンチに集約。再起動も設定変更もログ確認もワンクリック。もうコマンドを覚える必要はありません。',
    dlMac: 'macOS 版をダウンロード',
    dlWin: 'Windows 版をダウンロード',
    note: 'サーバーへのインストール不要 · SSH のみ · 認証情報はあなたの PC だけに',
  },
  trust: ['サーバー側インストール不要', 'Argon2id + AES-256-GCM', 'アカウント不要 · クラウド同期なし', 'Go ネイティブ · 単一プロセスで常駐'],
  features: {
    eyebrow: '機能',
    title: '日々の運用を、すべてボタンひとつに',
    subtitle: 'よく使う操作は UI に。たまの作業は、すぐ呼び出せるコンテキスト対応ターミナルで。',
    workbench: {
      t: 'ワークベンチとサービスグループ',
      d: 'ホストをまたいでサービスをカードで一覧。「個人ブログ」「クローラー」「本番コア」のようにグループ分けすれば、どのサービスがどのマシンのどのディレクトリで、いまどんな状態かがひと目でわかります。',
    },
    nginx: {
      t: 'Nginx 設定をブロック単位で',
      d: '.conf を listen、SSL、Location などのブロックに自動分割し、ブロックごとにワンクリックで有効・無効を切り替え。保存前に nginx -t を自動実行し、失敗すれば即ロールバック。',
    },
    sftp: { t: 'SFTP ファイル管理', d: 'ドラッグ＆ドロップで転送、ディレクトリのブックマーク、その場で編集。巨大なログは末尾だけを読み込み。' },
    services: { t: 'Systemd と PM2', d: 'ステータス表示、起動・停止・再起動、リアルタイムログ。Unit 設定もブロック単位で確認。' },
    git: { t: 'Git デプロイ', d: 'Vault の秘密鍵を一時的にフォワードして pull。鍵はサーバーに一切残さず、pull 後の再起動まで連動。' },
    db: { t: 'データベース', d: 'MySQL、PostgreSQL、MongoDB、Redis クライアントを内蔵。すべて同じ SSH トンネル経由。' },
    docker: { t: 'コンテナ', d: 'コンテナ、イメージ、Compose 構成を一覧表示。起動・停止、ログ、Shell へのアクセスも。' },
    monitor: { t: 'パフォーマンス監視', d: 'CPU、メモリ、ディスク、ネットワーク、GPU をリアルタイムにグラフ化。プロセスもワンクリックで終了。' },
    palette: {
      t: '⌘K コマンドパレット + コンテキストターミナル',
      d: 'どこからでもグローバル検索を呼び出し。ディレクトリやサービスカードからターミナルを開けば、該当パスへ自動で cd。',
    },
    more: 'さらに対応',
  },
  security: {
    eyebrow: 'セキュリティ',
    title: '認証情報は、あなたの PC だけのもの',
    subtitle: '~/.ssh ともシステムのキーチェーンとも独立した暗号化 Vault。アカウントも、クラウドも、バックドアもありません。',
    points: [
      { t: '強固な暗号化', d: 'マスターパスワードから Argon2id で鍵を導出し、パスワード・秘密鍵・Git 認証情報をまとめて AES-256-GCM で暗号化。ローカルの vault.enc に保存します。' },
      { t: '自動ロック', d: '15 分間操作がなければ自動でロックし、メモリ上の鍵データも消去。' },
      { t: '秘密鍵は外に出さない', d: 'Git の pull や踏み台接続は一時的な Agent フォワードで署名。秘密鍵がサーバーに書き込まれることはありません。' },
      { t: '設定変更にもセーフティネット', d: '編集前に /tmp へ自動バックアップ。検証に失敗すれば自動でロールバックし、危険な操作には再確認を求めます。' },
    ],
    mock: {
      title: 'Vault はロック中',
      hint: 'マスターパスワードで解除',
      unlock: 'ロック解除',
      autoLock: '自動ロック',
    },
  },
  agent: {
    eyebrow: 'AI Agent',
    title: 'AI をサーバーへ。ただし、鍵は渡さない。',
    subtitle:
      'Claude Code、Cursor、Codex などの Agent は、付属の CLI「sp」でサーバーに接続。接続のたびにあなたの承認が必要で、秘密鍵やパスワードが AI に渡ることはありません。',
    points: [
      { t: 'その場限りの承認', d: '接続ごとに短命な socket を生成。署名は最大 2 回、15 秒後に自動で破棄されます。' },
      { t: '平文の漏えいゼロ', d: 'ワンタイムの SSH_ASKPASS チケットと、一時ファイルを使わないフィンガープリント検証。AI からは認証情報が一切見えません。' },
      { t: '完全な互換性', d: 'sp ssh、sp scp、rsync -e "sp ssh" がそのまま使え、Agent 側の追加対応は不要です。' },
    ],
    term: {
      prompt: 'prod の nginx の最近のエラーを確認して',
      authorized: 'SSHPanel で承認済み · 残り署名 1/2 · 14 秒後に破棄',
    },
    approve: {
      title: 'AI Agent の接続リクエスト',
      desc: 'Claude Code が sp ssh で接続しようとしています',
      deny: '拒否',
      allow: '今回のみ許可',
    },
  },
  network: {
    eyebrow: 'ネットワーク',
    title: 'どこからでもつながる。どうつないでも安全。',
    subtitle: 'プロキシを使ったままでも直結。グローバル IP がなくてもリモート接続。',
    tun: {
      t: 'ローカルの TUN を迂回',
      d: '実際の物理 NIC を自動で検出して送信をバインドし、独立した DNS 解決と組み合わせることで、Clash や Surge などの utun 仮想 NIC や Fake-IP の影響を受けません。',
      proxy: 'プロキシ utun',
      direct: '物理 NIC で直結',
    },
    relay: {
      t: 'エンドツーエンド暗号化 Relay',
      d: 'ワンクリックで自分のサーバーに中継をデプロイ。自宅の NAS も社内ネットワークのマシンも、グローバル IP なしで接続できます。中継が扱うのは暗号文だけです。',
      you: 'あなたの PC',
      relay: 'セルフホスト中継',
      home: '社内・自宅のマシン',
    },
  },
  platforms: {
    title: 'ひとつのワークベンチを、すべての PC で',
    mac: { t: 'macOS', d: 'Apple Silicon と Intel にネイティブ対応' },
    win: { t: 'Windows', d: 'システムトレイに常駐、x64 と ARM64' },
    wsl: { t: 'WSL 2', d: 'リモート開発と GPU 監視' },
  },
  faq: {
    title: 'よくある質問',
    items: [
      {
        q: 'サーバーに何かインストールする必要はありますか？',
        a: 'いいえ。SSHPanel は標準の SSH と SFTP プロトコルだけを使い、サーバー上で常駐プログラムを動かすことはありません。グローバル IP のない社内マシンに Relay 経由でアクセスしたい場合のみ、そのマシンでオプションの軽量ノード sp-node を実行します。',
      },
      {
        q: 'パスワードや秘密鍵はどこに保存されますか？',
        a: 'すべて暗号化され、お使いの PC 上の vault.enc ファイルに保存されます。クラウドには一切アップロードせず、~/.ssh やシステムのキーチェーンにも依存しません。',
      },
      {
        q: 'マスターパスワードを忘れたら？',
        a: '復元はできません。マスターパスワードは保存されず、バックドアも存在しません。それこそが Vault の安全性の前提です。信頼できるパスワードマネージャーに保管しておくことをおすすめします。',
      },
      {
        q: 'Clash / Surge と同時に使えますか？',
        a: 'はい。ホストごとに「ローカルの TUN を迂回」を有効にすると、SSH 接続は物理 NIC を直接通り、それ以外の通信はこれまでどおりプロキシを経由します。',
      },
      {
        q: 'AI Agent に秘密鍵を取得されることはありますか？',
        a: 'ありません。Agent が要求できるのはワンタイムの署名だけで、秘密鍵は常に Vault のメモリ内にとどまります。Vault をロックするか AI のマスタースイッチをオフにすれば、すべての sp 呼び出しは即座に無効になります。',
      },
      {
        q: '対応 OS は？',
        a: 'デスクトップアプリは macOS（Apple Silicon / Intel）と Windows（x64 / ARM64）に対応。管理対象のサーバーは SSH でログインできれば OK で、Linux ディストリビューションならどれでも使えます。',
      },
    ],
  },
  cta: {
    title: '今夜、サーバーをすっきり整理しよう。',
    subtitle: '無料でダウンロード。ホストの取り込みは数分で完了。',
  },
  footer: {
    tagline: 'サービス単位で整理する、サーバーワークベンチ',
    rights: 'All rights reserved.',
    language: '言語',
  },
  mock: {
    workbench: 'ワークベンチ',
    hosts: 'ホスト',
    vault: 'Vault',
    agent: 'AI Agent',
    relay: 'Relay',
    search: 'サービス・ホスト・コマンドを検索…',
    groupBlog: '個人ブログ',
    groupCrawler: 'クローラー',
    running: '実行中',
    stopped: '停止',
    restarting: '再起動中',
    restart: '再起動',
    logs: 'ログ',
    pulled: '2 分前に pull 済み',
    reloaded: 'nginx -t OK · リロード済み',
    locked: 'Vault はロック中',
    agentOk: 'sp ssh prod 承認済み',
    files: 'ファイル',
  },
};

export default ja;

# SSHPanel 官网

Astro 5 静态站点，8 种语言（zh 默认 `/`，其余 `/en/` `/ja/` `/ko/` `/fr/` `/es/` `/pt/` `/ru/`）。

```bash
npm install
npm run dev      # http://localhost:4321
npm run build    # 输出到 dist/，可直接部署到 Cloudflare Pages / Vercel / GitHub Pages
```

- 文案：`src/i18n/<locale>.ts`（以 `zh.ts` 为准，其他语言类型校验必须与之结构一致）
- 下载地址 / 版本号：`src/config.ts`
- 站点域名（用于 canonical / hreflang）：`astro.config.mjs` 的 `site`
- 设计变量：`src/styles/global.css`

> 需 Node ≥ 18.17；当前锁定 Astro 5（Astro 7 要求 Node ≥ 22.23）。

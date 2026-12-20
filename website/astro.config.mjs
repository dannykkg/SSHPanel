// @ts-check
import { defineConfig } from 'astro/config';

const site = process.env.SITE_URL || 'https://dannykkg.github.io';
const base = process.env.BASE_PATH || '/';

export default defineConfig({
  site,
  base,
  i18n: {
    defaultLocale: 'zh',
    locales: ['zh', 'en', 'ja', 'ko', 'fr', 'es', 'pt', 'ru'],
    routing: { prefixDefaultLocale: false },
  },
});

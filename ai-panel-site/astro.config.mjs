// @ts-check
import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';

const SITE = 'https://docs.ai.dtok.io';
const GITHUB = 'https://github.com/ai-dashboad/ai-panel';

// https://astro.build/config
export default defineConfig({
  site: SITE,
  output: 'static',
  trailingSlash: 'always',
  build: { format: 'directory', inlineStylesheets: 'auto' },
  compressHTML: true,
  prefetch: { prefetchAll: false, defaultStrategy: 'hover' },
  integrations: [
    starlight({
      title: 'AI Panel',
      description:
        'Open-source, turnkey self-hosted AI API gateway: deploy one OpenAI / Anthropic-compatible endpoint. Bring upstream keys, set custom pricing rules, manage quota packs and budgets, and meter every customer key, quota and usage.',
      logo: { src: './src/assets/logo.svg', alt: 'AI Panel' },
      favicon: '/favicon.svg',
      defaultLocale: 'root',
      locales: {
        root: { label: 'English', lang: 'en' },
        zh: { label: '简体中文', lang: 'zh-CN' },
      },
      social: [{ icon: 'github', label: 'GitHub', href: GITHUB }],
      editLink: { baseUrl: `${GITHUB}/edit/main/ai-panel-site/` },
      customCss: [
        '@fontsource-variable/inter',
        '@fontsource-variable/jetbrains-mono',
        './src/styles/tokens.css',
        './src/styles/banner.css',
        './src/styles/docs.css',
      ],
      components: {
        SocialIcons: './src/components/docs/SocialIcons.astro',
        Footer: './src/components/docs/Footer.astro',
      },
      expressiveCode: {
        themes: ['github-dark-dimmed', 'github-light'],
        styleOverrides: {
          borderRadius: '10px',
          codeFontFamily: "'JetBrains Mono Variable', ui-monospace, SFMono-Regular, Menlo, Consolas, monospace",
          codeFontSize: '0.84rem',
        },
      },
      sidebar: [
        {
          label: 'Getting started',
          translations: { 'zh-CN': '快速上手' },
          items: ['docs', 'docs/quick-start', 'docs/deploy', 'docs/configuration'],
        },
        {
          label: 'Connect clients',
          translations: { 'zh-CN': '接入客户端' },
          items: [
            'docs/claude-code',
            'docs/cursor',
            'docs/codex',
            'docs/openai-sdk',
            'docs/curl',
          ],
        },
        {
          label: 'Guides',
          translations: { 'zh-CN': '使用指南' },
          items: [
            'docs/providers',
            'docs/users-keys-billing',
            'docs/payments',
            'docs/console-tour',
          ],
        },
        {
          label: 'Operations',
          translations: { 'zh-CN': '运维' },
          items: [
            'docs/upgrading',
            'docs/backup-restore',
            'docs/security',
            'docs/troubleshooting',
          ],
        },
        {
          label: 'Reference',
          translations: { 'zh-CN': '参考' },
          items: ['docs/api-reference', 'docs/changelog'],
        },
      ],
      head: [
        { tag: 'meta', attrs: { property: 'og:image', content: `${SITE}/og.png` } },
        { tag: 'meta', attrs: { property: 'og:image:width', content: '1200' } },
        { tag: 'meta', attrs: { property: 'og:image:height', content: '630' } },
        { tag: 'meta', attrs: { name: 'twitter:card', content: 'summary_large_image' } },
        { tag: 'meta', attrs: { name: 'twitter:image', content: `${SITE}/og.png` } },
        { tag: 'meta', attrs: { name: 'theme-color', content: '#5865f2' } },
        { tag: 'link', attrs: { rel: 'icon', href: '/favicon-32.png', type: 'image/png', sizes: '32x32' } },
        { tag: 'link', attrs: { rel: 'apple-touch-icon', href: '/apple-touch-icon.png' } },
        { tag: 'script', attrs: { src: '/lang-suggest.js', defer: true } },
      ],
    }),
  ],
});

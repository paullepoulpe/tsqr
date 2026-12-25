import { defineConfig } from 'vitepress'

export default defineConfig({
  title: 'tsqr',
  description: 'Write JavaScript and TypeScript lint rules and codemods in Go or Rust.',
  base: '/tsqr/',
  head: [['link', { rel: 'icon', href: '/tsqr/mark.svg' }]],
  themeConfig: {
    logo: '/mark.svg',
    search: { provider: 'local' },
    socialLinks: [{ icon: 'github', link: 'https://github.com/paullepoulpe/tsqr' }],
    nav: [
      {text: 'Go', link: '/go'}, {text: 'Rust', link: '/rust'},
      {text: 'safety-web', link: 'https://paullepoulpe.github.io/safety-web/'}
    ],
    sidebar: [
      { text: 'Start here', items: [
        {text: 'Overview', link: '/'}, {text: 'Go or Rust?', link: '/choose'},
        {text: 'First rule in Go', link: '/go'}, {text: 'First rule in Rust', link: '/rust'}
      ]},
      { text: 'Core concepts', items: [
        {text: 'Patterns and captures', link: '/patterns'}, {text: 'Matchers', link: '/matchers'},
        {text: 'Scope and imports', link: '/imports'}, {text: 'Type evidence', link: '/types'},
        {text: 'Rules and findings', link: '/rules'}, {text: 'Templates and patches', link: '/edits'}
      ]},
      { text: 'Guides', items: [
        {text: 'Migrate an API', link: '/migrate'}, {text: 'Scan a project', link: '/projects'},
        {text: 'Build a linter', link: '/linter'}, {text: 'Test a rule', link: '/testing'}
      ]},
      { text: 'Reference', items: [
        {text: 'Go API', link: '/go-api'}, {text: 'Rust API', link: '/rust-api'},
        {text: 'Command line', link: '/cli'}
      ]}
    ]
  }
})

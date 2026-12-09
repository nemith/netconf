import {themes} from 'prism-react-renderer';

/** @type {import('@docusaurus/types').Config} */
const config = {
  title: 'netconf',
  tagline: 'NETCONF for Go',
  favicon: 'img/favicon.svg',
  url: 'https://nemith.io',
  baseUrl: '/netconf/',
  trailingSlash: true,
  organizationName: 'nemith',
  projectName: 'netconf',
  onBrokenLinks: 'throw',
  markdown: {
    mermaid: true,
    hooks: {
      onBrokenMarkdownLinks: 'throw',
    },
  },
  themes: ['@docusaurus/theme-mermaid'],
  presets: [
    ['classic', {
      docs: {
        routeBasePath: '/',
        sidebarPath: './sidebars.js',
        editUrl: 'https://github.com/nemith/netconf/edit/main/website/',
      },
      blog: false,
      theme: {
        customCss: './src/css/custom.css',
      },
    }],
  ],
  themeConfig: {
    metadata: [
      {name: 'go-import', content: 'nemith.io/netconf git https://github.com/nemith/netconf'},
      {
        name: 'go-source',
        content: 'nemith.io/netconf https://github.com/nemith/netconf https://github.com/nemith/netconf/tree/main{/dir} https://github.com/nemith/netconf/blob/main{/dir}/{file}#L{line}',
      },
    ],
    colorMode: {
      respectPrefersColorScheme: true,
    },
    navbar: {
      title: 'netconf',
      logo: {
        alt: '',
        src: 'img/favicon.svg',
      },
      items: [
        {type: 'docSidebar', sidebarId: 'guide', label: 'Documentation', position: 'left'},
        {href: 'https://pkg.go.dev/nemith.io/netconf', label: 'Go reference', position: 'right'},
        {href: 'https://github.com/nemith/netconf', label: 'GitHub', position: 'right'},
      ],
    },
    footer: {
      style: 'dark',
      links: [
        {title: 'Learn', items: [
          {label: 'Quick start', to: '/quick-start'},
          {label: 'RPCs and XML', to: '/rpcs'},
        ]},
        {title: 'Reference', items: [
          {label: 'Go packages', href: 'https://pkg.go.dev/nemith.io/netconf'},
          {label: 'Source and issues', href: 'https://github.com/nemith/netconf'},
        ]},
      ],
      copyright: 'NETCONF for Go · nemith.io/netconf',
    },
    prism: {
      theme: themes.github,
      darkTheme: themes.dracula,
      additionalLanguages: ['go', 'bash'],
    },
  },
};

export default config;

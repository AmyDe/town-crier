export interface PageMetadata {
  title: string;
  description: string;
  url: string;
}

function escapeHtml(value: string): string {
  return value.replaceAll('&', '&amp;').replaceAll('"', '&quot;').replaceAll('<', '&lt;');
}

/**
 * Returns the app shell with its title, description and Open Graph tags replaced by the page's own,
 * and a canonical link added. Throws if the shell lacks any tag that it must replace.
 */
export function applyPageMetadata(shell: string, { title, description, url }: PageMetadata): string {
  const replacements: [tag: string, pattern: RegExp, replacement: string][] = [
    ['<title>', /<title>[^<]*<\/title>/, `<title>${escapeHtml(title)}</title>`],
    ...(
      [
        ['name="description"', description],
        ['property="og:title"', title],
        ['property="og:description"', description],
        ['property="og:url"', url],
      ] as const
    ).map(([selector, content]): [string, RegExp, string] => [
      selector,
      new RegExp(`<meta ${selector} content="[^"]*" />`),
      `<meta ${selector} content="${escapeHtml(content)}" />`,
    ]),
    ['</head>', /<\/head>/, `<link rel="canonical" href="${escapeHtml(url)}"></head>`],
  ];

  return replacements.reduce((page, [tag, pattern, replacement]) => {
    if (!pattern.test(page)) {
      throw new Error(`the app shell has no ${tag} to replace`);
    }
    // A function replacement stops "$" in the content from being read as a pattern.
    return page.replace(pattern, () => replacement);
  }, shell);
}

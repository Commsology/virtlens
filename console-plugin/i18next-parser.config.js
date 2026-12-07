const { ExtensionsLexer } = require('./i18n-scripts/lexers');

module.exports = {
  sort: true,
  createOldCatalogs: false,
  keySeparator: false,
  locales: ['en'],
  namespaceSeparator: '~',
  reactNamespace: false,
  defaultNamespace: 'plugin__virtlens',
  // The English text is the key.
  defaultValue: (_locale, _namespace, key) => key,
  input: ['src/**/*.{ts,tsx}', 'console-extensions.json'],
  output: 'locales/$LOCALE/$NAMESPACE.json',
  lexers: {
    ts: ['JavascriptLexer'],
    tsx: ['JsxLexer'],
    json: [ExtensionsLexer],
    default: ['JavascriptLexer'],
  },
};

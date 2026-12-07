import eslint from '@eslint/js';
import tseslint from 'typescript-eslint';
import react from 'eslint-plugin-react';
import reactHooks from 'eslint-plugin-react-hooks';
import globals from 'globals';

export default tseslint.config(
  { ignores: ['dist/', 'node_modules/', 'i18n-scripts/', '*.config.*'] },
  eslint.configs.recommended,
  tseslint.configs.recommended,
  reactHooks.configs.flat.recommended,
  {
    files: ['src/**/*.{ts,tsx}'],
    plugins: { react },
    rules: {
      ...react.configs.recommended.rules,
      ...react.configs['jsx-runtime'].rules,
      // A plugin must look like the console: PatternFly only, never Carbon.
      'no-restricted-imports': ['error', { patterns: [{ group: ['@carbon/*', 'carbon-components*', 'carbon-components-react*'], message: 'Carbon is for web/. The console plugin uses PatternFly.' }] }],
    },
    languageOptions: { globals: { ...globals.browser, ...globals.jest } },
    settings: { react: { version: 'detect' } },
  },
);

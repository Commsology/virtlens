import '@testing-library/jest-dom';
import { toHaveNoViolations } from 'jest-axe';
import i18n from 'i18next';
import { initReactI18next } from 'react-i18next';
import english from '../locales/en/plugin__virtlens.json';

expect.extend(toHaveNoViolations);

// The console starts i18next and loads each plugin's messages under the namespace
// plugin__<plugin name>. Tests do the same with the English catalogue.
void i18n.use(initReactI18next).init({
  lng: 'en',
  fallbackLng: 'en',
  defaultNS: 'plugin__virtlens',
  ns: ['plugin__virtlens'],
  resources: { en: { plugin__virtlens: english } },
  keySeparator: false,
  nsSeparator: '~',
  interpolation: { escapeValue: false },
});

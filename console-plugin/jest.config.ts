import type { Config } from 'jest';

const config: Config = {
  testEnvironment: 'jsdom',
  transform: { '^.+\\.tsx?$': ['ts-jest', { tsconfig: { jsx: 'react-jsx', esModuleInterop: true, resolveJsonModule: true } }] },
  moduleNameMapper: {
    // PatternFly's components import their style sheets; a test needs none of them.
    '\\.css$': '<rootDir>/src/__mocks__/style.ts',
    // The console provides the SDK at run time; tests use a small stand-in.
    '^@openshift-console/dynamic-plugin-sdk$': '<rootDir>/src/__mocks__/dynamic-plugin-sdk.ts',
  },
  globalSetup: '<rootDir>/jest.global.ts',
  setupFilesAfterEnv: ['<rootDir>/src/test-setup.ts'],
  testMatch: ['<rootDir>/src/**/*.test.{ts,tsx}'],
};

export default config;

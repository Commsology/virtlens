// Builds the harness page from the plugin's own sources, with the plugin's webpack and ts-loader. The console
// SDK is replaced by ./src/sdk.ts. The style sheets the PatternFly components import are left out: the page loads
// PatternFly's own style sheet, of the version the console ships, as the console does. Nothing here is part of
// the plugin's build.
const path = require('path');

module.exports = {
  mode: 'development',
  devtool: false,
  context: __dirname,
  entry: { harness: './src/index.tsx' },
  output: { path: path.resolve(__dirname, 'dist'), filename: '[name].js', publicPath: '/', clean: true },
  resolve: {
    extensions: ['.ts', '.tsx', '.js', '.mjs'],
    alias: { '@openshift-console/dynamic-plugin-sdk$': path.resolve(__dirname, 'src/sdk.ts') },
  },
  module: {
    rules: [
      // A component's own style sheet would be of the installed react-styles, which may be newer than the console's.
      { test: /\.css$/, type: 'asset/source' },
      {
        test: /\.tsx?$/,
        exclude: /node_modules/,
        use: [{ loader: 'ts-loader', options: { transpileOnly: true, configFile: path.resolve(__dirname, 'tsconfig.json') } }],
      },
    ],
  },
  performance: { hints: false },
};

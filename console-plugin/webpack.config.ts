import * as path from 'path';
import type { Configuration } from 'webpack';
import { ConsoleRemotePlugin } from '@openshift-console/dynamic-plugin-sdk-webpack';
import CopyWebpackPlugin from 'copy-webpack-plugin';

const isProd = process.env.NODE_ENV === 'production';

const config: Configuration = {
  mode: isProd ? 'production' : 'development',
  // No regular entry points: the SDK's plugin generates them from package.json.
  entry: {},
  context: path.resolve(__dirname, 'src'),
  output: {
    path: path.resolve(__dirname, 'dist'),
    filename: isProd ? '[name]-bundle-[hash].min.js' : '[name]-bundle.js',
    chunkFilename: isProd ? '[name]-chunk-[chunkhash].min.js' : '[name]-chunk.js',
  },
  resolve: { extensions: ['.ts', '.tsx', '.js', '.jsx'] },
  module: {
    rules: [
      {
        test: /\.tsx?$/,
        exclude: /node_modules|\.test\.tsx?$/,
        use: [{ loader: 'ts-loader', options: { configFile: path.resolve(__dirname, 'tsconfig.json'), transpileOnly: true } }],
      },
    ],
  },
  plugins: [new ConsoleRemotePlugin(), new CopyWebpackPlugin({
      patterns: [
        { from: path.resolve(__dirname, 'locales'), to: 'locales' },
        // The licences of the packages in the bundle, served with the plugin's files.
        { from: path.resolve(__dirname, 'notices', 'third-party-notices.txt'), to: 'third-party-notices.txt' },
      ],
    })],
  devtool: false,
  optimization: { chunkIds: isProd ? 'deterministic' : 'named', minimize: isProd },
};

export default config;

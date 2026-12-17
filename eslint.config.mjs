/**
 * Module dependencies.
 */

import eslint from '@eslint/js';
import svelte from 'eslint-plugin-svelte';
import { globalIgnores } from 'eslint/config';
import globals from "globals";
import svelteParser from "svelte-eslint-parser";
import tseslint from 'typescript-eslint';
import svelteConfig from './svelte.config.js';



/**
 * `ESLint` configuration.
 */

export default tseslint.config([
  eslint.configs.recommended,
  ...tseslint.configs.recommended,
  ...tseslint.configs.strict,
  ...tseslint.configs.stylistic,
  ...svelte.configs["flat/recommended"],
  {
    files: ['**/*.svelte', '**/*.svelte.ts', '**/*.svelte.js'],
    languageOptions: {
      ecmaVersion: 2022,
      sourceType: "module",
      globals: { ...globals.node, ...globals.browser },
      parser: svelteParser,
      parserOptions: {
        parser: tseslint.parser,
        project: './tsconfig.app.json',
        extraFileExtensions: ['.svelte'],
        svelteConfig
      },
    },
  },
  {
    rules: {
      "@typescript-eslint/no-non-null-assertion": "off",
    },
  },
  globalIgnores([
    'eslint.config.mjs',
    'svelte.config.js',
    'vite.config.ts',
    'dist/**',
    // Vendored third-party agent skills, used as experiment conditions.
    'experiment/conditions/**'
  ])
]);

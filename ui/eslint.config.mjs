// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { defineConfig } from 'eslint/config'
import tseslint from '@electron-toolkit/eslint-config-ts'
import eslintConfigPrettier from '@electron-toolkit/eslint-config-prettier'
import eslintPluginVue from 'eslint-plugin-vue'
import vueParser from 'vue-eslint-parser'

export default defineConfig(
  { ignores: ['**/node_modules', '**/dist', '**/out', '**/.snapshot'] },
  tseslint.configs.recommended,
  eslintPluginVue.configs['flat/recommended'],
  {
    files: ['**/*.vue'],
    languageOptions: {
      parser: vueParser,
      parserOptions: {
        ecmaFeatures: {
          jsx: true
        },
        extraFileExtensions: ['.vue'],
        parser: tseslint.parser
      }
    }
  },
  {
    files: ['**/*.{ts,mts,tsx,vue}'],
    rules: {
      'vue/require-default-prop': 'off',
      'vue/multi-word-component-names': 'off',
      'vue/block-lang': [
        'error',
        {
          script: {
            lang: 'ts'
          }
        }
      ]
    }
  },
  {
    // A tooltip is drawn by AppTooltipHost from data-tip; a native title shows the browser's own
    // box instead. Plain HTML tags are the lowercase names without a hyphen; a component's own
    // title prop stays allowed.
    files: ['**/*.vue'],
    rules: {
      'vue/no-restricted-static-attribute': [
        'error',
        {
          key: 'title',
          element: '/^[a-z][a-z0-9]*$/',
          message: 'Use v-tip instead of a native title.'
        }
      ],
      'vue/no-restricted-v-bind': [
        'error',
        {
          argument: 'title',
          element: '/^[a-z][a-z0-9]*$/',
          message: 'Use v-tip instead of a native title.'
        }
      ]
    }
  },
  eslintConfigPrettier
)

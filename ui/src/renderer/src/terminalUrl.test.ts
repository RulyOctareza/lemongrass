// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { test } from 'node:test'
import assert from 'node:assert/strict'
import { SCHEMED_URL, bareHostUrls, webUrlOf } from './terminalUrl.ts'

function schemed(line: string): string | undefined {
  return SCHEMED_URL.exec(line)?.[0]
}

function bare(line: string): string[] {
  return bareHostUrls(line).map((m) => m.text)
}

test('schemed URLs are found without trailing punctuation', () => {
  assert.equal(schemed('see https://example.com/docs.'), 'https://example.com/docs')
  assert.equal(schemed('(http://a.b/c?d=1)'), 'http://a.b/c?d=1')
  assert.equal(schemed('`https://x.io/y`'), 'https://x.io/y')
  assert.equal(schemed('Visit HTTPS://EXAMPLE.COM, then'), 'HTTPS://EXAMPLE.COM')
  assert.equal(schemed('ftp://host/file'), undefined)
})

test('bare localhost and IPv4 with a port are found', () => {
  assert.deepEqual(bare('Local: localhost:5173/'), ['localhost:5173'])
  assert.deepEqual(bare('on 127.0.0.1:8080/api/v1.'), ['127.0.0.1:8080/api/v1'])
  assert.deepEqual(bare('a localhost:1 and 10.0.0.2:22'), ['localhost:1', '10.0.0.2:22'])
  assert.equal(bareHostUrls('  localhost:3000')[0]?.index, 2)
})

test('schemed URLs, file names, bare domains and hosts without a port are not bare hosts', () => {
  for (const line of [
    'http://localhost:3000/x',
    'edit main.go and README.md',
    'example.com is a domain',
    'ssh user@localhost:22',
    'localhost alone',
    'a.localhost:3000',
    'localhost:3000abc'
  ]) {
    assert.deepEqual(bare(line), [], line)
  }
})

test('bare hosts open as http', () => {
  assert.equal(webUrlOf('localhost:5173'), 'http://localhost:5173')
  assert.equal(webUrlOf('https://a.b'), 'https://a.b')
})

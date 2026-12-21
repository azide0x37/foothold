#!/usr/bin/env node
// The installed hook is a standalone copy. Never run programs from the pushed tree.
'use strict';
const { execFileSync } = require('node:child_process');
const { createHash } = require('node:crypto');
const { chmodSync, readFileSync, writeFileSync } = require('node:fs');
const { basename } = require('node:path');
const { isUtf8 } = require('node:buffer');

const git = (...args) => execFileSync('git', ['--no-replace-objects', ...args], {
  stdio: ['ignore', 'pipe', 'ignore'], maxBuffer: 32 << 20,
});
const text = (...args) => git(...args).toString('utf8').trim();
const reviewed = new Map([
  ['docs/foothold.svg', 'c32e0be8eda67b128bad5dd2dd33253c36f501232618ac195090e651859c59c7'],
  ['internal/portal/web/mark.svg', 'f6603b7493c2ad2902f170eb45f280bc1218ac7c19ed89ac624793d5666536f0'],
  ['docs/handoff.png', '2c38b004c83e719ae93ca559cd60d119ed07f2f2799af9344469e0cccc7306df'],
  ['docs/home.png', 'aecc74b47a8663f030cd78f1ccf736e22528c97f52077866a7818fbee262856a'],
  ['docs/portal.png', '8950401ee2ce83b80f6505bee2201dd5337f817c621baf4e6d5a0416b0248c6f'],
  ['docs/sharing.png', '3a196213307e266e72aec5821a2ba6136e0a3400be2c0c64b4d0237fb6997753'],
]);

function refuse(path, reason) {
  // Paths only. Never include matching lines, command output or the remote URL.
  console.error('Foothold blocked ' + JSON.stringify(path) + ' (' + reason + ').');
  process.exit(1);
}

function inspect(path, bytes) {
  if (reviewed.has(path) && createHash('sha256').update(bytes).digest('hex') === reviewed.get(path)) return;
  if (/^(dist|kit|out)\/|(^|\/)(bootfs|node_modules)(\/|$)|(^|\/)(\.env(\..*)?|\.owner-.*|original-user-data|card\.html|foothold-(status\.txt|reset)|(?:owner|foothold|tunnel|setup|ota)\.json)$/i.test(path) ||
      /\.(conf|nmconnection|key|pem|ovpn|p12|pfx|ppk|pcapng?|raw|iso|img(?:\..*)?|zip|gz|bz2|xz|tar|rar|7z|zst|pdf|heic|svg|png|jpe?g|gif|bmp|tiff?|avif|webp|mov|mp4)$/i.test(path)) {
    refuse(path, 'private file or unreviewed media');
  }
  if (!isUtf8(bytes) || bytes.includes(0) || bytes.subarray(0,5).toString() === '%PDF-') {
    refuse(path, 'binary file');
  }
  let source = bytes.toString('utf8');
  if (path === 'internal/config/config_test.go') {
    const fixture = 'PrivateKey = ' + Buffer.alloc(32, 1).toString('base64');
    source = source.split('\n').filter(line => line !== fixture).join('\n');
  }
  if (/-----BEGIN (?:[A-Z0-9 ]+ )?PRIVATE KEY-----|(?:privatekey|presharedkey|signingkey|unifi_api_key)["'\s]*[=:]["'\s]*[a-z0-9+/_-]{24,}|github_pat_[\w]{30,}|gh[pousr]_[a-z0-9]{30,}|data:image\/[^,\s]+;base64,[a-z0-9+/]{32,}|"password"\s*:\s*"[^"]+"|^version https:\/\/git-lfs\.github\.com\/spec/im.test(source)) {
    refuse(path, 'possible credential, embedded image or LFS pointer');
  }
}

// Scan outgoing history, including commits deleted or reverted at the tip.
// Reuse inspections only for the same blob at the same path.
const seen = new Set();
function scan(tip, old) {
  if (!/^(?:[a-f0-9]{40}|[a-f0-9]{64})$/.test(tip)) refuse('ref', 'invalid object ID');
  if (/^0+$/.test(tip)) return;
  if (text('rev-parse', '--is-shallow-repository') !== 'false') refuse('history', 'need a full clone');
  while (text('cat-file', '-t', tip) === 'tag') {
    const tag = git('cat-file', 'tag', tip);
    inspect('tag', tag);
    tip = /^object ([a-f0-9]{40,64})\n/.exec(tag.toString())[1];
  }
  if (text('cat-file', '-t', tip) !== 'commit') refuse('ref', 'expected commit');
  const args = ['rev-list', tip];
  // The pre-public history has retired screenshots. Skip only those exact
  // ancestors, never new commits that restore an old image.
  const baseline = '1c1194a9788f574dfe50f00b6bf03eac377da828';
  try {
    git('cat-file', '-e', baseline);
    args.push('^' + baseline);
  } catch { /* Standalone repository. Scan from its root. */ }
  if (old && !/^0+$/.test(old)) {
    try {
      args.push('^' + text('rev-parse', '--verify', '--end-of-options', old + '^{commit}'));
    } catch { /* Unknown remote base. Inspect all reachable commits. */ }
  }
  for (const sha of text(...args).split('\n').filter(Boolean)) {
    inspect('commit ' + sha.slice(0, 12), git('cat-file', 'commit', sha));
    const tree = git('ls-tree', '-rlz', sha);
    if (!isUtf8(tree)) refuse('tree', 'non-UTF-8 path');
    for (const entry of tree.toString().split('\0').filter(Boolean)) {
      const [_, mode, id, size, path] = /^(\d+) blob ([a-f0-9]+) +(\d+)\t(.+)$/s.exec(entry) || [];
      if (!id || !/^100(644|755)$/.test(mode) || Number(size) > (2 << 20)) refuse(path || 'tree', 'oversized or non-regular file');
      if (seen.has(id + path)) continue;
      inspect(path, git('cat-file', 'blob', id));
      seen.add(id + path);
    }
  }
}

try {
  if (basename(__filename) === 'pre-push') {
    for (const line of readFileSync(0, 'utf8').split('\n').filter(Boolean)) {
      const [, tip, , old] = line.split(' ');
      scan(tip, old);
    }
  } else if (process.argv[2] === '--install') {
    if (text('config', '--get', '--default', '', 'core.hooksPath')) refuse('hooks', 'custom hooks directory');
    const hook = text('rev-parse', '--git-path', 'hooks/pre-push');
    writeFileSync(hook, readFileSync(__filename), { flag: 'wx', mode: 0o700 });
    chmodSync(hook, 0o700);
    console.log('Installed the private-file guard at ' + hook);
  } else {
    scan(text('rev-parse', '--verify', 'HEAD'));
  }
} catch (err) {
  refuse('push guard', err.code === 'EEXIST' ? 'existing hook preserved' : 'inspection failed');
}

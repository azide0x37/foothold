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
  // Reviewed CAD exports, Bambu Studio projects and renders for the Pi Zero case.
  ['hardware/pi-zero-case/models/Base-emerald.stl', '74a6ea2e9fa5c5a960c0d06519ee37d39d65baeb4c0c0161a7109ca2dc6a825a'],
  ['hardware/pi-zero-case/models/Base-lime.stl', '9c5c2533171dc467e95bf80ba2ed15c92bcdfb8a1e7f6f7ebae344602aa67cad'],
  ['hardware/pi-zero-case/models/Base-white.stl', 'db2033e42dbf331522f36121dab0acb8ebbfcb3dd5ae843ce3714f9f4418fc22'],
  ['hardware/pi-zero-case/models/Base.stl', '38092e216af181e310faf5625425e4d41e74d08245527aa00440ac69a4684388'],
  ['hardware/pi-zero-case/models/Cable-fit-test.stl', '5206cf29e7ffea81d93623d129cef9e8b4ab97ad7622147a5b1816c0e84f7a4a'],
  ['hardware/pi-zero-case/models/Lid-emerald.stl', 'a2609f7d0f27df22da140494ce3cf34a2e6bfb97f8305707211204e4e7462001'],
  ['hardware/pi-zero-case/models/Lid-lime.stl', 'b17f46a739817e1631433dfc33d764f62dfd81b01417484b4a9c5694ceff76fd'],
  ['hardware/pi-zero-case/models/Lid-white.stl', 'f19b06e2fc20e1d7c1ebb7ccd439f718e0b443045f73f40e66a58f21156f630d'],
  ['hardware/pi-zero-case/models/Lid.stl', '1e3d007a3925ad4a1a453aa3449f591fe38a43d38b6ee124991e220c9986777f'],
  ['hardware/pi-zero-case/prints/Foothold-AMS-0.2.3mf', 'd3573527724fd74cda691caa5be8ae66f51a952e395aa41975a5ceb52466963d'],
  ['hardware/pi-zero-case/prints/Foothold-AMS-0.4.3mf', 'ddc8cc92534cf45b80e8df554d3a6b15b10019ab2a98d4ee0ac7d1a64d3be7b0'],
  ['hardware/pi-zero-case/prints/Foothold-Mono-0.2.3mf', '9fd413361f7b5deff235e10f806ad7c9012748359981ae9e4a069e5413f835c0'],
  ['hardware/pi-zero-case/prints/Foothold-Mono-0.4.3mf', '7a52bd4e3ed5ab49655b59cb10455682432a1357a54ec6ab39d0d00141f77396'],
  ['hardware/pi-zero-case/views/back.jpg', '0f32e1c927e223de59d9ab7739350adbacac17abe8374ce3208a7560393c3990'],
  ['hardware/pi-zero-case/views/detail.jpg', 'b4b1cd318a34e5163cdeee519b8c04912f22ee9ce6092c7d539aaa0864e16764'],
  ['hardware/pi-zero-case/views/hero.jpg', 'e2ebd0fef39fb5c2157593b1b2b976d784a4fb1a0cfc2b146caaeca1d33091c3'],
  ['hardware/pi-zero-case/views/inside.jpg', 'a040ea9066bf3a4e0ddfa5904b15a3dd7bfe9e76a174cdbc09629891291d0258'],
  ['hardware/pi-zero-case/views/mono.jpg', '3b49eace8d9489888ca1063b148c4db171edd859af1fc712a4696e9f534f3572'],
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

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
  // Two homes artwork based on the printed case, with no photo metadata.
  ['docs/two-homes.webp', '5462b2cf23c8ab6af091db8f4804261a25d8f91f21f6314c35945b7ea0563f6d'],
  // Fitted three-color plate, raised marks and unmarked shells.
  ['hardware/pi-zero-case/v3/Foothold-Embossed.stl', 'f257db159ff2f0aa2f40d66000b537609a2e894c87398b6b751c4cd2ecadafe7'],
  ['hardware/pi-zero-case/v3/Foothold-Plain-Bottom.stl', '6a01156c553aef720b0d0ad537e031d9caaf0d525fb66d95bb57ff4a6b382b70'],
  ['hardware/pi-zero-case/v3/Foothold-Plain-Top.stl', 'd310eb3aa843e9b8df0cba8001e4ca7bee59223b26f7af73d1d8fee6358dc279'],
  ['hardware/pi-zero-case/v3/Foothold-Trio-A1-mini-0.4.3mf', 'eb4c093a79695ed4fde88bc574d37f2142d9c7266a3361287510076462a100cf'],
  // CAD renders and loopback phone screens with synthetic network names.
  ['docs/foothold-case.jpg', '3d747dd4fb76de200494f16080736daeb752ada2c2eafbe734a246f6348fce15'],
  ['docs/screens/handoff.png', '77c95a2c643c03dac9dd7ce9d3619066038d0f783902ce7373677b6a0147ef19'],
  ['docs/screens/home.png', 'c52263211dc51fdcb77f4633f1677c7ad76b3f14232e7933b9638f01f4f62810'],
  ['docs/screens/portal.png', '804b1f206499f7ad3e9f38843fec82555cbc93f8eddb9ea7f067f9945473dd68'],
  ['docs/screens/sharing.png', '14b3e795dec2530a7216d02bc9697aeee0f49fbf08a7e5291d089edee976e9f1'],
  ['internal/portal/web/case.webp', '4b7ccb569d5f73899eb582c5558df5b1396de82a5207980a4048dfc2ad692853'],
  // Reinforced cable grip, plate-specific projects and interior views.
  ['hardware/pi-zero-case/silk-v2/models/Base-black.stl', '74a6ea2e9fa5c5a960c0d06519ee37d39d65baeb4c0c0161a7109ca2dc6a825a'],
  ['hardware/pi-zero-case/silk-v2/models/Base-lime.stl', '9c5c2533171dc467e95bf80ba2ed15c92bcdfb8a1e7f6f7ebae344602aa67cad'],
  ['hardware/pi-zero-case/silk-v2/models/Base-white.stl', 'db2033e42dbf331522f36121dab0acb8ebbfcb3dd5ae843ce3714f9f4418fc22'],
  ['hardware/pi-zero-case/silk-v2/models/Base.stl', '7a0485cf538660a77b602cf5fea7a4a57bed574c7c2c67f34ce7c632edce8814'],
  ['hardware/pi-zero-case/silk-v2/models/Cable-fit-test.stl', '14dadd26c292e9352b84ea8af7af62fe26146817aef98463bab1e59014f93c48'],
  ['hardware/pi-zero-case/silk-v2/models/Lid-lime.stl', 'd5719d1768789905991159cbd895fb6f71fedc8518a08a89da82b349b87b9736'],
  ['hardware/pi-zero-case/silk-v2/models/Lid-white.stl', 'ee989cf0724019f29e4c66d7c4cb4b6c5ac8337c636f5b2e076b2f9268ce03ae'],
  ['hardware/pi-zero-case/silk-v2/models/Lid.stl', '61e16490eaf2d3cbfdc9e4e973f20c8a2dd967bddab4a3e8a846e7d7165160fb'],
  ['hardware/pi-zero-case/silk-v2/prints/Foothold-Cable-Grip2-Smooth-04.3mf', 'd96c7e03c524d06963f7885cf4937ae4d8e14393639d5de183dfeb4372c492c9'],
  ['hardware/pi-zero-case/silk-v2/prints/Foothold-Grip2-Smooth-AMS-0.2.3mf', '69adf38283ed0acd35e33d8158611d64e903dd199ebcbdc9579da88aaaeae7f3'],
  ['hardware/pi-zero-case/silk-v2/prints/Foothold-Grip2-Smooth-AMS-0.4.3mf', '88a623f6ed76b4e2268d6053ad0713bb026f6d710974bdccc50880f19d67a40a'],
  ['hardware/pi-zero-case/silk-v2/prints/Foothold-Grip2-Smooth-Mono-0.2.3mf', 'b42668df8f94249765cae433e190189e2f9919868f8c51509fc464b62b931413'],
  ['hardware/pi-zero-case/silk-v2/prints/Foothold-Grip2-Smooth-Mono-0.4.3mf', 'ce4df511d4978258835241e4583eb822ba916211f9b69c3f63c58f8714972963'],
  ['hardware/pi-zero-case/silk-v2/prints/Foothold-Grip2-Smooth-Trio-0.2.3mf', '438ceed6ede0b388c3fbd93525b7cdd55392d416cda07bf4be322d715520a3a4'],
  ['hardware/pi-zero-case/silk-v2/prints/Foothold-Grip2-Smooth-Trio-0.4.3mf', '4fd873ddb251ef5ebd2af8c309ca125f8f5922fb0ee99ddb42092ebf523a1de7'],
  ['hardware/pi-zero-case/silk-v2/prints/Foothold-Grip2-Textured-AMS-0.2.3mf', 'c4b99f918fd541cf9816dfc61922510b556a708175f1e27ea428d7fd86301822'],
  ['hardware/pi-zero-case/silk-v2/prints/Foothold-Grip2-Textured-AMS-0.4.3mf', '464a2d919443092243adfaa3d08d28e636e06d7dd6ce59840ee0db59361dcea4'],
  ['hardware/pi-zero-case/silk-v2/prints/Foothold-Grip2-Textured-Mono-0.2.3mf', 'f67c93dfef3d1785c25fae9bf3d0e933ca36018f51ad7c462459b7be9085389c'],
  ['hardware/pi-zero-case/silk-v2/prints/Foothold-Grip2-Textured-Mono-0.4.3mf', '7b38337a1bd2e0db0166c78a78ccad1f1e13e198a96f41d783502eefbd8a2100'],
  ['hardware/pi-zero-case/silk-v2/prints/Foothold-Grip2-Textured-Trio-0.2.3mf', 'ba92f6944cc5096fb33d3b40cc3aece1304f8592e2ec9b0fc9d071eadf971729'],
  ['hardware/pi-zero-case/silk-v2/prints/Foothold-Grip2-Textured-Trio-0.4.3mf', '12632977c5a2b600ea2ee9633c404d628b122c7f1ad9b860c632decd9b768ad0'],
  ['hardware/pi-zero-case/silk-v2/views/detail.jpg', '0b88bf4ef83e2615279bd65a47997c92c85fbb964ae1198cf0c40d76b8c52523'],
  ['hardware/pi-zero-case/silk-v2/views/inside.jpg', '5121edf664f5d9d8bb3a38876f237c025e1d4e1fcf5ff7d8695e9171d10d0d4a'],
  // Silk green Pi Zero case, fixture, projects and renders.
  ['hardware/pi-zero-case/silk/models/Base-black.stl', '1a06e78533fae901dc0278d9fce3c833c558579b2d2dd7e8af28296aae931d3f'],
  ['hardware/pi-zero-case/silk/models/Base-lime.stl', '5f9430c8c89e19c50072985dcafd27fdea1834f50e9fc38ecd8bf7e103dc0ffc'],
  ['hardware/pi-zero-case/silk/models/Base-white.stl', 'db2033e42dbf331522f36121dab0acb8ebbfcb3dd5ae843ce3714f9f4418fc22'],
  ['hardware/pi-zero-case/silk/models/Base.stl', 'ea4c6605647212f64398a8ee050b2b2782e9d6176b22fc6a533ffcd9adfdbcd6'],
  ['hardware/pi-zero-case/silk/models/Cable-fit-test.stl', '5206cf29e7ffea81d93623d129cef9e8b4ab97ad7622147a5b1816c0e84f7a4a'],
  ['hardware/pi-zero-case/silk/models/Lid-lime.stl', 'd5719d1768789905991159cbd895fb6f71fedc8518a08a89da82b349b87b9736'],
  ['hardware/pi-zero-case/silk/models/Lid-white.stl', 'ee989cf0724019f29e4c66d7c4cb4b6c5ac8337c636f5b2e076b2f9268ce03ae'],
  ['hardware/pi-zero-case/silk/models/Lid.stl', '61e16490eaf2d3cbfdc9e4e973f20c8a2dd967bddab4a3e8a846e7d7165160fb'],
  ['hardware/pi-zero-case/silk/prints/Foothold-Cable-Grip-Green-04.3mf', 'b7962cdfb07423b45559f1117386a693968d0451d6365c9e82329bb375a1520c'],
  ['hardware/pi-zero-case/silk/prints/Foothold-Silk-Smooth-AMS-0.2.3mf', '4182033c8507d9d8cdf50c74111afb26b02e2e9212b236dcb02d0f8e5f984f55'],
  ['hardware/pi-zero-case/silk/prints/Foothold-Silk-Smooth-AMS-0.4.3mf', '1903ab913fa32727cb62c982a61a4a6d2e9feb1ec82e963e8dc27a55d73ae616'],
  ['hardware/pi-zero-case/silk/prints/Foothold-Silk-Smooth-Mono-0.2.3mf', '93c90273ffa4e3f040a3c519b2adda94a3d0ce942d5a25086550b2121601b154'],
  ['hardware/pi-zero-case/silk/prints/Foothold-Silk-Smooth-Mono-0.4.3mf', '7f6248413dfe45f312eca65e7820de5df57230f6b71f8c19b80350f001ecdaef'],
  ['hardware/pi-zero-case/silk/prints/Foothold-Silk-Smooth-Trio-0.2.3mf', 'e9b672f6613d59fa033fbb457e91653c682474dfc23059674f59cc6ae9a0f7b9'],
  ['hardware/pi-zero-case/silk/prints/Foothold-Silk-Smooth-Trio-0.4.3mf', '23db64cc62636b32deb673a15c0a5e5e1762bd7ec8607a37b199d538ee44be5d'],
  ['hardware/pi-zero-case/silk/prints/Foothold-Silk-Textured-AMS-0.2.3mf', '96c0c6446f1b77478138dcc51bf8c45d07f99949420d9b434257a89a55dca2cf'],
  ['hardware/pi-zero-case/silk/prints/Foothold-Silk-Textured-AMS-0.4.3mf', '378bcd8002d5ea71b10da0b4768b48f9505ce4ea9a200b5401c11a81e8fe0949'],
  ['hardware/pi-zero-case/silk/prints/Foothold-Silk-Textured-Mono-0.2.3mf', '1b857030e08ed1bd9888bc66dec4860c5bfd6f0b5d11f1dd086c6654a93ffbae'],
  ['hardware/pi-zero-case/silk/prints/Foothold-Silk-Textured-Mono-0.4.3mf', '6ca38ff5a0c08da1f65baf8cc2aa71b21e81b5cd0439d79545587c6a2331dca2'],
  ['hardware/pi-zero-case/silk/prints/Foothold-Silk-Textured-Trio-0.2.3mf', '761a13376a87c02257f77933bcf12459a776612e777e5f0fa01a2a578570dd79'],
  ['hardware/pi-zero-case/silk/prints/Foothold-Silk-Textured-Trio-0.4.3mf', 'f12713e8cc8b412053b776a646bdc5866fbe66d26a85e5c1fc5bff472984da05'],
  ['hardware/pi-zero-case/silk/views/back.jpg', '66845072b3b2ffcc7ea8f8923d6c477ea76237ec706c445eff675702b1f3f5d2'],
  ['hardware/pi-zero-case/silk/views/detail.jpg', '967190c2c27ddd5047575510d360a2aadc9762f5b07f27e58f27e6b6d558c35a'],
  ['hardware/pi-zero-case/silk/views/hero.jpg', 'cd8e8413e2fe1d6228b91cd1c2d5d4a9e98f825cb1230815d95cc03a14649b3c'],
  ['hardware/pi-zero-case/silk/views/inside.jpg', '7845888f6c72e1209fd1a1889e1b9811670c2df9f03e636c78298fe386f859c8'],
  ['hardware/pi-zero-case/silk/views/mono.jpg', '2f9d9fc5dc5072bd45e52634a42e4550ac6cf18e73d3dfd85dc11616a3d9e251'],
  ['hardware/pi-zero-case/silk/views/top.jpg', '1b95b0d17ef0b13df10103602b535d2576f98e0f320e6b60fd78337303d59671'],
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

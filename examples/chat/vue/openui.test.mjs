import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { createParser } from '@openuidev/react-lang';
import { library } from './src/library.js';

for (const name of ['cards', 'charts', 'dashboard', 'form']) {
  test('OpenUI demo parses with the example library: ' + name, () => {
    const source = readFileSync(new URL('../../stock/openui/' + name + '.openui', import.meta.url), 'utf8');
    const { root, meta } = createParser(library.toJSONSchema()).parse(source);
    assert.ok(root);
    assert.equal(meta.incomplete, false);
    assert.deepEqual(meta.errors, []);
    assert.deepEqual(meta.unresolved, []);
    assert.deepEqual(meta.orphaned, []);
  });
}

test('Swift and browser catalogs agree on names and positional arguments', {
  skip: !process.env.OPENUI_SWIFT_SPEC,
}, () => {
  const swift = JSON.parse(readFileSync(process.env.OPENUI_SWIFT_SPEC, 'utf8'));
  const web = library.toSpec();
  assert.equal(swift.root, web.root);
  assert.deepEqual(Object.keys(swift.components).sort(), Object.keys(web.components).sort());
  for (const name of Object.keys(web.components)) {
    const params = spec => Object.keys(spec.schema.$defs[name].properties ?? {});
    assert.deepEqual(params(swift), params(web), name);
  }
});

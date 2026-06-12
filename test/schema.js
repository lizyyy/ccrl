import test, { describe } from 'node:test';
import assert from 'node:assert/strict';
import Ajv from 'ajv';
import { readJSON } from '../lib/util.js';

const schema = readJSON(new URL('../schema/release-it.json', import.meta.url));
const hooksSchema = schema.properties.hooks;

const ajv = new Ajv({ allErrors: true });
const validate = ajv.compile(hooksSchema);

describe('schema: hooks', () => {
  test('rejects unknown hook keys (additionalProperties is false)', () => {
    assert.equal(hooksSchema.additionalProperties, false);
  });

  test('accepts valid hook names with both string and array values', () => {
    const valid = [
      {},
      { 'before:init': 'echo hi' },
      { 'before:init': ['npm run lint', 'npm test'] },
      { 'after:bump': 'npm run build' },
      { 'after:release': 'echo done' },
      // full lifecycle, including the cycles missing from the old pattern
      { 'before:beforeBump': 'x' },
      { 'before:beforeRelease': 'x' },
      { 'after:afterRelease': 'x' },
      // plugin-namespaced variants
      { 'after:npm:beforeBump': 'x' },
      { 'after:git:release': 'x' },
      { 'before:version:init': 'x' }
    ];
    for (const config of valid) {
      assert.equal(
        validate(config),
        true,
        `expected valid: ${JSON.stringify(config)} -> ${ajv.errorsText(validate.errors)}`
      );
    }
  });

  test('rejects invalid hook names instead of silently accepting them', () => {
    const invalid = [
      { 'befrore:init': 'x' }, // typo in prefix
      { 'before:foo:init': 'x' }, // unknown plugin namespace
      { 'before:publish': 'x' }, // unknown lifecycle method
      { init: 'x' }, // missing prefix
      { 'before:': 'x' } // missing cycle
    ];
    for (const config of invalid) {
      assert.equal(validate(config), false, `expected invalid: ${JSON.stringify(config)}`);
    }
  });

  test('rejects non-string hook values', () => {
    assert.equal(validate({ 'before:init': 123 }), false);
    assert.equal(validate({ 'before:init': [1] }), false);
    assert.equal(validate({ 'before:init': true }), false);
  });
});

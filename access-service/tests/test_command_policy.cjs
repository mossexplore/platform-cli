const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const path = require('node:path');

const context = {document: {querySelectorAll: () => [], addEventListener() {}}};
vm.runInNewContext(fs.readFileSync(path.join(__dirname, '../app/static/command-policy.js'), 'utf8'), context);
const {commandRules, policyHint} = context;

test('normalize, deduplicate and reject identical rules', () => {
  const deny = commandRules('\n ml  jupyter files upload \r\nml train start\nml train start\n');
  assert.equal(deny.size, 2);
  assert.match(policyHint(deny, commandRules('ml jupyter files upload')).error, /同一命令/);
  assert.match(policyHint(deny, commandRules('ml train --yes')).error, /完整/);
});

test('parent overlap warns in either direction and respects word boundaries', () => {
  const parent = commandRules('ml train');
  const child = commandRules('ml train start');
  assert.match(policyHint(parent, child).warning, /禁止/);
  assert.match(policyHint(child, parent).warning, /禁止/);
  assert.equal(policyHint(parent, commandRules('ml training')).warning, undefined);
});

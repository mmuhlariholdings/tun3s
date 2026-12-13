// Run with: node --test .github/scripts/pr-policy.test.js
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const { evaluate, titleProblems, run } = require('./pr-policy.js');

const template = fs.readFileSync(path.join(__dirname, '..', 'pull_request_template.md'), 'utf8');
const filled = template
  .replace('Closes #', 'Closes #12')
  .replace('- [ ] AI-assisted', '- [x] AI-assisted')
  .replace(/- \[ \] (I have|`make|This PR|No real|Every)/g, '- [x] $1');
const base = {
  title: 'feat(core/codec): decode s16 LE tables',
  body: filled,
  labels: [],
  files: [{ filename: 'internal/core/codec/s16.go', additions: 60, deletions: 0 }],
  issues: { 12: { state: 'open', pull_request: false, labels: ['status: accepted'] } },
  commits: [{ sha: 'abc1234def', message: 'feat: x\n\nSigned-off-by: A Human <a@example.com>' }],
};

test('a complete PR passes', () => assert.deepStrictEqual(evaluate(base), []));

test('good titles', () => {
  for (const t of ['fix: crash on empty axis', 'docs(adr)!: supersede ADR-0009', 'ci: run `make lint`', 'Revert "feat: x"']) {
    assert.deepStrictEqual(titleProblems(t), [], t);
  }
});

test('bad titles', () => {
  for (const t of ['Add feature', 'feat: Added thing', 'feat(Core): x', 'feat: thing.', 'feature: x', 'feat:x', 'fix: crash (#12)', 'feat: ' + 'x'.repeat(70)]) {
    assert.notDeepStrictEqual(titleProblems(t), [], t);
  }
});

test('issue must be accepted', () => {
  const issues = { 12: { state: 'open', pull_request: false, labels: ['status: needs-triage'] } };
  assert.strictEqual(evaluate({ ...base, issues }).length, 1);
});

test('small markdown fix needs no issue', () => {
  const files = [{ filename: 'README.md', additions: 2, deletions: 2 }];
  assert.deepStrictEqual(evaluate({ ...base, body: filled.replace('Closes #12', ''), files, issues: {} }), []);
});

test('ADR edits always need an issue', () => {
  const files = [{ filename: 'docs/adr/0001-record-architecture-decisions.md', additions: 1, deletions: 1 }];
  assert.strictEqual(evaluate({ ...base, body: filled.replace('Closes #12', ''), files, issues: {} }).length, 1);
});

test('exactly one disclosure box', () => {
  assert.strictEqual(evaluate({ ...base, body: filled.replace('- [ ] No AI used', '- [x] No AI used') }).length, 1);
});

test('unsigned commits fail', () => {
  assert.strictEqual(evaluate({ ...base, commits: [{ sha: 'abc1234def', message: 'feat: x' }] }).length, 1);
});

test('exempt skips everything except the title', () => {
  assert.deepStrictEqual(evaluate({ ...base, body: '', commits: [], labels: ['policy: exempt'] }), []);
  assert.strictEqual(evaluate({ ...base, title: 'stuff', labels: ['policy: exempt'] }).length, 1);
});

// A re-run reuses the event payload from when the run started, so run()
// must check the PR as it is now: labels, title and body added later count.
test('run reads the current PR, not the event payload', async () => {
  const stale = { number: 7, title: 'Add thing', body: '', labels: [] };
  const current = { ...stale, title: 'feat: add thing', labels: [{ name: 'policy: exempt' }] };
  const github = {
    paginate: async (fn) => fn(),
    rest: {
      pulls: {
        get: async ({ pull_number }) => {
          assert.strictEqual(pull_number, 7);
          return { data: current };
        },
        listFiles: () => [{ filename: 'a.go', additions: 1, deletions: 0 }],
        listCommits: () => [],
      },
      issues: { get: async () => assert.fail('no issue to read') },
    },
  };
  const out = { failed: null };
  const core = { setFailed: (m) => (out.failed = m), info: () => {} };
  await run({ github, context: { payload: { pull_request: stale }, repo: { owner: 'o', repo: 'r' } }, core });
  assert.strictEqual(out.failed, null);
});

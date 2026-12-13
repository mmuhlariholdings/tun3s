// PR policy check for AI_POLICY.md. Runs from the base branch (pull_request_target),
// so a PR can't change the rules it is checked against. It only reads; it never runs PR code.

const ACCEPTED = 'status: accepted';
const EXEMPT = 'policy: exempt';
const TRIVIAL_MAX_LINES = 20;
const TITLE_MAX = 72;
const TITLE_TYPES = ['feat', 'fix', 'docs', 'test', 'refactor', 'perf', 'build', 'ci', 'chore', 'revert'];
// <type>(<scope>)!: <summary> (Conventional Commits). Scope and ! are optional.
const TITLE_RE = new RegExp('^(' + TITLE_TYPES.join('|') + ')(\\([a-z0-9][a-z0-9/._-]*\\))?!?: (\\S.*)$');

const DISCLOSURE = [/^\s*[-*]\s*\[[xX]\]\s*No AI used/m, /^\s*[-*]\s*\[[xX]\]\s*AI-assisted/m, /^\s*[-*]\s*\[[xX]\]\s*AI-generated/m];
const CHECKLIST = [
  /read and understood every changed line/,
  /`?make test`? and `?make lint`? pass locally/,
  /stays within the linked issue's scope/,
  /No real XDFs, bins, logs or personal data/,
  /Every commit is signed off/,
];

function linkedIssues(body) {
  const re = /\b(?:close[sd]?|fix(?:e[sd])?|resolve[sd]?)\s*:?\s+#(\d+)\b/gi;
  return [...body.matchAll(re)].map((m) => Number(m[1]));
}

function checkedLine(body, pattern) {
  return body.split('\n').some((l) => /^\s*[-*]\s*\[[xX]\]/.test(l) && pattern.test(l));
}

function isTrivial(files) {
  const lines = files.reduce((n, f) => n + f.additions + f.deletions, 0);
  return (
    files.length > 0 &&
    lines <= TRIVIAL_MAX_LINES &&
    files.every((f) => f.filename.toLowerCase().endsWith('.md') && !f.filename.startsWith('docs/adr/'))
  );
}

// titleProblems returns what is wrong with a PR title, or [] if it is fine.
function titleProblems(title) {
  title = title || '';
  if (/^Revert ".+"$/.test(title)) return []; // GitHub's own revert PRs
  const m = TITLE_RE.exec(title);
  if (!m) {
    return [
      `PR title must be \`<type>(<scope>): <summary>\`, e.g. \`feat(core/codec): decode s16 LE tables\`. ` +
        `Types: ${TITLE_TYPES.join(', ')}. Scope is optional, lowercase.`,
    ];
  }
  const out = [];
  const summary = m[3];
  if (!/^[a-z0-9`:/.]/.test(summary)) out.push('Start the PR title summary with a lowercase letter (imperative mood: "add", not "Added").');
  if (/[.!?]$/.test(summary)) out.push('Drop the full stop at the end of the PR title.');
  if (title.length > TITLE_MAX) out.push(`Keep the PR title to ${TITLE_MAX} characters or fewer (it is ${title.length}).`);
  if (/\(#\d+\)|#\d+/.test(summary)) out.push('Leave issue numbers out of the PR title; put `Closes #N` in the body.');
  return out;
}

// evaluate is pure so it can be tested without GitHub.
// The title rule applies even with `policy: exempt`; nothing else does.
function evaluate({ title, body, labels, files, issues, commits }) {
  const problems = titleProblems(title);
  body = body || '';
  if (labels.includes(EXEMPT)) return problems;

  if (!isTrivial(files)) {
    const nums = linkedIssues(body);
    if (nums.length === 0) {
      problems.push('Link an issue labelled `status: accepted` with `Closes #N` in the PR body.');
    } else {
      const ok = nums.some((n) => {
        const i = issues[n];
        return i && !i.pull_request && i.state === 'open' && i.labels.includes(ACCEPTED);
      });
      if (!ok) problems.push(`None of the linked issues (${nums.map((n) => '#' + n).join(', ')}) is an open issue labelled \`${ACCEPTED}\`.`);
    }
  }

  const ticked = DISCLOSURE.filter((re) => re.test(body)).length;
  if (ticked !== 1) problems.push(`Tick exactly one box under "AI disclosure" (found ${ticked}).`);

  const missing = CHECKLIST.filter((p) => !checkedLine(body, p));
  if (missing.length) problems.push(`Tick every box in the "Checklist" section (${missing.length} unticked or missing).`);

  const unsigned = commits.filter((c) => !c.author_bot && !/^Signed-off-by: .+ <.+>$/m.test(c.message));
  if (unsigned.length) {
    problems.push(`Sign off every commit (\`git rebase --signoff\`). Missing on: ${unsigned.map((c) => c.sha.slice(0, 7)).join(', ')}.`);
  }
  return problems;
}

async function run({ github, context, core }) {
  const { owner, repo } = context.repo;
  // Read the PR as it is now: a re-run reuses the original event payload,
  // whose title, body and labels may be out of date.
  const { data: pr } = await github.rest.pulls.get({ owner, repo, pull_number: context.payload.pull_request.number });
  const labels = pr.labels.map((l) => (typeof l === 'string' ? l : l.name));

  const files = await github.paginate(github.rest.pulls.listFiles, { owner, repo, pull_number: pr.number, per_page: 100 });
  const rawCommits = await github.paginate(github.rest.pulls.listCommits, { owner, repo, pull_number: pr.number, per_page: 100 });
  const commits = rawCommits.map((c) => ({
    sha: c.sha,
    message: c.commit.message,
    author_bot: (c.author && c.author.type === 'Bot') || false,
  }));

  const issues = {};
  for (const n of linkedIssues(pr.body || '')) {
    try {
      const { data } = await github.rest.issues.get({ owner, repo, issue_number: n });
      issues[n] = { state: data.state, pull_request: !!data.pull_request, labels: data.labels.map((l) => (typeof l === 'string' ? l : l.name)) };
    } catch (e) {
      core.info(`Could not read #${n}: ${e.message}`);
    }
  }

  const problems = evaluate({ title: pr.title, body: pr.body, labels, files, issues, commits });
  if (problems.length) {
    core.setFailed(
      'This PR does not meet the AI contribution policy (AI_POLICY.md):\n- ' +
        problems.join('\n- ') +
        '\nFix these and edit the PR title or description, or push again; the check re-runs.',
    );
  } else {
    core.info('PR policy check passed.');
  }
}

module.exports = { run, evaluate, titleProblems, linkedIssues, isTrivial };

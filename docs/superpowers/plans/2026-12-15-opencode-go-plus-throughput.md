# OpenCode Go Plus Throughput Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Convert the global OpenCode configuration to native V2 syntax and route each agent to the approved Go Plus model and variant without changing existing permission effects or agent instructions.

**Architecture:** Capture OpenCode's normalized configuration and effective agent list before editing. Generate the native V2 JSON configuration from OpenCode's own normalized representation, then apply only the approved model and throughput changes. Use a temporary validation script to compare effective permissions, instructions, modes, and step limits before and after, and convert the two reviewer files without changing their Markdown bodies.

**Tech Stack:** OpenCode V2, JSON, Markdown with YAML frontmatter, Node.js built-in modules, Git.

## Global Constraints

- Work in `/home/dreaku/.config/opencode-config` on branch `config/go-plus-throughput`.
- Preserve all permission effects, watcher rules, MCP behavior, agent instructions, modes, and effective step limits.
- Preserve the user's existing uncommitted configuration baseline. The Task 1 commit will include that baseline because it is part of the approved configuration being converted.
- Keep automatic and background compaction enabled with `compaction.buffer: 12000`.
- Keep warming disabled and set `experimental.subagent_depth: 1`.
- Do not change `cli.json`, package versions, Playwright launch arguments, workspace privacy settings, or external services.
- Do not run live model benchmarks or smoke tests during these tasks.
- Use the approved model references exactly as written in this plan.
- Do not push commits.

---

### Task 1: Native V2 Configuration and Model Routing

**Files:**
- Modify: `opencode/opencode.json`
- Create temporarily: `/tmp/opencode/validate-go-plus-config.cjs`
- Create temporarily: `/tmp/opencode/apply-go-plus-config.cjs`
- Capture temporarily: `/tmp/opencode/opencode-config-before.json`
- Capture temporarily: `/tmp/opencode/opencode-agents-before.json`
- Capture temporarily: `/tmp/opencode/opencode-source-before.json`
- Capture temporarily: `/tmp/opencode/code-reviewer-before.md`
- Capture temporarily: `/tmp/opencode/security-reviewer-before.md`

**Interfaces:**
- Consumes: `opencode debug config`, which emits an array whose first document has an `info` object; `opencode debug agents`, which emits an array of effective agent objects.
- Produces: Native V2 `opencode/opencode.json`; the validator's `--main` mode for Task 1 and `--all` mode for Task 2.

- [x] **Step 1: Capture the approved baseline**

Run:

```bash
opencode debug config > /tmp/opencode/opencode-config-before.json
opencode debug agents > /tmp/opencode/opencode-agents-before.json
cp /home/dreaku/.config/opencode-config/opencode/opencode.json /tmp/opencode/opencode-source-before.json
cp /home/dreaku/.config/opencode-config/opencode/agents/code-reviewer.md /tmp/opencode/code-reviewer-before.md
cp /home/dreaku/.config/opencode-config/opencode/agents/security-reviewer.md /tmp/opencode/security-reviewer-before.md
```

Expected: all commands exit 0 and the five baseline files exist.

- [x] **Step 2: Write the failing validation script**

Create `/tmp/opencode/validate-go-plus-config.cjs` with this exact content:

```js
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { execFileSync } = require('node:child_process');

const repo = '/home/dreaku/.config/opencode-config';
const configPath = `${repo}/opencode/opencode.json`;
const beforeInfo = JSON.parse(fs.readFileSync('/tmp/opencode/opencode-config-before.json', 'utf8'))[0].info;
const beforeAgents = JSON.parse(fs.readFileSync('/tmp/opencode/opencode-agents-before.json', 'utf8'));
const mode = process.argv[2] || '--main';

const expectedAgents = {
  build: 'opencode-go/deepseek-v4.1-flash#high',
  'deep-build': 'opencode-go/kimi-k3.1-pro#high',
  plan: 'opencode-go/step-5#medium',
  explore: 'opencode-go/glm-5.3-flash#low',
  scout: 'opencode-go/glm-5.3-flash#low',
  title: 'opencode-go/glm-5.3-flash#low',
  compaction: 'opencode-go/glm-5.3-flash#high',
  'code-reviewer': 'opencode-go/deepseek-v4-pro#high',
  'security-reviewer': 'opencode-go/glm-5.4#high',
};

function modelRef(value) {
  if (typeof value === 'string') return value;
  const id = value.model ?? value.id;
  return `${value.providerID}/${id}${value.variant ? `#${value.variant}` : ''}`;
}

function debug(subcommand) {
  return JSON.parse(execFileSync('opencode', ['debug', subcommand], {
    cwd: repo,
    encoding: 'utf8',
    maxBuffer: 16 * 1024 * 1024,
  }));
}

function markdownBody(text) {
  const marker = '\n---\n';
  const end = text.indexOf(marker, 4);
  assert.notEqual(end, -1, 'frontmatter closing marker is present');
  return text.slice(end + marker.length);
}

function validateMain() {
  const raw = JSON.parse(fs.readFileSync(configPath, 'utf8'));
  const currentInfo = debug('config')[0].info;
  const currentAgents = debug('agents');

  assert.equal(modelRef(currentInfo.model), 'opencode-go/deepseek-v4.1-flash');
  for (const [id, reference] of Object.entries(expectedAgents)) {
    assert.ok(currentInfo.agents[id], `configured agent exists: ${id}`);
    assert.equal(modelRef(currentInfo.agents[id].model), reference, `${id} model in normalized config`);
  }

  for (const key of ['small_model', 'lsp', 'subagent_depth', 'snapshot', 'autoupdate', 'agent', 'permission']) {
    assert.equal(Object.hasOwn(raw, key), false, `legacy or unsupported top-level key absent: ${key}`);
  }
  assert.equal(Object.hasOwn(raw.compaction, 'prune'), false);
  assert.equal(Object.hasOwn(raw.compaction, 'reserved'), false);
  assert.equal(Object.hasOwn(raw.mcp, 'playwright'), false);
  assert.equal(raw.mcp.servers.playwright.disabled, false);
  assert.equal(raw.experimental.subagent_depth, 1);

  assert.equal(currentInfo.compaction.auto, true);
  assert.equal(currentInfo.compaction.background, true);
  assert.equal(currentInfo.compaction.buffer, 12000);
  assert.equal(currentInfo.experimental.subagent_depth, 1);
  assert.ok(currentInfo.warming === undefined || currentInfo.warming === false);

  for (const key of ['default_agent', 'update', 'share', 'permissions', 'snapshots', 'watcher', 'mcp']) {
    assert.deepStrictEqual(currentInfo[key], beforeInfo[key], `unchanged normalized setting: ${key}`);
  }

  const currentById = new Map(currentAgents.map((agent) => [agent.id, agent]));
  assert.deepStrictEqual(
    currentAgents.map((agent) => agent.id).sort(),
    beforeAgents.map((agent) => agent.id).sort(),
    'effective agent IDs are unchanged',
  );

  for (const before of beforeAgents) {
    const current = currentById.get(before.id);
    assert.ok(current, `effective agent still exists: ${before.id}`);
    for (const key of ['name', 'system', 'description', 'mode', 'hidden', 'steps', 'permissions']) {
      assert.deepStrictEqual(current[key], before[key], `${before.id} unchanged field: ${key}`);
    }
  }

  for (const [id, reference] of Object.entries(expectedAgents)) {
    const agent = currentById.get(id);
    assert.ok(agent, `effective agent exists: ${id}`);
    assert.equal(modelRef(agent.model), reference, `${id} effective model`);
  }
}

function validateReviewerSources() {
  const permissionBlock = `permissions:
  - action: edit
    resource: "*"
    effect: deny
  - action: shell
    resource: "*"
    effect: deny
  - action: shell
    resource: "git status*"
    effect: allow
  - action: shell
    resource: "git diff*"
    effect: allow
  - action: shell
    resource: "git show*"
    effect: allow`;

  for (const id of ['code-reviewer', 'security-reviewer']) {
    const current = fs.readFileSync(`${repo}/opencode/agents/${id}.md`, 'utf8');
    const before = fs.readFileSync(`/tmp/opencode/${id}-before.md`, 'utf8');
    assert.equal(/^permission:/m.test(current), false, `${id} legacy permission key is absent`);
    assert.ok(current.includes(permissionBlock), `${id} has native V2 permissions`);
    assert.equal(markdownBody(current), markdownBody(before), `${id} Markdown body is unchanged`);
  }
}

async function validateCatalog() {
  const response = await fetch('https://opencode.ai/inference/go/v1/models');
  assert.equal(response.ok, true, 'Go model catalog request succeeds');
  const payload = await response.json();
  const byId = new Map(payload.data.map((model) => [model.id, model]));
  const references = ['opencode-go/deepseek-v4.1-flash', ...Object.values(expectedAgents)];

  for (const reference of new Set(references)) {
    const [providerAndModel, variant] = reference.split('#');
    const id = providerAndModel.slice('opencode-go/'.length);
    const model = byId.get(id);
    assert.ok(model, `catalog model exists: ${id}`);
    if (variant) {
      assert.ok(
        model.capabilities?.reasoning?.effort?.includes(variant),
        `${id} supports variant: ${variant}`,
      );
    }
  }
}

(async () => {
  validateMain();
  if (mode === '--all') validateReviewerSources();
  await validateCatalog();
  console.log(`validation passed: ${mode}`);
})().catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
```

- [x] **Step 3: Run the main validation and confirm the red state**

Run:

```bash
node /tmp/opencode/validate-go-plus-config.cjs --main
```

Expected: FAIL with an assertion showing that the current root model is `opencode-go/kimi-k2.7-code` rather than `opencode-go/deepseek-v4.1-flash`.

- [x] **Step 4: Write the guarded V2 migration script**

Create `/tmp/opencode/apply-go-plus-config.cjs` with this exact content:

```js
const assert = require('node:assert/strict');
const fs = require('node:fs');

const target = '/home/dreaku/.config/opencode-config/opencode/opencode.json';
const backup = '/tmp/opencode/opencode-source-before.json';
const before = JSON.parse(fs.readFileSync('/tmp/opencode/opencode-config-before.json', 'utf8'))[0].info;
const config = JSON.parse(JSON.stringify(before));

assert.equal(
  fs.readFileSync(target, 'utf8'),
  fs.readFileSync(backup, 'utf8'),
  'configuration source changed after baseline capture; refusing to overwrite it',
);

const models = {
  build: 'opencode-go/deepseek-v4.1-flash#high',
  'deep-build': 'opencode-go/kimi-k3.1-pro#high',
  plan: 'opencode-go/step-5#medium',
  explore: 'opencode-go/glm-5.3-flash#low',
  scout: 'opencode-go/glm-5.3-flash#low',
  'code-reviewer': 'opencode-go/deepseek-v4-pro#high',
  'security-reviewer': 'opencode-go/glm-5.4#high',
};

config.model = 'opencode-go/deepseek-v4.1-flash';
for (const [id, model] of Object.entries(models)) {
  assert.ok(config.agents[id], `baseline contains agent: ${id}`);
  config.agents[id].model = model;
}

config.agents.title = {
  ...(config.agents.title || {}),
  model: 'opencode-go/glm-5.3-flash#low',
};
config.agents.compaction = {
  ...(config.agents.compaction || {}),
  model: 'opencode-go/glm-5.3-flash#high',
};
config.compaction = {
  ...config.compaction,
  auto: true,
  background: true,
  buffer: 12000,
};
config.experimental = {
  ...config.experimental,
  subagent_depth: 1,
};
delete config.lsp;

fs.writeFileSync(target, `${JSON.stringify(config, null, 2)}\n`);
```

- [x] **Step 5: Apply the native V2 configuration**

Run:

```bash
node /tmp/opencode/apply-go-plus-config.cjs
```

Expected: exit 0. A source-changed assertion means another process or user edited the file after baseline capture; stop instead of overwriting it.

- [x] **Step 6: Run the main validation and confirm the green state**

Run:

```bash
node /tmp/opencode/validate-go-plus-config.cjs --main
```

Expected: PASS with `validation passed: --main`.

- [x] **Step 7: Run focused local checks and inspect the diff**

Run:

```bash
node -e "JSON.parse(require('fs').readFileSync('/home/dreaku/.config/opencode-config/opencode/opencode.json', 'utf8'))"
git -C /home/dreaku/.config/opencode-config diff --check
opencode debug config > /tmp/opencode/opencode-config-after-main.json
opencode debug agents > /tmp/opencode/opencode-agents-after-main.json
git -C /home/dreaku/.config/opencode-config diff -- opencode/opencode.json
```

Expected: JSON parsing exits 0, `git diff --check` reports no errors, both debug commands exit 0, and the diff contains only native V2 conversion plus the approved model, compaction, and subagent-depth changes.

- [x] **Step 8: Commit the native V2 configuration**

Run:

```bash
git -C /home/dreaku/.config/opencode-config add opencode/opencode.json
git -C /home/dreaku/.config/opencode-config diff --cached --check
git -C /home/dreaku/.config/opencode-config commit -m "feat: balance Go Plus model routing"
```

Expected: one commit for `opencode/opencode.json`. The commit includes the previously uncommitted baseline that the approved design converts. Do not stage the temporary files or reviewer files.

---

### Task 2: Native Reviewer Frontmatter and Final Verification

**Files:**
- Modify: `opencode/agents/code-reviewer.md:5-11`
- Modify: `opencode/agents/security-reviewer.md:5-11`
- Test: `/tmp/opencode/validate-go-plus-config.cjs`

**Interfaces:**
- Consumes: The baseline files and validator created in Task 1.
- Produces: Two native V2 reviewer definitions with unchanged Markdown bodies and unchanged effective agent behavior apart from their approved models.

- [x] **Step 1: Run the complete validation and confirm the reviewer-source red state**

Run:

```bash
node /tmp/opencode/validate-go-plus-config.cjs --all
```

Expected: FAIL with `code-reviewer has native V2 permissions` or the legacy `permission` assertion. Main configuration checks pass before this failure.

- [x] **Step 2: Convert the code reviewer frontmatter**

In `opencode/agents/code-reviewer.md`, replace only this block:

```yaml
permission:
  edit: deny
  bash:
    "*": deny
    "git status*": allow
    "git diff*": allow
    "git show*": allow
```

with:

```yaml
permissions:
  - action: edit
    resource: "*"
    effect: deny
  - action: shell
    resource: "*"
    effect: deny
  - action: shell
    resource: "git status*"
    effect: allow
  - action: shell
    resource: "git diff*"
    effect: allow
  - action: shell
    resource: "git show*"
    effect: allow
```

Do not change the description, mode, steps, or Markdown body.

- [x] **Step 3: Convert the security reviewer frontmatter**

In `opencode/agents/security-reviewer.md`, replace only this block:

```yaml
permission:
  edit: deny
  bash:
    "*": deny
    "git status*": allow
    "git diff*": allow
    "git show*": allow
```

with:

```yaml
permissions:
  - action: edit
    resource: "*"
    effect: deny
  - action: shell
    resource: "*"
    effect: deny
  - action: shell
    resource: "git status*"
    effect: allow
  - action: shell
    resource: "git diff*"
    effect: allow
  - action: shell
    resource: "git show*"
    effect: allow
```

Do not change the description, mode, steps, or Markdown body.

- [x] **Step 4: Run the complete validation and confirm the green state**

Run:

```bash
node /tmp/opencode/validate-go-plus-config.cjs --all
```

Expected: PASS with `validation passed: --all`. This confirms the model catalog and variants, native reviewer frontmatter, unchanged Markdown bodies, unchanged effective permissions and instructions, and approved model routing.

- [x] **Step 5: Run final static checks**

Run:

```bash
node -e "JSON.parse(require('fs').readFileSync('/home/dreaku/.config/opencode-config/opencode/opencode.json', 'utf8'))"
git -C /home/dreaku/.config/opencode-config diff --check
opencode debug config > /tmp/opencode/opencode-config-after-final.json
opencode debug agents > /tmp/opencode/opencode-agents-after-final.json
git -C /home/dreaku/.config/opencode-config diff -- opencode/agents/code-reviewer.md opencode/agents/security-reviewer.md
```

Expected: every command exits 0, no whitespace errors appear, and each reviewer diff changes only the frontmatter permission syntax.

- [x] **Step 6: Commit the reviewer conversion**

Run:

```bash
git -C /home/dreaku/.config/opencode-config add opencode/agents/code-reviewer.md opencode/agents/security-reviewer.md
git -C /home/dreaku/.config/opencode-config diff --cached --check
git -C /home/dreaku/.config/opencode-config commit -m "refactor: use V2 reviewer permissions"
```

Expected: one commit containing only the two reviewer Markdown files.

- [x] **Step 7: Review repository state and report remaining live verification**

Run:

```bash
git -C /home/dreaku/.config/opencode-config status --short --branch
git -C /home/dreaku/.config/opencode-config log -3 --oneline
```

Expected: no modified configuration files remain. Report the commits and checks. State that no live inference request ran, so actual response latency, output quality, and DeepSeek workspace-region authorization remain unverified. Do not push.

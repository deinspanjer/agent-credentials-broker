import assert from 'node:assert/strict';
import { mkdir } from 'node:fs/promises';
import { isAbsolute, join } from 'node:path';
import test from 'node:test';
import { webkit } from 'playwright-core';
import { studioOrigin, studioPage } from './studio-fixture.js';

const clone = '/fixture/clone & <worktree>';
const guide = {
  name: 'example-token', title: 'Example API token', service: 'example', site: 'example.com',
  version: 7, stepCount: 3,
};
const draft = { name: 'example-new-token', site: 'example.com', stepCount: 0 };
const home = { clone, guides: [guide], drafts: [], sites: ['example.com'] };
const homeWithDraft = { ...home, drafts: [draft] };

let browser;
test.before(async () => { browser = await webkit.launch(); });
test.after(() => browser.close());

function openStudio(t, replies = {}, requests = []) {
  return studioPage(t, browser, { width: 400, height: 600 }, 'index.html', {
    'studio.state': { result: home }, 'studio.work': { result: null }, ...replies,
  }, requests);
}

test('the home screen names the clone from the state action', async t => {
  const longPath = '/fixture/' + 'a'.repeat(120);
  const page = await openStudio(t, { 'studio.state': { result: { ...home, clone: longPath } } });
  await page.getByRole('heading', { name: 'Guide studio' }).waitFor();
  const path = page.getByText(longPath, { exact: true });
  await path.waitFor();
  const checkout = page.getByRole('region', { name: 'Broker checkout' });
  await checkout.getByText('The agent-credentials-broker checkout that the studio runs in. Written guides come from its guides/ folder. The studio writes only into the .studio/ work area, which Git ignores. Drafts stay in your studio store.', { exact: true }).waitFor();
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
});

test('a refusal from the state action appears on the home screen', async t => {
  const error = 'The studio could not read the clone.';
  const page = await openStudio(t, { 'studio.state': { error } });
  const alert = page.getByRole('alert');
  await alert.waitFor();
  assert.equal(await alert.textContent(), error);
});

test('the home screen loads no resources from another origin', async t => {
  const requests = [];
  const page = await openStudio(t, {}, requests);
  await page.getByText(clone, { exact: true }).waitFor();
  assert.deepEqual([...new Set(requests)], [studioOrigin]);
});

test('the home screen lists guides and drafts, and only opens readable rows', async t => {
  const guideProblem = 'This guide does not pass the recipe check.';
  const draftProblem = 'This draft cannot be read.';
  const page = await openStudio(t, {
    'studio.state': { result: {
      ...homeWithDraft,
      guides: [guide, { name: 'broken-guide', problem: guideProblem }],
      drafts: [draft, { name: 'broken-draft', site: 'other.test', problem: draftProblem }],
    } },
  });
  const rows = page.getByRole('region', { name: 'Guides' }).getByRole('listitem');
  await rows.first().waitFor();
  assert.match(await rows.filter({ hasText: guide.title }).innerText(), /example · Version 7 · 3 steps/);
  assert.match(await rows.filter({ hasText: draft.name }).innerText(), /example\.com · new · no steps yet/);
  for (const [name, problem] of [['broken-guide', guideProblem], ['broken-draft', draftProblem]]) {
    const row = rows.filter({ hasText: name });
    assert.equal(await row.getByRole('alert').textContent(), problem);
    assert.equal(await row.getByRole('button').count(), 0);
  }
  assert.deepEqual(await page.getByRole('region', { name: 'Sites' }).getByRole('listitem').allTextContents(), ['example.com0 capturesExplore']);
});

test('the home screen offers failing recipes and labels other files', async t => {
  const page = await openStudio(t, {
    'studio.state': { result: {
      ...home,
      guides: [{ ...guide, failureCount: 2 }, { name: 'half-a-file', problem: 'This file is not a recipe.' }],
    } },
  });
  const guideRow = page.getByRole('listitem').filter({ hasText: guide.title });
  await guideRow.waitFor();
  assert.match(await guideRow.innerText(), /example\.com · fails the recipe check: 2 failures/);
  assert.equal(await guideRow.getByRole('button', { name: `Open ${guide.title}` }).count(), 1);
  const broken = page.getByRole('listitem').filter({ hasText: 'half-a-file' });
  assert.equal(await broken.getByRole('alert').textContent(), 'not a recipe');
  assert.equal(await broken.getByRole('button').count(), 0);
});

test('explore and draft start show refusals beside their fields and keep typed input', async t => {
  const addressError = 'The address must be an HTTPS address.';
  const nameError = "A guide's name has lowercase letters and digits, in parts joined by single hyphens.";
  const acceptedAddress = 'https://example.com/settings';
  const rejectedAddress = 'http://example.com/settings';
  const page = await openStudio(t, {
    'studio.work': [{ result: null }, { result: { kind: 'site', site: 'example.com', address: acceptedAddress } }, { result: draftWork }, { result: null }],
    'studio.work.close': { result: null },
    'studio.state': [{ result: home }, { result: homeWithDraft }],
    'studio.explore': [{ error: addressError }, { result: { site: 'example.com', name: 'example-' } }],
    'studio.draft.start': [{ error: nameError }, { result: homeWithDraft }],
  });
  const address = page.getByRole('textbox', { name: 'HTTPS address' });
  const name = page.getByRole('textbox', { name: 'Guide name' });
  await address.fill(rejectedAddress);
  await page.getByRole('button', { name: 'Explore', exact: true }).click();
  const addressAlert = page.locator('form').filter({ has: address }).getByRole('alert');
  await addressAlert.waitFor();
  assert.equal(await addressAlert.textContent(), addressError);
  assert.equal(await address.inputValue(), rejectedAddress);
  assert.equal(await name.count(), 0);

  await address.fill(acceptedAddress);
  await page.getByRole('button', { name: 'Explore', exact: true }).click();
  await name.waitFor();
  assert.equal(await name.inputValue(), 'example-');
  assert.equal(await name.getAttribute('autocapitalize'), 'off');
  assert.equal(await name.getAttribute('autocorrect'), 'off');
  assert.equal(await name.getAttribute('spellcheck'), 'false');
  await name.fill('');
  await name.pressSequentially('token name');
  assert.equal(await name.inputValue(), 'token name');
  const start = page.getByRole('button', { name: 'Start guide' });
  await start.click();
  await page.getByRole('alert').filter({ hasText: nameError }).waitFor();
  assert.equal(await page.getByRole('alert').textContent(), nameError);
  assert.equal(await name.inputValue(), 'token name');

  await name.fill(draft.name);
  await start.click();
  await page.getByRole('heading', { name: `${draft.name} (draft recipe)` }).waitFor();
  assert.equal(await start.count(), 0);
  await page.getByRole('button', { name: 'Back to Home' }).click();
  await page.getByRole('button', { name: `Open ${draft.name}` }).waitFor();
  assert.equal(await address.inputValue(), '');
  assert.equal(await name.count(), 0);
  assert.deepEqual(await page.evaluate(() => window.studioActions), [
    { action: 'studio.work' }, { action: 'studio.state' },
    { action: 'studio.explore', body: { address: rejectedAddress } },
    { action: 'studio.explore', body: { address: acceptedAddress } },
    { action: 'studio.work' },
    { action: 'studio.draft.start', body: { name: 'token name' } },
    { action: 'studio.draft.start', body: { name: draft.name } },
    { action: 'studio.work' }, { action: 'studio.work.close' }, { action: 'studio.work' }, { action: 'studio.state' },
  ]);
});

const site = 'example.com';
const address = 'https://example.com/settings';
const draftWork = { kind: 'draft', name: draft.name, site, address, steps: [] };
const guideWork = {
  kind: 'guide', name: 'example-token', title: 'Example API token', service: 'example', site, address,
  version: 7, interruptions: ['Sign in'], steps: ['Choose a name', 'Set access', 'Copy the token'],
};

function openPanel(t, replies, requests) {
  return studioPage(t, browser, { width: 400, height: 600 }, 'index.html', { 'studio.page.collect': {result: {values: []}}, 'studio.work': replies }, requests);
}

const reportTitle = 'What the guide sees on this page';
const pageStep = 'The guide above the page shows step 1 “Choose a name”.';
const asWanted = { name: 'Token name', kind: 'field', roles: ['Fills', 'Reads'], found: 1, read: 'the value that the guide wants', wants: 'guide-studio test 2026-12-21', verdict: 'ok' };
const repairLocator = 'To fix it, change this locator in the recipe file, then press Take in.';
const missing = { name: 'Token name', kind: 'field', roles: ['Fills', 'Reads'], found: 0, verdict: 'none',
  wants: asWanted.wants, lookedFor: `Found no field labelled “Token title”. ${repairLocator}` };

async function studioScreenshot(page, name) {
  const directory = process.env.STUDIO_SCREENSHOTS ?? '';
  if (isAbsolute(directory)) {
    await mkdir(directory, { recursive: true });
    await page.screenshot({ path: join(directory, `${name}.png`) });
  }
}

const selectPrompt = 'Click the Token name field on the page. The page marks 2 fields that can be used.';
const pointRow = { ...missing, lookedFor: 'Found no field labelled “Token title”.', point: '1.2' };
const pointWork = {
  ...draftWork, runs: true, steps: ['Choose a name'], pagePath: '/settings/tokens',
  handoff: '.studio/handoff/example.com/example-new-token/recipe.json',
  page: { line: pageStep, parts: [pointRow] },
};

async function holdPoint(t, values = {}) {
  const page = await openStudio(t, {
    'studio.work': { result: pointWork },
    'studio.point.start': { result: { name: 'Token name', prompt: selectPrompt } },
    'studio.point.cancel': { result: null },
    ...values,
  });
  await page.evaluate(() => {
    const bridge = window.webkit.messageHandlers.broker;
    const post = bridge.postMessage;
    bridge.postMessage = async message => {
      const request = JSON.parse(message);
      if (request.action !== 'studio.point.result') return post(message);
      window.studioActions.push(request);
      return new Promise(resolve => { window.finishPoint = reply => resolve(JSON.stringify(reply)); });
    };
  });
  return page;
}

test('pointing sends the row handle and keeps pick mode through a native refresh', async t => {
  const page = await holdPoint(t);
  const point = page.getByRole('button', { name: 'Select on page', exact: true });
  await point.waitFor({ timeout: 2500 });
  await studioScreenshot(page, 'point-missing');
  await point.click();
  const hint = page.getByText(selectPrompt);
  await hint.waitFor();
  assert.equal(await point.count(), 0);
  await studioScreenshot(page, 'point-picking');
  const position = await page.evaluate(() => {
    const screen = document.querySelector('#screen');
    const input = document.createElement('input');
    input.id = 'fixture-typed-text';
    input.value = 'Keep this';
    screen.append(input);
    screen.scrollTop = 180;
    return screen.scrollTop;
  });
  await page.evaluate(() => window.guidePanel.changed());
  assert.equal(await hint.count(), 1);
  assert.equal(await page.locator('#fixture-typed-text').inputValue(), 'Keep this');
  assert.equal(await page.locator('#screen').evaluate(node => node.scrollTop), position);
  await page.locator('#point-picker').getByRole('button', { name: 'Cancel' }).click();
  await hint.waitFor({ state: 'hidden' });
  await page.evaluate(() => window.finishPoint({ result: { cancelled: true } }));
  assert.deepEqual(await page.evaluate(() => studioActions.filter(request => request.action.startsWith('studio.point.'))), [
    { action: 'studio.point.start', body: { point: '1.2' } }, { action: 'studio.point.result' }, { action: 'studio.point.cancel' },
  ]);
});

test('pointing from a scrolled row keeps Cancel in view', async t => {
  const rows = Array.from({ length: 7 }, (_, i) => ({ ...asWanted, name: `Other field ${i + 1}` }));
  const page = await holdPoint(t, { 'studio.work': {
    result: { ...pointWork, page: { ...pointWork.page, parts: [...rows, pointRow] } },
  } });
  await page.getByRole('button', { name: 'Select on page', exact: true }).click();
  const cancel = page.locator('#point-picker').getByRole('button', { name: 'Cancel' });
  await cancel.waitFor();
  const bodyScroll = await page.locator('#screen').evaluate(node => node.scrollTop);
  assert.ok(bodyScroll > 0);
  const box = await cancel.boundingBox();
  assert.ok(box.y >= 0 && box.y + box.height <= 600);
  await studioScreenshot(page, 'point-scrolled-picking');
  await page.keyboard.press('Escape');
  await cancel.waitFor({ state: 'hidden' });
  assert.ok(await page.evaluate(() => studioActions.some(request => request.action === 'studio.point.cancel')));
});

test('pointing shows the success and each refusal at the top of the column', async t => {
  const locator = 'the field named “token_name”';
  const repair = { step: 1, label: 'Choose a name', name: 'Token name', locator,
    role: 'field', pageName: 'Token name', previous: 'the field labelled “Token title”',
    changed: ['the Token name fill', 'the name check'],
    skipped: [{ shape: 'its name within its form', reason: 'It contains a personal value from this session.' }] };
  const findings = [{ where: 'recipe.json', line: 12, kind: 'personal value (login)' }];
  for (const [key, result, text, kind] of [
    ['repaired', { repair }, 'Repaired step 1 “Choose a name”', 'draft'],
    ['wrong-element', { pending: true, unusable: 'That is not a text field.', prompt: selectPrompt }, 'That is not a text field.', 'draft'],
    ['no-locator', { pending: true, unusable: 'That control’s selector contains a personal value.', prompt: 'Select another control, or edit the recipe file.',
      skipped: [{ shape: 'its ID', reason: 'It contains a personal value from this session.' }] }, 'That control’s selector contains a personal value.', 'draft'],
    ['draft-refusal', { findings, lead: 'Draft not repaired. Remove the values below in an edited copy at the path under Recipe file, then press Take in.' }, 'Draft not repaired.', 'draft'],
    ['guide-refusal', { findings: [{ ...findings[0], where: 'guides/example-new-token.json' }], lead: 'Guide not repaired. Remove the values below from the open guide’s file under guides/, then select again.' }, 'Guide not repaired.', 'guide'],
  ]) {
    await t.test(key, async t => {
      const old = { ...pointWork, kind };
      const next = result.repair ? { ...old, page: { ...old.page, parts: [{ ...asWanted, point: '2.1', repaired: true }] }, handoffDiffers: true } : old;
      const page = await holdPoint(t, {
        'studio.work': [{ result: old }, { result: old }, { result: next }],
      });
      await page.getByRole('button', { name: 'Select on page', exact: true }).click({ timeout: 2500 });
      await page.waitForFunction(() => typeof window.finishPoint === 'function');
      await page.locator('#screen').evaluate(node => { node.scrollTop = node.scrollHeight; });
      await page.evaluate(result => window.finishPoint({ result }), result);
      const message = page.locator(result.pending ? '#point-picker' : '#work-message');
      await message.getByText(text, { exact: false }).waitFor();
      const box = await message.boundingBox();
      assert.ok(box.y >= 0 && box.y + box.height <= 600);
      if (result.repair) {
        const disclosure = message.locator('details');
        assert.equal(await disclosure.evaluate(node => node.open), false);
        await page.getByText('found once', { exact: false }).waitFor();
        await page.getByRole('button', { name: 'Select again' }).waitFor();
        await page.getByText('press Write out, then Replace the file', { exact: false }).waitFor();
        await studioScreenshot(page, 'point-repaired');
        await disclosure.getByText('How the studio chose').click();
        assert.match(await disclosure.innerText(), /Token title[\s\S]*personal value/);
        assert.match(await disclosure.innerText(), /Skipped its name within its form/);
        await studioScreenshot(page, 'point-how-chosen');
      } else {
        if (result.findings) await message.getByText(`${result.findings[0].where}, line 12`, { exact: false }).waitFor();
        if (result.pending) assert.ok(await message.getByRole('button', { name: 'Cancel' }).isVisible());
        await studioScreenshot(page, `point-${key}`);
      }
    });
  }
});

test('pointing advice belongs only to rows that can be repaired', async t => {
  const blocked = 'This guide has a draft. Go back to Home and open the draft to repair it.';
  const parts = [
    { ...pointRow, name: 'Numbered', found: 1, verdict: 'ok', lookedFor: '', notes: ['This locator names one account or token by its number.'] },
    { ...pointRow, name: 'Scoped', found: 2, scope: 2, verdict: 'many', lookedFor: 'Looked for the choice inside the group.' },
    { ...pointRow, name: 'Hand-written', lookedFor: 'Found no link matching the hand-written CSS selector “.read-more”.' },
    { name: 'Count', roles: ['Reads'], found: 0, verdict: 'ok', notes: ['Looks for a hand-written selector. To change this, edit the recipe file, then press Take in.'] },
    { name: 'Generate token', kind: 'button', roles: ['Reads', 'Next'], found: 0, verdict: 'ok', read: 'none', point: '1.3', pointAdvice: 'If the page still has this button, select it on the page.' },
  ];
  const page = await openPanel(t, { result: { ...pointWork, page: { ...pointWork.page, parts } } });
  const rows = page.locator('.page-parts > li');
  for (const name of ['Numbered', 'Scoped', 'Hand-written']) {
    const title = page.getByText(`Fills, Reads: ${name} field`, { exact: true });
    const row = rows.filter({ has: title });
    await row.getByRole('button', { name: 'Select on page' }).waitFor({ timeout: 2500 });
    assert.doesNotMatch(await row.innerText(), /edit the recipe file|then press Take in/);
  }
  assert.match(await rows.filter({ hasText: /^Reads: Count/ }).innerText(), /recipe file/);
  const next = rows.filter({ hasText: /^Reads, Next: Generate token/ });
  assert.match(await next.innerText(), /If the page still has this button/);
  await studioScreenshot(page, 'point-row-advice');
  await next.scrollIntoViewIfNeeded();
  await studioScreenshot(page, 'point-row-advice-scrolled');

  const guide = await openPanel(t, { result: { ...guideWork, runs: true,
    page: { line: pageStep, parts: [{ ...missing, lookedFor: pointRow.lookedFor, pointAdvice: blocked }] },
  } });
  const written = guide.locator('.page-parts > li');
  await written.getByText(blocked, { exact: true }).waitFor();
  assert.equal(await written.getByRole('button').count(), 0);
  await studioScreenshot(guide, 'point-guide-has-draft');
});

test('the page report shows the guide’s reading in the page’s words', async t => {
  const expected = 'The guide above the page shows step 2 “Set access”.';
  for (const [state, report, words] of [
    ['step-as-wanted', { line: pageStep, parts: [asWanted] }, /Token name[\s\S]*as wanted/],
    ['part-differs', { line: pageStep, parts: [{ name: 'Expiration', kind: 'menu', roles: ['Fills', 'Reads'], found: 1, read: '30 days', wants: '7 days', verdict: 'differs' }] }, /differs: shows 30 days, expected 7 days/],
    ['not-set-yet', { line: pageStep, parts: [{ ...asWanted, read: undefined, verdict: 'pending' }] }, /found once · not set yet, expected/],
    ['part-not-found', { line: pageStep, parts: [missing] }, /expected guide-studio test 2026-12-21[\s\S]*Found no field labelled “Token title”[\s\S]*change this locator/],
    ['two-matches', { line: expected, parts: [{ ...missing, name: 'Confirm', kind: 'button', roles: ['Next'], wants: undefined, found: 2, verdict: 'many', lookedFor: `Looked for the button “Confirm”. ${repairLocator}` }] }, /found 2[\s\S]*the button “Confirm”[\s\S]*change this locator/i],
    ['ambiguous-scope', { line: expected, parts: [{ ...missing, name: 'Access', kind: 'menu', wants: 'Read-only', found: 2, scope: 2, verdict: 'many',
      lookedFor: "Looked for the field labelled “Access” inside the form that posts to “/settings”. To fix it, narrow this locator's container in the recipe file, then press Take in." }] }, /found 2 · 2 matching containers[\s\S]*narrow this locator's container/],
    ['discarded-reply', { line: "The guide discarded the page's reply: The page reported a check that step 1 does not define.", discarded: true }, /discarded the page's reply/],
    ['next-action', { line: expected, parts: [{ name: 'Generate token', kind: 'button', roles: ['Next'], found: 1, verdict: 'ok' }] }, /Next: Generate token button[\s\S]*found once/],
    ['interruption', { line: 'This page shows “Sign in”.' }, /This page shows “Sign in”/],
    ['off-route', { line: 'Open the token page.' }, /Open the token page/],
    ['other-origin', { line: 'This page is on another site. The guide reads nothing here.' }, /on another site/],
    ['loading', { line: 'Reading the page…' }, /Reading the page…/],
    ['no-match', { line: 'The guide above the page shows no open step.' }, /shows no open step/],
    ['unlisted-language', { line: 'This page is in French, which the recipe does not support.' }, /This page is in French/],
    ['no-page-language', { line: 'The page did not say what language it uses.' }, /The page did not say what language it uses/],
    ['could-not-read', { line: pageStep, notice: 'The studio could not read this page.', parts: [{ name: 'Token name', kind: 'field' }] }, /could not read this page/],
    ['all-done', { line: 'Step 3 “Copy the token” is done on this page.', parts: [{ name: 'Token field', kind: 'field', roles: ['Token'], found: 1, verdict: 'ok', action: 'The studio reads no token.' }] }, /is done on this page[\s\S]*reads no token/],
    ['conditional-next-action', { line: expected, parts: [{ name: 'Regenerate', kind: 'button', roles: ['Next'], found: 1, verdict: 'ok',
      notes: ['The guide offers this action only if the field labelled “Expiration” meets this check: before 2026-12-28 (does not pass). To change this, edit the recipe file, then press Take in.'] }] }, /Next: Regenerate button[\s\S]*only if the field labelled “Expiration”[\s\S]*before 2026-12-28[\s\S]*edit the recipe file/],
    ['hidden-login', { line: expected, parts: [{ name: 'Account menu', kind: 'button', hidden: '(hidden: login)', found: 1, verdict: 'ok' }] }, /Account menu[\s\S]*Page name \(hidden: login\)/],
  ]) {
    await t.test(state, async t => {
      const requests = [];
      const currentAddress = state === 'other-origin' ? 'https://signin.example.test/auth' : address;
      const page = await openPanel(t, { result: { ...guideWork, address: currentAddress, runs: true, page: report } }, requests);
      await page.getByRole('heading', { name: guideWork.title }).waitFor();
      const region = page.getByRole('region', { name: reportTitle });
      assert.match(await region.innerText({ timeout: 1000 }), words);
      if (state === 'not-set-yet') {
        const progress = region.getByText(/found once · not set yet/);
        const color = await progress.evaluate(node => [
          getComputedStyle(node).color, getComputedStyle(node.parentElement).color,
        ]);
        assert.equal(color[0], color[1]);
      }
      if (state === 'part-not-found' || state === 'two-matches') {
        assert.equal(await region.locator('.page-part-differs').count(), 1);
      }
      assert.deepEqual([...new Set(requests)], [studioOrigin]);
      await studioScreenshot(page, `page-${state}`);
    });
  }
});

test('the page report is absent when no step runs and separate from the recipe check', async t => {
  const failure = { owner: 'The recipe', place: 'routes', text: 'a required value is missing' };
  const work = { ...guideWork, runs: false, failures: [failure] };
  const page = await openPanel(t, [{ result: work }, {
    result: { ...work, runs: true, page: { line: pageStep, parts: [missing] } },
  }]);
  await page.getByRole('heading', { name: guideWork.title }).waitFor();
  const report = page.getByRole('region', { name: reportTitle });
  const left = page.getByRole('region', { name: 'What is left' });
  assert.equal(await report.count(), 0);
  await studioScreenshot(page, 'page-no-steps-run');
  await page.evaluate(() => window.guidePanel.changed());
  assert.doesNotMatch(await report.innerText(), /a required value is missing/);
  assert.doesNotMatch(await left.innerText(), /the field labelled “Token title”/);
  assert.ok((await report.boundingBox()).y < (await left.boundingBox()).y);
});

const playWork = { ...guideWork, runs: true, page: { line: pageStep, parts: [asWanted] } };
const routeAdvice = "If you expected this step here, check the guide's routes in the recipe file, then press Take in.";
const firstPlay = {
  expects: 1, shown: true, steps: ['expected', '', ''],
  line: 'The play expects step 1 “Choose a name”. This page shows it.',
};
const secondPlay = {
  expects: 2, shown: true, steps: ['passed', 'expected', ''],
  line: 'The play expects step 2 “Set access”. This page shows it.',
};

test('pointing at a marker uses the handle of the expected or passed-over step', async t => {
  const marker = { lookedFor: 'the heading “Choose a name”', found: 0, point: '1.3',
    advice: 'If this is the right page, select the step’s form or heading.' };
  const finished = 'Step 1 “Choose a name” is done on this page.';
  for (const [state, play, line, handle] of [
    ['between', { ...firstPlay, shown: false, between: true, marker,
      line: 'The play expects step 1 “Choose a name”. Go on to the page that shows it.' }, 'The guide above the page shows no open step.', '1.3'],
    ['finished-step', { ...secondPlay, shown: false, marker: { ...marker, lookedFor: 'the heading “Choose access”', point: '1.4' },
      line: 'The play expects step 2 “Set access”. Continue until the next step appears.' }, finished, '1.4'],
    ['passed-over', { ...secondPlay, passedOver: [{ ...marker, step: 1, label: 'Choose a name', point: '1.5' }] },
      'The guide above the page shows step 2 “Set access”.', '1.5'],
    ['off-routes', { ...firstPlay, shown: false, between: true, line: 'The play expects step 1 “Choose a name”. Go on to the page that shows it.',
      marker: { ...marker, point: undefined, offRoute: true,
        advice: routeAdvice } }, 'Open the token page.'],
  ]) {
    await t.test(state, async t => {
      const work = { ...pointWork, steps: guideWork.steps, page: { line }, play };
      const repairedPlay = state === 'finished-step' ? secondPlay : firstPlay;
      const repair = { step: repairedPlay.expects, label: work.steps[repairedPlay.expects - 1], name: "the step's marker",
        locator: 'the form that posts to “/settings/tokens”' };
      const repairedPage = state === 'finished-step'
        ? { line: 'The guide above the page shows step 2 “Set access”.',
          parts: [{ name: 'Access', kind: 'menu', roles: ['Fills', 'Reads'], found: 1, verdict: 'pending', wants: 'Read-only' }] }
        : { line: pageStep, parts: [asWanted] };
      const repaired = { ...work, page: repairedPage, play: repairedPlay };
      const page = await holdPoint(t, {
        'studio.work': [{ result: work }, { result: work }, { result: repaired }],
        'studio.point.start': { result: { name: "the step's marker", prompt: 'Click anywhere in the form.' } },
      });
      const region = page.getByRole('region', { name: reportTitle });
      const pick = region.getByRole('button', { name: 'Select on page', exact: true });
      const error = page.locator('#work-message').getByRole('alert');
      const noError = async () => assert.equal(await error.count(), 0);
      await region.getByRole('heading', { name: reportTitle }).waitFor();
      if (!handle) {
        assert.equal(await pick.count(), 0);
        assert.doesNotMatch(await region.innerText(), /not found|check the guide's routes/i);
        await region.getByText('If this page should show it', { exact: true }).click();
        await region.getByText(/check the guide's routes/i).waitFor();
        assert.doesNotMatch(await region.innerText(), /This page shows it/);
        await noError();
        await studioScreenshot(page, 'marker-off-routes');
        return;
      }
      if (play.marker) {
        assert.equal(await pick.isVisible(), false);
        await noError();
        if (state === 'finished-step') await studioScreenshot(page, 'marker-finished-step-closed');
        await region.getByText('If this page should show it', { exact: true }).click();
      }
      await pick.waitFor({ timeout: 1500 });
      await noError();
      await studioScreenshot(page, `marker-${state}`);
      await pick.click();
      await page.waitForFunction(() => typeof window.finishPoint === 'function');
      assert.doesNotMatch(await region.innerText(), /Go on to the page|Continue until the next step/);
      const start = await page.evaluate(() => studioActions.find(request => request.action === 'studio.point.start'));
      assert.deepEqual(start.body, { point: handle });
      await page.evaluate(repair => window.finishPoint({ result: { repair } }), repair);
      await region.getByText(repairedPlay.line, { exact: true }).waitFor({ timeout: 1500 });
      await noError();
    });
  }
});

test('a play opens marker diagnostics for ambiguity only on the routes', async t => {
  const expects = 'The play expects step 1 “Choose a name”.';
  const line = `${expects} Go on to the page that shows it.`;
  const makeWork = (path, found, offRoute = false) => ({
    result: {
      ...playWork, address: `https://${site}${path}`,
      pagePath: path,
      page: { line: offRoute ? 'Open the token page.' : 'The guide above the page shows no open step.' },
      play: { ...firstPlay, line: !offRoute && found >= 2 ? expects : line, shown: false, between: true, marker: {
        lookedFor: 'the heading “Choose a name”', found, offRoute,
        advice: offRoute ? routeAdvice : repairLocator,
      } },
    },
  });
  const page = await openPanel(t, [makeWork('/settings', 0), makeWork('/settings/apps', 2), makeWork('/settings/profile', 2, true), makeWork('/settings', 0)]);
  const region = page.getByRole('region', { name: reportTitle });
  const disclosure = region.getByText('If this page should show it', { exact: true });
  const repair = /change this locator in the recipe file/i;
  await region.getByText(line, { exact: true }).waitFor();
  assert.doesNotMatch(await region.innerText(), repair);
  await disclosure.click({ timeout: 1000 });
  assert.match(await region.innerText(), repair);
  await page.evaluate(() => window.guidePanel.navigated());
  assert.match(await region.innerText(), /\/settings\/apps[\s\S]*found 2/i);
  assert.doesNotMatch(await region.innerText(), /Go on to the page/);
  await page.evaluate(() => window.guidePanel.navigated());
  assert.match(await region.innerText(), /\/settings\/profile[\s\S]*Go on to the page/);
  assert.doesNotMatch(await region.innerText(), /found 2|check the guide's routes/i);
  await disclosure.click();
  assert.match(await region.innerText(), /not on the guide's routes[\s\S]*found 2[\s\S]*check the guide's routes/i);
  await page.evaluate(() => window.guidePanel.navigated());
  assert.doesNotMatch(await region.innerText(), repair);
});

test('a failed reading does not repeat the match count as a reading', async t => {
  const parts = [
    { ...missing, roles: ['Fills', 'Reads'], read: 'not read: the control did not find exactly one element' },
    { ...missing, name: 'Confirm', roles: ['Reads'], found: 2, verdict: 'many', read: 'not read: the control did not find exactly one element' },
  ];
  const page = await openPanel(t, { result: { ...playWork, page: { line: pageStep, parts } } });
  const region = page.getByRole('region', { name: reportTitle });
  const rows = await region.getByRole('listitem').allInnerTexts();
  assert.match(rows[0], /Fills, Reads: Token name field[\s\S]*Found no field labelled “Token title”/);
  assert.doesNotMatch(rows[0], /not found/);
  assert.match(rows[1], /Can’t read it: found 2/);
  assert.doesNotMatch(rows.join('\n'), /not read|exactly one element/i);
});

test('a valid host reading stays visible with empty or unavailable inspection counts', async t => {
  const parts = [
    { name: 'Selected repositories', kind: 'list', roles: ['Reads'], found: 0, verdict: 'differs', read: 'missing octo/fixture', wants: 'all of octo/fixture' },
    { name: 'Expiration', kind: 'menu', roles: ['Reads'], verdict: 'ok', read: '30 days', wants: '30 days' },
  ];
  const page = await openPanel(t, { result: { ...playWork, page: { line: pageStep, parts } } });
  const region = page.getByRole('region', { name: reportTitle });
  const rows = await region.getByRole('listitem').allInnerTexts();
  assert.match(rows[0], /found 0 · differs: shows missing octo\/fixture/);
  assert.match(rows[1], /as wanted · 30 days/);
});

test('play starts, starts over, and ends from the page report', async t => {
  const work = play => ({ result: { ...playWork, play } });
  const page = await studioPage(t, browser, { width: 400, height: 600 }, 'index.html', {
    'studio.work': [work(), work(firstPlay), work(secondPlay), work(firstPlay), work()],
    'studio.play.start': [work(firstPlay), work(firstPlay)],
    'studio.play.end': work(),
  });
  const region = page.getByRole('region', { name: reportTitle });
  const outline = page.getByRole('region', { name: 'Outline' });
  await region.getByRole('button', { name: 'Play', exact: true }).click({ timeout: 1500 });
  await region.getByText(firstPlay.line, { exact: true }).waitFor();
  await studioScreenshot(page, 'play-start');
  await page.evaluate(() => window.guidePanel.changed());
  await region.getByText(secondPlay.line, { exact: true }).waitFor();
  await region.getByRole('button', { name: 'Play again' }).click();
  await region.getByText(firstPlay.line, { exact: true }).waitFor();
  await region.getByRole('button', { name: 'End play' }).press('Enter');
  await region.getByRole('button', { name: 'Play', exact: true }).waitFor();
  await page.locator('button:focus', { hasText: /^Play$/ }).waitFor();
  assert.doesNotMatch(await outline.innerText(), /expected|passed/);
  assert.deepEqual(await page.evaluate(() => studioActions.filter(({ action }) => action.startsWith('studio.play.'))),
    [{ action: 'studio.play.start' }, { action: 'studio.play.start' }, { action: 'studio.play.end' }]);
  await studioScreenshot(page, 'play-ended');
});

test('play names what is shown and what was skipped without a failure', async t => {
  const marker = { lookedFor: 'the heading “Choose a name”', found: 0 };
  const notShown = { ...firstPlay, shown: false, line: 'The play expects step 1 “Choose a name”.' };
  const between = { ...notShown, between: true, line: `${notShown.line} Go on to the page that shows it.` };
  for (const [name, play, report, words] of [
    ['between', { ...between, marker: { ...marker, advice: repairLocator } },
      { line: 'The guide above the page shows no open step.' }, /Go on to the page that shows it/],
    ['off-route', { ...between, marker: { ...marker, found: 1, offRoute: true, advice: routeAdvice } },
      { line: 'Open the token page.' }, /Go on to the page that shows it/],
    ['other-origin', { ...firstPlay, shown: false, line: 'The play expects step 1 “Choose a name”.' },
      { line: 'This page is on another site. The guide reads nothing here.' }, /expects step 1[\s\S]*on another site/],
    ['interruption', notShown,
      { line: 'This page shows “Sign in”.' }, /This page shows “Sign in”/],
    ['passed-over', { ...secondPlay, steps: ['passedOver', 'expected', ''], passedOver: [{ ...marker, step: 1, label: 'Choose a name' }] },
      { line: 'The guide above the page shows step 2 “Set access”.', parts: [{ name: 'Access', kind: 'group', roles: ['Marker'], found: 1 }] },
      /Passed over step 1 “Choose a name”: its marker was not found/],
    ['earlier-step', { ...secondPlay, shown: false,
      line: 'The play expects step 2 “Set access”.' },
      { ...playWork.page, line: 'Step 1 “Choose a name” is done on this page.' }, /Step 1 “Choose a name” is done on this page/],
    ['earlier-incomplete', { ...secondPlay, shown: false,
      line: 'The play expects step 2 “Set access”. Finish the earlier step on this page first.',
      earlier: 'Step 1 no longer passes on this page.' },
      { line: pageStep, parts: [{ ...asWanted, read: undefined,
        wants: 'the test token name', verdict: 'pending' }] }, /Finish the earlier step[\s\S]*shows step 1[\s\S]*no longer passes[\s\S]*not set yet/],
    ['complete', { expects: 0, shown: false, steps: ['passed', 'passed', 'passed'], line: 'The play has seen every step pass.' },
      { line: 'Step 3 “Copy the token” is done on this page.' }, /seen every step pass/],
  ]) {
    await t.test(name, async t => {
      const page = await openPanel(t, { result: { ...playWork, play, page: report } });
      const region = page.getByRole('region', { name: reportTitle });
      const text = await region.innerText();
      assert.match(text, words);
      assert.equal(await page.getByRole('alert').count(), 0);
      await studioScreenshot(page, `play-${name}`);
    });
  }
});

test('play marks a long outline in words and keeps an action result in view', async t => {
  const steps = Array.from({ length: 40 }, (_, i) => `Step ${i + 1}`);
  const marks = steps.map((_, i) => i === 36 ? 'passedOver' : i < 38 ? 'passed' : i === 38 ? 'expected' : '');
  const work = { ...playWork, steps, play: { ...secondPlay, expects: 39, steps: marks,
    line: 'The play expects step 39 “Step 39”. This page shows it.' } };
  const page = await studioPage(t, browser, { width: 400, height: 600 }, 'index.html', {
    'studio.work': { result: work }, 'studio.page.capture': { result: { capture } },
  });
  const outline = page.getByRole('region', { name: 'Outline' });
  const rows = outline.getByRole('listitem').filter({ hasText: /^Step (3[7-9]|40)\b/ });
  await rows.last().waitFor();
  assert.deepEqual((await rows.allInnerTexts()).map(text => text.replace(/\s+/g, ' ')), [
    'Step 37 passed over', 'Step 38 passed earlier', 'Step 39 expected', 'Step 40',
  ]);
  await holdReply(page, 'studio.page.capture');
  await page.getByRole('button', { name: 'Capture this page' }).click();
  await rows.last().scrollIntoViewIfNeeded();
  await page.evaluate(capture => answer({ capture }), capture);
  const message = page.locator('#work-message').getByText(/Captured 003-settings.html/);
  await message.waitFor();
  assert.ok((await message.boundingBox()).y >= 0);
  await studioScreenshot(page, 'play-long-outline');
});

test('the page report keeps the scroll position and expanded parts on refresh', async t => {
  const report = { line: pageStep, parts: Array.from({ length: 20 }, (_, i) => ({ ...asWanted, name: `Field ${i + 1}` })) };
  const work = { ...guideWork, runs: true, page: report };
  const page = await openPanel(t, [
    { result: work },
    { result: { ...work, page: { ...report, line: 'Step 1 “Choose a name” is done on this page.' } } },
  ]);
  await page.getByRole('heading', { name: guideWork.title }).waitFor();
  const region = page.getByRole('region', { name: reportTitle });
  assert.equal(await region.getByRole('listitem').count(), 8);
  await region.getByText('12 more parts', { exact: true }).scrollIntoViewIfNeeded();
  await studioScreenshot(page, 'page-many-parts-folded');
  await region.getByText('12 more parts', { exact: true }).click();
  await region.getByRole('listitem').filter({ hasText: 'Field 20' }).scrollIntoViewIfNeeded();
  await studioScreenshot(page, 'page-many-parts-open');
  const screen = page.locator('#screen');
  const scroll = await screen.evaluate(node => node.scrollTop);
  assert.ok(scroll > 0);
  await page.evaluate(() => window.guidePanel.changed());
  assert.match(await region.innerText(), /is done on this page/);
  assert.equal(await region.getByRole('listitem').count(), 20);
  assert.equal(await screen.evaluate(node => node.scrollTop), scroll);
});

test('the panel shows a read-only outline for each kind of work', async t => {
  for (const work of [draftWork, guideWork, { kind: 'site', site, address }]) {
    await t.test(work.kind, async t => {
      const page = await openPanel(t, { result: work });
      const title = work.kind === 'draft' ? `${work.name} (draft recipe)` : work.title || site;
      await page.getByRole('heading', { name: title, exact: true }).waitFor();
      assert.equal(await page.getByText(work.kind === 'site' ? 'Exploring this site' : `Site: ${site}`, { exact: true }).count(), 1);
      await studioScreenshot(page, `work-${work.kind}`);
      const thisPage = page.getByRole('region', { name: 'Capture and mark' });
      assert.equal(await thisPage.getByText(address, { exact: true }).count(), 1);
      const outline = page.getByRole('region', { name: 'Outline' });
      if (work.kind === 'guide') {
        assert.match(await outline.innerText(), /Provider: example · Version 7/);
        assert.deepEqual(await outline.locator('ul li').allTextContents(), guideWork.interruptions);
        assert.deepEqual(await outline.locator('ol li').allTextContents(), guideWork.steps);
      } else {
        assert.equal(await outline.getByText(work.kind === 'draft' ? 'No steps yet.' : 'Start a guide to see its recipe here.', { exact: true }).count(), 1);
      }
      assert.equal(await outline.locator('button, input, select, textarea, [contenteditable], a[href]').count(), 0);
    });
  }
  await t.test('recipe without a site', async t => {
    const page = await openPanel(t, { result: { ...guideWork, site: '', address: '' } });
    await page.getByText('No page to capture.').waitFor();
    await page.getByRole('region', { name: 'Capture and mark' }).evaluate(node => node.scrollIntoView({ block: 'start' }));
    await studioScreenshot(page, 'work-recipe-without-site');
  });
});

test('a page change refreshes the address from studio.work', async t => {
  const page = await openPanel(t, [{ result: { ...draftWork, address: '' } }, { result: draftWork }]);
  await page.getByRole('heading', { name: draftWork.name }).waitFor();
  const thisPage = page.getByRole('region', { name: 'Capture and mark' });
  assert.equal(await thisPage.getByText('Loading the page…', { exact: true }).count(), 1);
  await thisPage.evaluate(node => node.scrollIntoView({ block: 'start' }));
  await studioScreenshot(page, 'work-address-loading');
  await page.evaluate(() => window.guidePanel.navigated());
  assert.equal(await thisPage.getByText(address, { exact: true }).count(), 1);
  assert.deepEqual(await page.evaluate(() => window.studioActions), [{ action: 'studio.work' }, { action: 'studio.page.collect' }, { action: 'studio.work' }]);
});

test('What is left shows failures and a file change above a 40-step outline', async t => {
  const steps = Array.from({ length: 40 }, (_, index) => `Step ${index + 1}`);
  const failures = [
    { owner: 'The recipe', place: 'routes', text: 'a required value is missing' },
    { owner: 'Step 2 “Step 2”', step: 2, place: 'marker', text: 'a required value is missing' },
  ];
  const work = { ...guideWork, steps, failures, runs: false };
  const page = await openPanel(t, [
    { result: { ...work, fileChange: { applied: true } } },
    { result: { ...work, fileChange: { failures: [{ owner: 'The recipe', text: 'the recipe is not one JSON object' }] } } },
    { result: { ...work, fileChange: { gone: true } } },
  ]);
  await page.getByRole('heading', { name: guideWork.title }).waitFor();
  const left = page.getByRole('region', { name: 'What is left' });
  assert.equal(await left.count(), 1);
  assert.match(await left.innerText(), /No steps run until the site address, page routes, and supported languages pass the recipe check/);
  assert.deepEqual(await left.getByRole('listitem').allTextContents(), [
    'Missing from the recipe: page routes.',
  ]);
  assert.match(await left.innerText(), /See Outline for step details/);
  const note = page.locator('#guide-file-change');
  assert.match(await note.innerText(), /guides\/example-token\.json changed and was applied/);
  const outline = page.getByRole('region', { name: 'Outline' });
  const labels = [...steps];
  labels[1] += 'marker: a required value is missing.';
  assert.deepEqual(await outline.locator('ol li').allTextContents(), labels);
  assert.ok((await note.boundingBox()).y < (await left.boundingBox()).y);
  assert.ok((await left.boundingBox()).y < (await outline.boundingBox()).y);

  await page.evaluate(() => window.guidePanel.changed());
  assert.match(await note.innerText(), /changed and was not applied[\s\S]*the recipe is not one JSON object/);
  await page.evaluate(() => window.guidePanel.changed());
  assert.match(await note.innerText(), /guides\/example-token\.json is gone/);
  assert.deepEqual(await outline.locator('ol li').allTextContents(), labels);
});

test('a studio work change redraws without losing a typed name or mark part', async t => {
  const explored = { kind: 'site', site, address };
  const page = await openStudio(t, {
    'studio.explore': { result: { site, name: 'example-' } },
    'studio.work': [{ result: null }, { result: explored }, { result: explored },
      { result: { ...explored, address: `${address}/edited` } }],
    'studio.mark.start': { result: null },
    'studio.mark.result': { result: { sources: [{ from: 'text', value: 'Signed in as Sam', parts: ['Signed', 'in', 'as', 'Sam'] }] } },
  });
  await page.getByLabel('HTTPS address').fill(address);
  await page.getByRole('button', { name: 'Explore', exact: true }).click();
  const name = page.getByLabel('Guide name');
  await name.fill('unfinished-guide');
  await page.getByRole('button', { name: 'Mark a personal value' }).click();
  const part = page.getByLabel('Part', { exact: true });
  await part.selectOption('Sam');
  await page.evaluate(() => window.guidePanel.changed());
  assert.equal(await page.locator('#page-address').textContent(), `${address}/edited`);
  assert.equal(await name.inputValue(), 'unfinished-guide');
  assert.equal(await part.inputValue(), 'Sam');
  assert.equal(await page.evaluate(() => studioActions.at(-1).action), 'studio.work');
});

test('Recipe file offers an explicit replacement and keeps results in view', async t => {
  const handoff = '.studio/handoff/example.com/example-token/recipe.json';
  const steps = Array.from({length: 40}, (_, i) => `Step ${i + 1}`);
  const requests = [];
  const page = await openStudio(t, {
    'studio.work': { result: { ...guideWork, handoff, steps } },
    'studio.handoff.write': [{ result: { differs: true } }, { result: { path: handoff } },
      { result: { findings: [{ where: 'recipe.json', line: 4, kind: 'email address' }] } }],
    'studio.handoff.take': { result: { findings: [{ where: 'recipe.json', line: 4, kind: 'email address' }] } },
  }, requests);
  await page.getByRole('heading', { name: guideWork.title }).waitFor();
  const recipe = page.getByRole('region', { name: 'Recipe file' });
  assert.equal(await recipe.count(), 1);
  assert.match(await recipe.innerText(), /\.studio\/handoff\/example\.com\/example-token\/recipe\.json/);
  await recipe.getByRole('button', { name: 'Write out', exact: true }).click();
  await recipe.getByText('recipe.json already has different contents.', { exact: false }).waitFor();
  await studioScreenshot(page, 'work-recipe-conflict');
  assert.equal(await recipe.getByRole('button', { name: 'Take in', exact: true }).count(), 1);
  assert.equal(await recipe.getByRole('button', { name: 'Cancel', exact: true }).count(), 1);
  await recipe.getByRole('button', { name: 'Replace the file' }).click();
  const message = page.locator('#work-message');
  await message.getByText(`Wrote the recipe to ${handoff}.`).waitFor();
  await studioScreenshot(page, 'work-recipe-written');
  assert.deepEqual(await page.evaluate(() => studioActions.find(r => r.body?.replace)), {
    action: 'studio.handoff.write', body: { replace: true },
  });
  await recipe.getByRole('button', { name: 'Take in', exact: true }).click();
  await message.getByText('recipe.json, line 4: email address.').waitFor();
  await page.getByText('Step 40', { exact: true }).scrollIntoViewIfNeeded();
  assert.ok((await message.boundingBox()).y >= 0);
  await studioScreenshot(page, 'work-take-in-refused');
  await recipe.getByRole('button', { name: 'Write out', exact: true }).click();
  await message.getByText('Recipe not written. Remove the values below from the open guide’s file under guides/, then press Write out.').waitFor();
  await studioScreenshot(page, 'work-write-out-refused');
  assert.deepEqual([...new Set(requests)], [studioOrigin]);
});

const importedDraft = {
  ...draftWork,
  title: 'Demo play', service: 'github', version: 1,
  handoff: '.studio/handoff/example.com/example-new-token/recipe.json',
  steps: ['Choose an expiration date', 'Limit repository access'],
  failures: [{
    owner: 'Step 2 “Limit repository access”', step: 2,
    place: 'by-hand sentence', text: 'a required value is missing',
  }],
  runs: true,
};

async function takeInDraft(t, imported = importedDraft) {
  const page = await openStudio(t, {
    'studio.work': [{ result: { ...draftWork, handoff: importedDraft.handoff,
      steps: Array.from({ length: 40 }, (_, i) => `Old step ${i + 1}`) } }, { result: imported }],
    'studio.handoff.take': { result: imported },
  });
  await page.getByRole('button', { name: 'Take in' }).click();
  await page.getByRole('region', { name: 'Outline' }).getByText('Choose an expiration date', { exact: true }).waitFor();
  return page;
}

test('Take in confirms the number of steps and recipe problems', async t => {
  const page = await takeInDraft(t);
  assert.equal(await page.locator('#work-message').innerText(), 'Draft updated from recipe.json. 2 steps, 1 problem.');
  assert.match(await page.getByRole('region', { name: 'What is left' }).innerText(), /See Outline for step details/);
  await studioScreenshot(page, 'work-draft-imported');
});

test('taking in an unchanged file during play returns focus to the report', async t => {
  const active = { ...importedDraft, play: { ...firstPlay,
    line: 'The play expects step 1 “Choose an expiration date”. This page shows it.' },
  page: { line: 'The guide above the page shows step 1 “Choose an expiration date”.',
    parts: [{ ...asWanted, name: 'Expiration', kind: 'menu', read: '7 days', wants: '7 days' }] } };
  const page = await openStudio(t, {
    'studio.work': { result: active },
    'studio.handoff.take': { result: { unchanged: true } },
  });
  await page.getByRole('button', { name: 'Take in' }).click();
  const report = page.getByRole('heading', { name: reportTitle });
  await page.locator(':focus').and(report).waitFor({ timeout: 1500 });
  assert.equal(await page.locator('#screen').evaluate(node => node.scrollTop), 0);
  await studioScreenshot(page, 'work-draft-unchanged');
});

test('the page report keeps the Take in result visible while scrolling the outline', async t => {
  const page = await takeInDraft(t, {
    ...importedDraft,
    steps: [...importedDraft.steps, ...Array.from({ length: 38 }, (_, i) => `Step ${i + 3}`)],
    page: { line: 'The guide above the page shows step 1 “Choose an expiration date”.', parts: [asWanted] },
  });
  const message = page.locator('#work-message');
  await message.getByText('Draft updated from recipe.json. 40 steps, 1 problem.').waitFor();
  await page.getByText('Step 40', { exact: true }).scrollIntoViewIfNeeded();
  const bounds = await message.boundingBox();
  assert.ok(bounds.y >= 0 && bounds.y + bounds.height <= 600);
  await studioScreenshot(page, 'page-scrolled-take-in-result');
});

test('Take in reveals and focuses the outline below a long failure list', async t => {
  const failures = ['title', 'version', 'service', 'credential', 'routes', 'languages', 'opening address']
    .map(place => ({ owner: 'The recipe', place, text: 'a required value is missing' }));
  const page = await takeInDraft(t, {
    ...importedDraft, runs: false,
    title: undefined, service: undefined, version: undefined,
    failures: [...failures, ...importedDraft.failures],
  });
  const outline = page.getByRole('region', { name: 'Outline' });
  const first = outline.getByText('Choose an expiration date', { exact: true });
  const [bounds, visible] = await Promise.all([first.boundingBox(), page.locator('#screen').boundingBox()]);
  assert.ok(bounds.y >= visible.y && bounds.y + bounds.height <= visible.y + visible.height,
    'the first imported step is inside the visible work area');
  assert.equal(await outline.getByRole('heading', { name: 'Outline', exact: true }).evaluate(node => node === document.activeElement), true);
  const remaining = page.getByRole('region', { name: 'What is left' }).getByText('7 other recipe problems', { exact: true });
  const remainingBounds = await remaining.boundingBox();
  assert.ok(remainingBounds.y >= visible.y && remainingBounds.y + remainingBounds.height <= bounds.y,
    'the other issues are discoverable above the Outline without scrolling');
  await remaining.click();
  const grouped = page.getByText('Missing from the recipe: title, version, provider name, credential type, page routes, supported languages, and opening address.', { exact: true });
  await grouped.waitFor();
  await studioScreenshot(page, 'work-recipe-problems');
});

test('a native refresh still reveals the imported outline when it supersedes Take in’s refresh', async t => {
  const page = await openStudio(t, {
    'studio.work': { result: { ...guideWork, name: importedDraft.name, handoff: importedDraft.handoff } },
    'studio.handoff.take': { result: importedDraft },
  });
  await page.getByRole('heading', { name: guideWork.title }).waitFor();
  await page.evaluate(() => {
    const broker = window.webkit.messageHandlers.broker;
    const post = broker.postMessage;
    window.workReads = [];
    broker.postMessage = message => JSON.parse(message).action === 'studio.work'
      ? new Promise(resolve => workReads.push(result => resolve(JSON.stringify({ result }))))
      : post(message);
  });
  await page.getByRole('button', { name: 'Take in' }).click();
  await page.waitForFunction(() => workReads.length === 1);
  await page.evaluate(() => { window.newerRefresh = window.guidePanel.changed(); });
  await page.waitForFunction(() => workReads.length === 2);
  await page.evaluate(imported => workReads[0](imported), importedDraft);
  await page.evaluate(async imported => {
    workReads[1](imported);
    await newerRefresh;
  }, importedDraft);
  assert.equal(await page.evaluate(() => document.activeElement?.textContent), 'Outline');
});

test('the taken-in outline appears before the recipe file and marks the failed step', async t => {
  const page = await takeInDraft(t);
  assert.deepEqual(await page.locator('#screen h2:visible').allTextContents(),
    ['What is left', 'Outline', 'Recipe file', 'Capture and mark', 'Personal values', 'Flow']);
  const outline = page.getByRole('region', { name: 'Outline' });
  const steps = outline.locator('ol > li');
  assert.doesNotMatch(await steps.nth(0).innerText(), /required value is missing/);
  assert.match(await steps.nth(1).innerText(), /Limit repository access[\s\S]*Add instructions for doing this step by hand\./);
  const heading = await outline.getByRole('heading', { name: 'Outline' }).boundingBox();
  assert.ok(heading.y >= 0 && heading.y + heading.height <= 600);
});

test('the visible action result does not cover Capture and mark when scrolling', async t => {
  const work = { ...guideWork, handoff: importedDraft.handoff };
  const page = await openStudio(t, {
    'studio.work': { result: work },
    'studio.handoff.write': { result: { path: work.handoff } },
  });
  await page.getByRole('button', { name: 'Write out' }).click();
  const message = page.locator('#work-message');
  await message.getByText(/Wrote the recipe/).waitFor();
  const heading = page.getByRole('heading', { name: 'Capture and mark', exact: true });
  await heading.evaluate(node => node.scrollIntoView({ block: 'start' }));
  const [resultBox, headingBox] = await Promise.all([message.boundingBox(), heading.boundingBox()]);
  assert.ok(resultBox.y >= 0 && resultBox.y + resultBox.height <= headingBox.y, 'the result must end before the heading');
  assert.ok(headingBox.y + headingBox.height <= 600, 'Capture and mark remains in the viewport');
  await studioScreenshot(page, 'work-capture-and-mark');
});

test('Flow sums replacement counts by kind without listing placeholders', async t => {
  const report = [
    { kind: 'tokenname', count: 1, placeholder: 'label-placeholder' },
    { kind: 'tokenname', count: 1, placeholder: 'label-placeholder-2' },
    { kind: 'other', count: 4, placeholder: 'other-placeholder' },
    { kind: 'other', count: 4, placeholder: 'other-placeholder-2' },
    { kind: 'other', count: 6, placeholder: 'other-placeholder-3' },
    { kind: 'workgroup', count: 1, placeholder: 'workgroup-placeholder-1' },
    { kind: 'workspace', count: 2, placeholder: 'workspace-placeholder-1' },
  ];
  const page = await openPanel(t, { result: { ...guideWork, captures: [{ ...capture, report }] } });
  const item = page.getByRole('region', { name: 'Flow' }).getByRole('listitem');
  await item.waitFor();
  assert.match(await item.innerText(), /token names ×2, other page values ×14, custom kind “workgroup” ×1, custom kind “workspace” ×2$/);
  assert.doesNotMatch(await item.innerText(), /placeholder/);
  await item.evaluate(node => node.closest('section').scrollIntoView({ block: 'start' }));
  await studioScreenshot(page, 'work-flow-captures');
});

test('work notices name the checkout and the version, including an unversioned base', async t => {
  const work = { ...draftWork, openElsewhere: { checkout: '/fixture/other', pid: 5 }, base: { started: 7, checkout: 6, same: false } };
  const page = await openPanel(t, [
    { result: work },
    { result: { ...work, base: { started: null, checkout: 8, same: false } } },
  ]);
  await page.getByRole('heading', { name: draftWork.name }).waitFor();
  const notice = page.locator('#guide-file-change');
  assert.match(await notice.innerText(), /another studio.*\/fixture\/other/);
  assert.match(await notice.innerText(), /started from version 7.*This checkout has version 6/);
  await page.evaluate(() => window.guidePanel.changed());
  assert.match(await notice.innerText(), /unversioned copy.*This checkout has version 8/);
});

test('Write captures out reports what went out and what stayed in', async t => {
  const page = await openStudio(t, {
    'studio.work': { result: { kind: 'site', site, address } },
    'studio.captures.write': { result: { written: 2, path: '.studio/handoff/example.com/_captures',
      refused: [{ file: '003-settings.html', findings: [{ where: 'capture', line: 5, kind: 'personal value (login)' }] },
        { file: '004-page.html', unreadable: true }] } },
  });
  await page.getByRole('heading', { name: site }).waitFor();
  const button = page.getByRole('region', { name: 'Flow' }).getByRole('button', { name: 'Write captures out' });
  assert.equal(await button.count(), 1);
  await button.click();
  const message = page.locator('#work-message');
  assert.match(await message.innerText(), /Wrote 2 captures/);
  assert.match(await message.innerText(), /003-settings\.html[\s\S]*line 5: personal value \(login\)/);
  assert.match(await message.innerText(), /004-page\.html could not be read/);
});

test('a late reply from an earlier page cannot restore an old address', async t => {
  const page = await openPanel(t, { result: draftWork });
  await page.getByRole('heading', { name: draftWork.name }).waitFor();
  const latest = 'https://example.com/latest';
  await page.evaluate(async ({ draftWork, latest }) => {
    let answerFirst;
    const first = new Promise(resolve => { answerFirst = resolve; });
    let calls = 0, entered;
    const reading = new Promise(resolve => { entered = resolve; });
    window.webkit.messageHandlers.broker.postMessage = async message => JSON.parse(message).action === 'studio.page.collect' ? '{"result":{"values":[]}}' : JSON.stringify({
      result: { ...draftWork, address: calls++ === 0 ? await (entered(), first) : latest },
    });
    const earlier = window.guidePanel.navigated();
    await reading;
    await window.guidePanel.navigated();
    answerFirst('https://example.com/earlier');
    await earlier;
  }, { draftWork, latest });
  assert.equal(await page.getByRole('region', { name: 'Capture and mark' }).getByText(latest, { exact: true }).count(), 1);
});

test('a refusal is visible above a long outline without losing the scroll position', async t => {
  const steps = Array.from({ length: 40 }, (_, index) => `Step ${index + 1}`);
  const error = 'The studio could not read the page.';
  const page = await openPanel(t, [{ result: { ...guideWork, steps } }, { error }]);
  const last = page.getByText('Step 40', { exact: true });
  await last.scrollIntoViewIfNeeded();
  const before = await page.locator('#screen').evaluate(node => node.scrollTop);
  assert.ok(before > 0, 'the work area is scrolled');

  await page.evaluate(() => window.guidePanel.navigated());
  const alert = page.getByRole('alert');
  assert.equal(await alert.textContent(), error);
  const bounds = await alert.boundingBox();
  assert.ok(bounds && bounds.y >= 0 && bounds.y + bounds.height <= 600, 'the refusal stays in the viewport');
  assert.ok(await page.locator('#screen').evaluate(node => node.scrollTop) >= before);
  assert.deepEqual(await page.locator('ol li').allTextContents(), steps);
  assert.equal(await page.getByRole('region', { name: 'Capture and mark' }).getByText(address, { exact: true }).count(), 1);
});

test('the panel requests nothing from another origin', async t => {
  const requests = [];
  const page = await openPanel(t, { result: draftWork }, requests);
  await page.getByRole('heading', { name: draftWork.name }).waitFor();
  assert.deepEqual([...new Set(requests)], [studioOrigin]);
});

test('Open changes screen; Back to Home restores the typed address and row focus', async t => {
  const error = 'A site is open. Go back to Home before you open another.';
  const page = await openStudio(t, {
    'studio.state': { result: homeWithDraft },
    'studio.draft.open': [{ error }, { result: null }],
    'studio.work': [{ result: null }, { result: draftWork }, { result: null }],
    'studio.work.close': { result: null },
  });
  const address = page.getByRole('textbox', { name: 'HTTPS address' });
  const open = page.getByRole('button', { name: `Open ${draft.name}` });
  await open.waitFor();
  const directory = process.env.STUDIO_SCREENSHOTS ?? '';
  if (isAbsolute(directory)) {
    await mkdir(directory, { recursive: true });
    await page.screenshot({ path: join(directory, 'home.png') });
  }
  await address.fill('https://other.test/typed');
  await open.click();
  const alert = page.getByRole('listitem').filter({ hasText: draft.name }).getByRole('alert');
  await alert.waitFor();
  assert.equal(await alert.textContent(), error);
  assert.equal(await address.inputValue(), 'https://other.test/typed');
  await open.click();
  const back = page.getByRole('button', { name: 'Back to Home' });
  await back.waitFor();
  assert.equal(await back.innerText(), 'Back to Home');
  assert.equal(await page.getByRole('button', { name: /^(Open|Explore|Close)\b/ }).count(), 0);
  assert.equal(await page.locator(':focus').textContent(), `${draft.name} (draft recipe)`);
  assert.equal(await back.getAttribute('title'), `Closes ${site} and ends its sign-in session in the studio.`);
  await back.click();
  await open.waitFor();
  assert.equal(await address.inputValue(), 'https://other.test/typed');
  assert.ok(await open.evaluate(button => button === document.activeElement));
  assert.deepEqual(await page.evaluate(() => studioActions.map(r => r.action)), [
    'studio.work', 'studio.state', 'studio.draft.open', 'studio.draft.open',
    'studio.work', 'studio.work.close', 'studio.work', 'studio.state',
  ]);
});

test('a written guide opens by name and focus returns to its titled row', async t => {
  const page = await openStudio(t, {
    'studio.guide.open': { result: null },
    'studio.work': [{ result: null }, { result: guideWork }, { result: null }],
  });
  const row = page.getByRole('button', { name: `Open ${guide.title}` });
  await row.click();
  await page.getByRole('button', { name: 'Back to Home' }).waitFor();
  assert.deepEqual(await page.evaluate(() => studioActions.find(r => r.action === 'studio.guide.open')),
    { action: 'studio.guide.open', body: { name: guide.name } });
  await page.evaluate(() => guidePanel.closed());
  assert.ok(await row.evaluate(button => button === document.activeElement));
});

test('a native close removes the proposal, focuses the address and refreshes Home once', async t => {
  const page = await openStudio(t, {
    'studio.work': [{ result: null }, { result: { kind: 'site', site, address } }, { result: null }, { result: null }],
    'studio.explore': { result: { site, name: 'example-' } },
    'studio.draft.start': { result: homeWithDraft },
  });
  const field = page.getByRole('textbox', { name: 'HTTPS address' });
  await field.fill(address);
  await page.getByRole('button', { name: 'Explore', exact: true }).click();
  await page.getByRole('heading', { name: 'Start a guide' }).waitFor();
  const name = page.getByRole('textbox', { name: 'Guide name' });
  await name.fill(draft.name);
  await page.evaluate(() => window.guidePanel.closed());
  await page.evaluate(() => window.guidePanel.closed());
  assert.ok(await field.evaluate(el => el === document.activeElement));
  assert.equal(await field.inputValue(), address);
  assert.equal(await name.count(), 0);
  assert.equal(await page.evaluate(() => studioActions.filter(r => r.action === 'studio.state').length), 2);

});

test('re-exploring preserves the unfinished guide name only on the same canonical site', async t => {
  const opened = { result: { kind: 'site', site, address } };
  const next = { result: { ...opened.result, address: 'HTTPS://EXAMPLE.COM:443/other' } };
  const other = { result: { ...opened.result, site: 'example.com:8443', address: 'https://example.com:8443/other' } };
  const proposed = { result: { site, name: 'example-' } };
  const page = await openStudio(t, {
    'studio.work': [{ result: null }, opened, { result: null }, next, { result: null }, other],
    'studio.explore': [proposed, proposed, { result: { ...proposed.result, site: other.result.site } }],
  });
  await page.getByLabel('HTTPS address').fill(address);
  await page.getByRole('button', { name: 'Explore', exact: true }).click();
  await page.getByLabel('Guide name').fill('example-review');
  await page.evaluate(() => guidePanel.closed());
  await page.getByLabel('HTTPS address').fill(next.result.address);
  await page.getByRole('button', { name: 'Explore', exact: true }).click();
  await page.getByRole('heading', { name: 'Start a guide' }).waitFor();
  assert.equal(await page.getByLabel('Guide name').inputValue(), 'example-review');
  await page.evaluate(() => guidePanel.closed());
  await page.getByLabel('HTTPS address').fill(other.result.address);
  await page.getByRole('button', { name: 'Explore', exact: true }).click();
  await page.getByRole('heading', { name: 'Start a guide' }).waitFor();
  assert.equal(await page.getByLabel('Guide name').inputValue(), 'example-');
});

test('a failed catalog read after close shows the error on Home', async t => {
  const message = 'The studio could not read the checkout.';
  const page = await openStudio(t, {
    'studio.work': [{ result: guideWork }, { result: null }, { result: null }],
  });
  await page.getByRole('heading', { name: guide.title }).waitFor();
  await page.evaluate(() => new Promise(readingCatalog => {
    const broker = window.webkit.messageHandlers.broker;
    const post = broker.postMessage;
    broker.postMessage = request => {
      if (JSON.parse(request).action !== 'studio.state') return post(request);
      broker.postMessage = post;
      return new Promise(resolve => {
        window.refuseCatalog = error => resolve(JSON.stringify({ error }));
        readingCatalog();
      });
    };
    window.returnHome = guidePanel.closed();
  }));
  assert.equal(await page.locator('h1').textContent(), 'Guide studio');
  assert.equal(await page.getByRole('button', { name: 'Back to Home' }).count(), 0);
  assert.equal(await page.getByRole('region', { name: reportTitle }).count(), 0);
  await page.evaluate(async error => { refuseCatalog(error); await returnHome; }, message);
  assert.equal(await page.getByRole('alert').textContent(), message);
  await page.getByRole('button', { name: 'Retry' }).click();
  const row = page.getByRole('button', { name: `Open ${guide.title}` });
  await row.waitFor();
  assert.ok(await row.evaluate(button => button === document.activeElement));
  assert.equal(await page.getByRole('alert').count(), 0);
});

test('a close read overlapping Start draft returns to Home after the save', async t => {
  const page = await openStudio(t, {
    'studio.work': [{ result: null }, { result: { kind: 'site', site, address } }, { result: null }],
    'studio.explore': { result: { site, name: 'example-' } },
    'studio.draft.start': { result: homeWithDraft },
    'studio.state': [{ result: home }, { result: homeWithDraft }],
  });
  await page.getByLabel('HTTPS address').fill(address);
  await page.getByRole('button', { name: 'Explore', exact: true }).click();
  await page.getByLabel('Guide name').fill(draft.name);
  await page.evaluate(() => {
    const broker = window.webkit.messageHandlers.broker;
    const post = broker.postMessage;
    broker.postMessage = message => {
      broker.postMessage = post;
      return new Promise(resolve => { window.finishCloseRead = () => resolve('{"result":null}'); });
    };
    window.closeRead = guidePanel.closed();
  });
  await page.getByRole('button', { name: 'Start guide' }).click();
  await page.evaluate(async () => { finishCloseRead(); await closeRead; });
  await page.getByRole('button', { name: `Open ${draft.name}` }).waitFor();
  assert.ok(await page.getByLabel('HTTPS address').evaluate(el => el === document.activeElement));
});

test('a close before the first work render leaves no proposal on Home', async t => {
  const page = await openStudio(t, {
    'studio.work': { result: null },
    'studio.explore': { result: { site, name: 'example-' } },
  });
  await page.getByLabel('HTTPS address').fill(address);
  await page.evaluate(() => {
    const broker = window.webkit.messageHandlers.broker;
    const post = broker.postMessage;
    broker.postMessage = async message => {
      if (JSON.parse(message).action === 'studio.explore') await guidePanel.closed();
      return post(message);
    };
  });
  await page.getByRole('button', { name: 'Explore', exact: true }).click();
  assert.equal(await page.getByLabel('Guide name').count(), 0);
  assert.ok(await page.getByLabel('HTTPS address').evaluate(el => el === document.activeElement));
});

test('a draft gets focus after close even when a written guide has its name', async t => {
  const page = await openStudio(t, {
    'studio.state': { result: { ...homeWithDraft, guides: [{ ...guide, name: draft.name }] } },
    'studio.draft.open': { result: null },
    'studio.work': [{ result: null }, { result: draftWork }, { result: null }],
  });
  const row = page.getByRole('button', { name: `Open ${draft.name}` });
  await row.click();
  await page.getByRole('button', { name: 'Back to Home' }).waitFor();
  await page.evaluate(() => guidePanel.closed());
  assert.ok(await row.evaluate(el => el === document.activeElement));
});

const capture = { number: 3, title: 'Token settings', captured: '2026-12-03', file: '003-settings.html',
  report: [{kind: 'login', count: 23}, {kind: 'session', count: 41}] };

// Hold a single reply inside the stub bridge; the controls must stay usable
// (or disabled) for the entire time that the native action is outstanding.
async function holdReply(page, action) {
  await page.evaluate(action => {
    const broker = window.webkit.messageHandlers.broker, post = broker.postMessage;
    broker.postMessage = message => {
      const request = JSON.parse(message);
      if (request.action !== action) return post(message);
      window.studioActions.push(request);
      broker.postMessage = post;
      return new Promise(resolve => { window.answer = result => resolve(JSON.stringify({result})); });
    };
  }, action);
}

test('capture locks both page tools and reports success and refusals above a long outline', async t => {
  const steps = Array.from({length: 40}, (_, i) => `Step ${i + 1}`);
  const kinds = ['ghp_ value', 'github_pat_ value', 'GitHub token value', 'Atlassian token value', 'email address', 'personal value (id)', 'credential field', 'credential JSON field', 'credential path', 'credential parameter', 'bearer credential', 'nested encoding', 'inconsistent capture name'];
  const page = await openStudio(t, {'studio.work': {result: {...guideWork, steps, captures: [capture]}},
    'studio.page.capture': {result: {findings: kinds.map((kind, i) => ({where: 'capture', line: i+1, kind}))}}});
  const captureButton = page.getByRole('button',{name:'Capture this page'});
  const mark = page.getByRole('button',{name:'Mark a personal value'});
  const last = page.getByText('Step 40', {exact:true});
  await holdReply(page, 'studio.page.capture');
  await captureButton.click();
  assert.ok(await captureButton.isDisabled() && await mark.isDisabled());
  await last.scrollIntoViewIfNeeded();
  await page.evaluate(capture => answer({capture}), capture);
  const message = page.locator('#work-message');
  await message.getByText('Captured 003-settings.html. Replaced logins ×23, session values ×41.').waitFor();
  assert.ok((await message.boundingBox()).y >= 0);
  await studioScreenshot(page, 'work-capture-saved');
  // Submit without Playwright automatically scrolling the view back to the button.
  await captureButton.evaluate(button => button.click());
  await message.getByRole('alert').waitFor();
  assert.ok((await message.boundingBox()).y >= 0);
  const lines = await message.getByRole('listitem').allTextContents();
  await studioScreenshot(page, 'work-capture-refused');
  for (const [i,kind] of kinds.entries()) {
    const shown = ['GitHub classic personal access token', 'GitHub fine-grained personal access token'][i] ?? kind;
    assert.ok(lines[i].includes(`line ${i+1}: ${shown}.`));
  }
  assert.equal(await message.getByText('Try again once the page no longer contains the token.', { exact: true }).count(), 1);
  await message.getByRole('listitem').last().scrollIntoViewIfNeeded();
  await studioScreenshot(page, 'work-capture-refused-scrolled');
  const item = page.getByRole('region', {name:'Flow'}).getByRole('listitem');
  assert.equal(await item.getAttribute('value'),'3');
  assert.match(await item.innerText(), /Token settings[\s\S]*2026-12-03[\s\S]*logins ×23, session values ×41/);
});

test('mark waits outside the action lock, keeps the chosen part and kind across capture, and sends indexes', async t => {
  const page = await openStudio(t, {'studio.work':{result:guideWork}, 'studio.mark.start':{result:null}, 'studio.mark.cancel':{result:null},
    'studio.mark.take':{result:{values:[]}}, 'studio.page.capture':{result:{capture}}});
  const mark = page.getByRole('button',{name:'Mark a personal value'}), cancel=page.getByRole('button',{name:'Cancel',exact:true});
  await holdReply(page,'studio.mark.result'); await mark.click();
  const prompt = page.getByText('Click the value on the page.', { exact: true });
  await prompt.evaluate(node => node.closest('section').scrollIntoView({ block: 'start' }));
  await studioScreenshot(page, 'work-mark-waiting');
  assert.ok(await page.getByRole('button',{name:'Back to Home'}).isEnabled());
  const snap=page.getByRole('button',{name:'Capture this page'});
  await snap.click(); await cancel.click(); await mark.waitFor();
  await page.evaluate(()=>answer({cancelled:true}));
  await holdReply(page,'studio.mark.result'); await mark.click();
  await page.evaluate(()=>answer({sources:[{from:'text',value:'Account',parts:['Account']},{from:'alt',value:'Signed in as Sam',parts:['Signed','in','as','Sam']}]}));
  await page.getByLabel('Source',{exact:true}).selectOption({index:1});
  await page.getByLabel('Part',{exact:true}).selectOption('Sam'); await page.getByLabel('Kind',{exact:true}).selectOption('Name');
  await cancel.scrollIntoViewIfNeeded();
  await studioScreenshot(page, 'work-mark-choices');
  await snap.click(); await page.getByRole('button',{name:'Take value'}).click();
  await mark.waitFor();assert.deepEqual(await page.evaluate(()=>studioActions.find(r=>r.action==='studio.mark.take').body),{source:1,part:3,kind:'name'});
  await holdReply(page,'studio.mark.result'); await mark.click();
  await page.evaluate(()=>answer({sources:[]}));
  await page.getByText('Nothing to mark here.', { exact: true }).waitFor();
  await cancel.scrollIntoViewIfNeeded();
  await studioScreenshot(page, 'work-mark-no-value');
  await page.keyboard.press('Escape'); await mark.waitFor();
  // A pending native click cannot block leaving the site either.
  await holdReply(page,'studio.mark.result'); await mark.click();
  await page.evaluate(()=>{const broker=webkit.messageHandlers.broker,post=broker.postMessage;broker.postMessage=m=>['studio.work.close','studio.work'].includes(JSON.parse(m).action)?Promise.resolve('{"result":null}'):post(m);});
  await page.getByRole('button',{name:'Back to Home'}).click(); await page.getByLabel('HTTPS address').waitFor();
  await page.evaluate(()=>answer({cancelled:true}));assert.equal(await cancel.count(),0);
});

test('an explored site keeps Start guide in view ahead of 200 collected values', async t => {
  const values=Array.from({length:200},(_,i)=>({collected:true,kind:'repository',value:`repo-${i}`,placeholder:`repository-placeholder-${i+1}`}));
  values.unshift({kind:'login',value:'example',placeholder:'login-placeholder',notUsed:true});
  const page=await openStudio(t,{'studio.state':{result:{...home,captureCounts:{[site]:3}}},'studio.explore':{result:{site,name:'example-'}},
    'studio.work':[{result:null},...Array(3).fill({result:{kind:'site',site,address,values}})],'studio.values.forget':{result:{values:[]}}});
  const row=page.getByRole('region',{name:'Sites'}).getByRole('listitem'); await row.getByText('3 captures').waitFor();
  await row.getByRole('button',{name:`Explore ${site}`}).click();
  assert.deepEqual(await page.evaluate(()=>studioActions.find(r=>r.action==='studio.explore').body),{address:`https://${site}/`});
  const start=page.getByRole('button',{name:'Start guide'});const rect=await start.boundingBox();assert.ok(rect.y>=0 && rect.y+rect.height<=600);
  assert.deepEqual(await page.locator('h2:visible').allTextContents(),['Capture and mark','Start a guide','Personal values','Flow','Outline']);
  await page.getByText('Login: example · not replaced on this site').waitFor();
  const ignore=page.getByRole('button',{name:'Ignore'});assert.equal(await ignore.count(),0);
  await page.getByRole('button',{name:'Forget'}).click();
  const collected = page.getByText('Found automatically: repositories ×200');
  await collected.scrollIntoViewIfNeeded();
  await studioScreenshot(page, 'work-personal-values');
  await collected.click();assert.equal(await ignore.count(),200);
  await studioScreenshot(page, 'work-personal-values-expanded');
  await ignore.last().click();assert.deepEqual(await page.evaluate(()=>studioActions.filter(r=>r.action==='studio.values.forget').map(r=>r.body)),[{placeholder:'login-placeholder'},{placeholder:'repository-placeholder-200'}]);
});


test('starting from a site row preserves the unsubmitted address on Home', async t => {
  const page = await openStudio(t, {
    'studio.work': [{result: null}, {result: {kind: 'site', site, address}}, {result: draftWork}, {result: null}],
    'studio.explore': {result: {site, name: 'example-'}}, 'studio.draft.start': {result: null}, 'studio.work.close': {result: null},
  });
  const field = page.getByLabel('HTTPS address');
  await field.fill('https://other.test/unfinished');
  await page.getByRole('button', {name: `Explore ${site}`}).click();
  await page.getByLabel('Guide name').fill(draft.name);
  await page.getByRole('button', {name: 'Start guide'}).click();
  await page.getByRole('button', {name: 'Back to Home'}).click();
  assert.equal(await field.inputValue(), 'https://other.test/unfinished');
});

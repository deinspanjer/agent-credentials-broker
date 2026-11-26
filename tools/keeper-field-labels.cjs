// One-shot metadata lookup; the bearer link comes only from a private card.
// Do not print the record, SDK diagnostics, error objects, or field values.

function customLabels(record) {
  if (!Array.isArray(record?.custom)) throw Error();
  return record.custom.map(({ label }) => {
    if (label == null || label === '') return '(unlabelled)';
    if (typeof label !== 'string' || label.length > 100 ||
        /[\p{C}\p{Zl}\p{Zp}]|:\/\/|gh[pousr]_|github_pat_|xox[baprs]-|[\w+/=-]{32,}/iu.test(label)) {
      return '(label withheld)';
    }
    return label;
  });
}

module.exports = { customLabels };
if (require.main === module) {
  for (const key of ['log', 'warn', 'error', 'info', 'debug']) console[key] = () => {};
  (async () => {
    const { receive } = require('../service/keeper-recipient.cjs');
    const link = (process.env.KEEPER_LABEL_SHARE || '').trim();
    delete process.env.KEEPER_LABEL_SHARE;
    const labels = customLabels(await receive(link));
    process.stdout.write(JSON.stringify({ labels }) + '\n');
  })().catch(() => {
    process.stderr.write('Could not read field labels from the share.\n');
    process.exitCode = 1;
  });
}

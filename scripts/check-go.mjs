import { execFileSync } from 'node:child_process';
import console from 'node:console';

const formatPaths = [
  'cmd',
  'internal',
  'tests/integration',
  'tests/fixtures/go-hash',
  'tests/fixtures/portal-server',
];
const unformatted = execFileSync('gofmt', ['-l', ...formatPaths], {
  encoding: 'utf8',
  windowsHide: true,
}).trim();
if (unformatted) throw new Error(`Go formatting required:\n${unformatted}`);
for (const args of [
  ['vet', './cmd/...', './internal/...'],
  ['vet', '-tags', 'integration', './tests/integration'],
  ['test', './cmd/...', './internal/...'],
  ['test', '-tags', 'integration', '-run', '^$', './tests/integration'],
  ['build', './cmd/...', './internal/...'],
  ['mod', 'verify'],
])
  execFileSync('go', args, { stdio: 'inherit', windowsHide: true });
console.log(
  'Go formatting, vet, unit/HTTP tests, integration compilation, build and module checks passed. Database and real browser gates are separate.',
);

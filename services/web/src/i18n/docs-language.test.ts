/** @jest-environment node */
import fs from 'fs';
import path from 'path';
import { findRegionalForms, findVoseo } from './neutral-spanish';

// The documents people read are in neutral Spanish, like the product: the api contract and the
// guides. `docs/adopcion.md` is left out on purpose: it quotes the old product copy it reports.
const REPO_ROOT = path.resolve(__dirname, '../../../..');
const read = (file: string) => fs.readFileSync(path.join(REPO_ROOT, file), 'utf8');

const CONTRACT = '_jflow/apis/api.openapi.yaml';
const GUIDES = ['README.md', 'CHANGELOG.md', 'docs/operacion.md'];

const offendingLines = (file: string, find: (text: string) => string[]) =>
  read(file)
    .split('\n')
    .flatMap((line, i) => find(line).map((form) => `${file}:${i + 1}: "${form}"`));

describe('documents for people', () => {
  it('[729-AC-01] the api contract says «inscrito», not the regional «inscripto»', () => {
    expect(offendingLines(CONTRACT, findRegionalForms)).toEqual([]);
  });

  it('[729-AC-01] the guides for people use no voseo nor «inscripto»', () => {
    expect(GUIDES.flatMap((file) => offendingLines(file, findVoseo))).toEqual([]);
    expect(GUIDES.flatMap((file) => offendingLines(file, findRegionalForms))).toEqual([]);
  });

  it('[729-AC-02] the release guide names the package file the version script writes', () => {
    const webPackage = read('scripts/set-version.sh').match(/^WEB_PACKAGE=(\S+)$/m)?.[1];
    expect(webPackage).toBeDefined();
    expect(read('CHANGELOG.md')).toContain(`La versión vive en \`VERSION\` y en \`${webPackage}\`.`);
  });
});

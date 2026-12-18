import fs from 'fs';
import path from 'path';

const SRC = path.join(__dirname, '..', '..', '..');
const EVENTS = path.join(SRC, 'components', 'events');

const walk = (dir: string): string[] =>
  fs.readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const full = path.join(dir, e.name);
    return e.isDirectory() ? walk(full) : [full];
  });

const isAppSource = (f: string): boolean =>
  /\.(ts|tsx)$/.test(f) && !/\.test\.tsx?$/.test(f) && !f.split(path.sep).includes('__tests__');

const appSources = walk(SRC).filter(isAppSource);

const componentDirs = fs
  .readdirSync(EVENTS, { withFileTypes: true })
  .filter((e) => e.isDirectory() && e.name !== '__tests__')
  .map((e) => e.name);

describe('event components', () => {
  it('[720-AC-01] every event component folder is imported by application code, not only by its own tests', () => {
    expect(componentDirs.length).toBeGreaterThan(0);
    const unused = componentDirs.filter((dir) => {
      const own = path.join(EVENTS, dir) + path.sep;
      const importer = new RegExp(`from ['"][^'"]*/${dir}/`);
      return !appSources.some((f) => !f.startsWith(own) && importer.test(fs.readFileSync(f, 'utf8')));
    });
    expect(unused).toEqual([]);
  });
});

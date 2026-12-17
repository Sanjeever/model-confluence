import {readFileSync, writeFileSync} from 'node:fs';
import {resolve} from 'node:path';
import {fileURLToPath} from 'node:url';

const root = fileURLToPath(new URL('../', import.meta.url));
const formalVersion = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/;

function readNotes(directory, path) {
  try {
    return readFileSync(resolve(directory, path), 'utf8').replaceAll('\r\n', '\n').trim();
  } catch (error) {
    if (error.code === 'ENOENT') throw new Error(`缺少更新日志 ${path}`);
    throw error;
  }
}

export function releaseNotes(directory, version) {
  if (!formalVersion.test(version)) throw new Error('请输入正式三段数字版本');
  const sections = ['', '.zh-CN'].map(suffix => {
    const path = `docs/releases/${version}${suffix}.md`;
    const heading = suffix
      ? `[English](${version}.md) · 简体中文`
      : `English · [简体中文](${version}.zh-CN.md)`;
    const body = readNotes(directory, path);
    const content = body.startsWith(heading) ? body.slice(heading.length).trim() : body;
    if (!content) throw new Error(`更新日志不能为空：${path}`);
    return content;
  });
  const dates = ['', '.zh-CN'].map(suffix => {
    const path = `CHANGELOG${suffix}.md`;
    const prefix = `## [${version}] - `;
    const date = readNotes(directory, path).split('\n').find(line => line.startsWith(prefix))?.slice(prefix.length);
    if (!date || !/^\d{4}-\d{2}-\d{2}$/.test(date)) throw new Error(`${path} 缺少 ${version} 的发布日期`);
    return date;
  });
  if (dates[0] !== dates[1]) throw new Error('双语更新日志的发布日期不一致');
  return sections.join('\n\n---\n\n');
}

export function versionCommand(directory, command, value) {
  if (!['bump', 'check', 'notes'].includes(command)) {
    throw new Error('用法：version.mjs bump <version> 或 check|notes <tag>');
  }
  const packagePath = resolve(directory, 'web/package.json');
  const pkg = JSON.parse(readFileSync(packagePath, 'utf8'));
  const version = command === 'bump' ? value : pkg.version;
  if (typeof version !== 'string' || !formalVersion.test(version)) {
    throw new Error('请输入正式三段数字版本，例如 1.9.4');
  }
  if (command !== 'bump' && value !== `v${version}`) {
    throw new Error('tag 与 web/package.json 版本不一致');
  }
  const notes = releaseNotes(directory, version);
  if (command === 'notes') return notes;
  if (command === 'bump' && pkg.version !== version) {
    const current = pkg.version.split('.').map(BigInt);
    const next = version.split('.').map(BigInt);
    const changed = next.findIndex((part, index) => part !== current[index]);
    if (next[changed] < current[changed]) throw new Error('不能降低已声明的版本号');
    pkg.version = version;
    writeFileSync(packagePath, JSON.stringify(pkg, null, 2) + '\n');
  }
  return version;
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    const [command, value] = process.argv.slice(2);
    const version = versionCommand(root, command, value);
    console.log(command === 'notes' ? version : command === 'bump'
      ? `版本已更新为 ${version}，请与双语更新日志和发布说明一并提交。`
      : '版本与更新日志检查通过。');
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}

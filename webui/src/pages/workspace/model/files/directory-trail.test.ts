// Purpose: Keep collapsed breadcrumb navigation bound to the complete server path.
// Pattern: Pure path projection contract.
// Usage: bun test src/pages/workspace/model/directory-trail.test.ts.
// Related: webui/src/pages/workspace/model/files/directory-trail.ts.
import { expect, test } from 'bun:test';
import { directoryTrail, parentDirectory } from '@/pages/workspace/model/files/directory-trail';

test('parent navigation uses the direct ancestor and stops at the matching root', () => {
  expect(parentDirectory('a/한글/file/')).toBe('a/한글');
  expect(parentDirectory('a')).toBe('.');
  expect(parentDirectory('./')).toBeUndefined();
  expect(parentDirectory('/a')).toBe('/');
  expect(parentDirectory('/')).toBeUndefined();
});

test('absolute and relative trails retain navigable ancestors and complete Unicode names', () => {
  expect(directoryTrail('/a/b/한글/file').slice(-3)).toEqual([
    { label: 'b', path: '/a/b' },
    { label: '한글', path: '/a/b/한글' },
    { label: 'file', path: '/a/b/한글/file' },
  ]);
  expect(directoryTrail('./a//b/')).toEqual([
    { label: 'a', path: 'a' },
    { label: 'b', path: 'a/b' },
  ]);
  expect(directoryTrail('.')).toEqual([]);
});

test('Windows server paths stop at a drive root and preserve Unix entry names', () => {
  expect(parentDirectory('D:\\My Documents\\한글')).toBe('D:/My Documents');
  expect(parentDirectory('D:/My Documents')).toBe('D:/');
  expect(parentDirectory('D:\\')).toBeUndefined();
  expect(directoryTrail('C:\\src\\한글')).toEqual([
    { label: 'src', path: 'C:/src' },
    { label: '한글', path: 'C:/src/한글' },
  ]);
  expect(directoryTrail('a\\b')).toEqual([{ label: 'a\\b', path: 'a\\b' }]);
});

test('share navigation stops at the selected volume', () => {
  expect(parentDirectory('\\\\host\\share\\project')).toBe('//host/share');
  expect(parentDirectory('//host/share')).toBeUndefined();
  expect(directoryTrail('//host/share/특수 경로')).toEqual([
    { label: '특수 경로', path: '//host/share/특수 경로' },
  ]);
});

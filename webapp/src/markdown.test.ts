import {buildGifInsertion, formatGifMarkdown} from './markdown';

const item = {title: 'Happy [Cat]\nDance', postUrl: 'https://media.giphy.com/cat.gif'};
const markdown = '![Happy (Cat) Dance](https://media.giphy.com/cat.gif)';

describe('formatGifMarkdown', () => {
    test('formats sanitized alt text and the post URL', () => {
        expect(formatGifMarkdown(item)).toBe(markdown);
    });
});

describe('buildGifInsertion', () => {
    test('inserts at a cursor position with spacing around surrounding text', () => {
        expect(buildGifInsertion('hello world', {start: 5, end: 5}, item)).toBe(`hello ${markdown} world`);
    });

    test('replaces a selected range and preserves text before and after', () => {
        expect(buildGifInsertion('hello world', {start: 6, end: 11}, item)).toBe(`hello ${markdown}`);
        expect(buildGifInsertion('abc', {start: 1, end: 2}, item)).toBe(`a ${markdown} c`);
        expect(buildGifInsertion('hello world', {start: 0, end: 5}, item)).toBe(`${markdown} world`);
    });

    test('does not add extra spaces when adjacent text already has whitespace', () => {
        expect(buildGifInsertion('hello\nworld', {start: 5, end: 5}, item)).toBe(`hello ${markdown}\nworld`);
        expect(buildGifInsertion('hello  world', {start: 6, end: 6}, item)).toBe(`hello ${markdown} world`);
    });

    test('appends with sensible spacing when no valid selection is supplied', () => {
        expect(buildGifInsertion('', undefined, item)).toBe(markdown);
        expect(buildGifInsertion('hello', undefined, item)).toBe(`hello ${markdown}`);
        expect(buildGifInsertion('hello ', undefined, item)).toBe(`hello ${markdown}`);
        expect(buildGifInsertion('hello\n', undefined, item)).toBe(`hello\n${markdown}`);
    });

    test('falls back to appending for invalid selection positions', () => {
        expect(buildGifInsertion('hello', {start: 99, end: 99}, item)).toBe(`hello ${markdown}`);
        expect(buildGifInsertion('hello', {start: 3, end: 1}, item)).toBe(`hello ${markdown}`);
        expect(buildGifInsertion('hello', {start: 2}, item)).toBe(`hello ${markdown}`);
        expect(buildGifInsertion('hello', {start: 1.5, end: 2}, item)).toBe(`hello ${markdown}`);
        expect(buildGifInsertion('hello', {start: -1, end: 2}, item)).toBe(`hello ${markdown}`);
    });
});

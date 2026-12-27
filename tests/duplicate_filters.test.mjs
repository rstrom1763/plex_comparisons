import assert from 'node:assert/strict';
import test from 'node:test';
import { isResolutionPair } from '../static/js/duplicate_filters.js';

const hd = { resolution: '1080p', hash: 'a', width: 1920 };
const uhd = { resolution: '4K', hash: 'b', width: 3840 };

test('matches a single 1080p and 4K pair in either order', () => {
    assert.ok(isResolutionPair([hd, uhd]));
    assert.ok(isResolutionPair([{ ...uhd, resolution: ' 4k ' }, hd]));
    assert.ok(isResolutionPair([hd, { ...uhd, resolution: '2160p' }]));
});

test('keeps matching hashes, same resolutions, mixed groups and unknowns visible', () => {
    for (const group of [
        [hd, { ...uhd, hash: ' a ' }],
        [hd, { ...hd, hash: 'b' }],
        [uhd, { ...uhd, hash: 'c' }],
        [hd, uhd, { ...hd, hash: 'c' }],
        [hd, uhd, { resolution: '720p' }],
        [hd, { resolution: '720p' }],
        [hd, { ...uhd, width: 0 }],
        [hd, {}],
    ]) {
        assert.equal(isResolutionPair(group), false, JSON.stringify(group));
    }
});
